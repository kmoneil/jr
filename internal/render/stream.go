package render

import (
	"io"
	"time"

	"github.com/kmoneil/jr/internal/errs"
)

// StreamSpec describes the collection a Stream will emit.
type StreamSpec struct {
	Kind    string
	Version int
	// Site is the Jira the rows came from, for the envelope. See Doc.Site: it
	// reaches the buffered formats and not TSV, which has no envelope.
	Site string
	// Name is the container element, e.g. "issues".
	Name    string
	Columns []Column
	// Scope reports the context scope the command asked for, for the envelope.
	//
	// It is a function rather than a value because a spec is built before the
	// command runs and the scope is something the command *reads*: asking at
	// Close is the only point at which the answer exists. Nil is fine and means
	// "no scope to report", which is what every non-scoped command has.
	Scope func() Scope
	// Zone is the timezone the rows' timestamps are written in, or nil for
	// UTC. See Doc.Zone. It is a value and not a function, unlike Scope,
	// because it is settled before the command runs: resolving it can cost a
	// request and can fail, and neither may happen after a row is out.
	Zone *time.Location
}

// Stream emits a collection, writing rows as they arrive where the format
// allows it and buffering where it does not.
//
// TSV streams: it has a header and then rows, and §3.1 puts its completeness
// signal on stderr and in the exit code rather than in the payload — which is
// precisely what makes emitting a row before the result set is exhausted
// possible. XML, JSON, and YAML cannot: their envelopes carry count and
// complete, and neither is known until the last page lands.
//
// A caller writes to a Stream the same way regardless. That is the point: the
// resource does not branch on format, and the format decides for itself whether
// the caller waits.
type Stream struct {
	w      io.Writer
	format Format
	spec   StreamSpec

	// streaming is true when rows go out as they arrive.
	streaming bool
	// out is the sticky-error writer used while streaming.
	out *writer
	// headerWritten guards against emitting the header twice, and against
	// omitting it for an empty result.
	headerWritten bool

	// items buffers the collection for a format that cannot stream.
	items []*Node
	// firstName is the element name of the first row written, so a stream that
	// has already emitted its rows can still reject a mismatched later one.
	firstName string

	count  int
	closed bool

	// nextSinceToken is where a feed's next poll starts, set by
	// SetNextSinceToken and read once at Close.
	nextSinceToken string

	// failed is the first refusal this stream produced.
	//
	// Once a row has been refused the collection is not a collection any more,
	// and Close has to say so rather than emit what it has. It emitted an empty
	// one: a TSV header, or an envelope reading count="0" complete="true", for
	// a document that had just been rejected. Nothing shipped that, because
	// internal/cli returns the run error before reaching Close, which is a rule
	// held by every caller remembering it rather than by the stream. A latch is
	// the stream holding it.
	failed error
}

// Streams reports whether a format emits rows as they arrive.
func Streams(f Format) bool { return f == TSV }

// NewStream begins a collection.
//
// The column set is validated here, before a byte is written, so a malformed
// specification fails with nothing emitted. Individual rows are validated as
// they arrive, which is the trade streaming makes: a bad row cannot be caught
// before its predecessors have already been written.
func NewStream(w io.Writer, f Format, spec StreamSpec) (*Stream, error) {
	if !isKnownFormat(f) {
		return nil, errs.Usage("INVALID_FORMAT", "unknown output format %q", string(f))
	}
	if err := validateSpec(spec); err != nil {
		return nil, err
	}

	s := &Stream{w: w, format: f, spec: spec, streaming: Streams(f)}
	if s.streaming {
		s.out = &writer{w: w}
	}
	return s, nil
}

func validateSpec(spec StreamSpec) error {
	switch {
	case spec.Kind == "":
		return errs.Runtime("INVALID_DOC", "stream has no kind")
	case spec.Version < 1:
		return errs.Runtime("INVALID_DOC", "stream kind %q has no schema version", spec.Kind)
	case spec.Name == "":
		return errs.Runtime("INVALID_DOC", "stream kind %q has no container name", spec.Kind)
	case len(spec.Columns) == 0:
		return errs.Runtime("INVALID_DOC",
			"stream kind %q declares no columns; TSV would have nothing to emit", spec.Kind)
	}
	for _, col := range spec.Columns {
		if col.Header == "" {
			return errs.Runtime("INVALID_DOC",
				"stream kind %q has a column with no header", spec.Kind)
		}
		if err := ValidatePath(col.Path); err != nil {
			return err
		}
	}
	return nil
}

// Write adds items to the collection.
func (s *Stream) Write(items ...*Node) error {
	if s.closed {
		return errs.Runtime("STREAM_CLOSED", "wrote to a closed stream")
	}
	if s.failed != nil {
		return s.failed
	}

	// The element name every item in this batch has to match: the stream's own
	// when it has one, and otherwise the first item of this batch.
	//
	// Seeding it from the batch is what makes a mixed batch refusable at all.
	// The check used to read the stream's counters, which this loop advances
	// afterwards, so every item of a single Write saw an empty stream and the
	// comparison never ran. Two elements in one call went out as TSV and were
	// refused as XML by validateCollectionItems, which is the same document
	// accepted or rejected by --format.
	want := s.itemName()
	for _, item := range items {
		if err := s.check(item, want); err != nil {
			s.failed = err
			return err
		}
		if want == "" {
			want = item.Name
		}
	}

	if !s.streaming {
		s.items = append(s.items, items...)
		s.count += len(items)
		return nil
	}

	// The header goes out with the first row, and a batch of nothing is not
	// one. A walk hands over every page it reads, the empty one included, and
	// writing the header for it put bytes on stdout before a command that then
	// refused the answer: an empty page is exactly when a command still has
	// something to ask. Close writes the header of a collection that ends
	// with no rows.
	if len(items) > 0 {
		s.writeHeader()
	}
	for _, item := range items {
		if s.firstName == "" {
			s.firstName = item.Name
		}
		s.out.raw(joinTSV(s.row(s.inZone(item))))
		s.count++
	}
	return s.out.err
}

// inZone is one row as it is written: itself when no zone was asked for, and
// otherwise a copy with its timestamps spelled in the stream's zone. Only a
// streamed row passes through here. A buffered one is respelled with its
// document, at Close.
func (s *Stream) inZone(item *Node) *Node {
	schema, ok := SchemaFor(s.spec.Kind)
	if s.spec.Zone == nil || !ok {
		return item
	}
	return schema.inZone(item, s.spec.Zone)
}

// check refuses a row before it can reach stdout.
//
// A streamed row is checked here rather than at Close, because by then it is
// already written. This is the only place a collection's shape can still be
// refused before a consumer has read it.
//
// want is the element name established so far, or empty when this item is the
// first the collection has seen. It is a parameter rather than something read
// off the stream because the caller advances the stream's counters after this
// loop, so reading them here made the first batch unanswerable.
func (s *Stream) check(item *Node, want string) error {
	if item == nil {
		return errs.Runtime("INVALID_DOC", "stream kind %q was given a nil item", s.spec.Kind)
	}
	// Annotated with the row's own identity, for the same reason the buffered
	// path annotates it: a refusal that names only the element names the whole
	// collection, and the caller is left bisecting --limit to find the row.
	if err := item.validate(s.spec.Kind + "/" + s.spec.Name); err != nil {
		return identify(item, err)
	}
	if err := conformTo(s.spec.Kind, item); err != nil {
		return identify(item, err)
	}
	if want != "" && item.Name != want {
		return errs.Runtime("INVALID_DOC",
			"stream kind %q mixes item elements %q and %q",
			s.spec.Kind, want, item.Name)
	}
	return nil
}

// row projects one item onto the declared columns.
func (s *Stream) row(item *Node) []string {
	out := make([]string, 0, len(s.spec.Columns))
	for _, col := range s.spec.Columns {
		v, _ := item.Lookup(col.Path)
		out = append(out, v)
	}
	return out
}

func (s *Stream) itemName() string {
	switch {
	case len(s.items) > 0:
		return s.items[0].Name
	case s.firstName != "":
		return s.firstName
	default:
		return ""
	}
}

// Count returns how many items have been written.
func (s *Stream) Count() int { return s.count }

// Format is the format the rows are written in.
//
// It is not always the invocation's Format. That one is resolved before there
// is a result to key a default off, so a collection whose caller named no
// format reads XML there and writes TSV here. A command deciding what a row
// can carry asks the stream.
func (s *Stream) Format() Format { return s.format }

// Emitted returns how many rows have already reached the writer.
//
// It is zero for a format that buffers, whatever Count says: those rows are
// still held here, and a failure now writes nothing at all. For TSV it is the
// rows a consumer piping stdout has already read, and the header went out ahead
// of the first of them.
//
// A caller needs the distinction because it is the one place stdout is not empty
// after a failure, and only this type knows which of the two it is doing.
func (s *Stream) Emitted() int {
	if !s.streaming {
		return 0
	}
	return s.count
}

// SetNextSinceToken records where a feed's next poll starts.
//
// It is a separate call rather than a third argument to Close for two reasons.
// Close is the same two questions for every collection in this tool and a third
// positional value on twenty-odd call sites is a transposition waiting to
// happen, between two strings that mean opposite things: one says this answer
// was cut short and the other says it was whole. And only one command has a next
// answer to name, so every other caller would be passing an empty string to say
// "not me".
//
// See Collection.NextSinceToken for why it is not the page token.
func (s *Stream) SetNextSinceToken(token string) { s.nextSinceToken = token }

// Close finishes the collection.
//
// complete is the answer to the only question that matters about a result set,
// and it is the caller's to give: only the thing doing the paging knows whether
// it ran out or was cut short.
func (s *Stream) Close(complete bool, nextPageToken string) error {
	if s.closed {
		return nil
	}
	s.closed = true

	if s.failed != nil {
		// A refused collection has no honest closing document. Reporting the
		// refusal again is the answer; emitting an empty one that calls itself
		// complete is the opposite of it.
		return s.failed
	}

	if complete && nextPageToken != "" {
		return errs.Runtime("INVALID_DOC",
			"stream kind %q is complete but carries a next-page token", s.spec.Kind)
	}

	if !s.streaming {
		// The envelope needs the count and the completeness, so everything was
		// held until now.
		doc := List(s.spec.Kind, s.spec.Version, &Collection{
			Name:           s.spec.Name,
			Items:          s.items,
			Complete:       complete,
			NextPageToken:  nextPageToken,
			NextSinceToken: s.nextSinceToken,
			Columns:        s.spec.Columns,
		})
		doc.Site = s.spec.Site
		doc.Zone = s.spec.Zone
		// Resolved now rather than when the spec was built. The spec is
		// assembled before the command runs and the scope is something the
		// command *reads*, so asking at Close is the only point where the
		// answer exists. Nothing streams here — s.streaming is false in this
		// branch, and TSV, the one format that streams, has no envelope to put
		// this in — so there is no header already on stdout to contradict.
		if s.spec.Scope != nil {
			doc.SetScope(s.spec.Scope())
		}
		return Write(s.w, doc, s.format)
	}

	// A collection with no rows still has a header: the caller asked for these
	// columns and an empty answer is still an answer.
	s.writeHeader()
	if s.out.err != nil {
		return s.out.err
	}
	return s.flush()
}

func (s *Stream) writeHeader() {
	if s.headerWritten {
		return
	}
	s.headerWritten = true

	headers := make([]string, 0, len(s.spec.Columns))
	for _, col := range s.spec.Columns {
		headers = append(headers, col.Header)
	}
	s.out.raw(joinTSV(headers))
}

func (s *Stream) flush() error {
	if f, ok := s.w.(interface{ Flush() error }); ok {
		if err := f.Flush(); err != nil {
			return errs.Runtime("WRITE_FAILED", "cannot write output").Wrap(err)
		}
	}
	return nil
}

// Truncation is everything the warning needs about a streamed collection that
// stopped early.
//
// It is a struct rather than a parameter list because most of its fields would
// be strings and ints in a row, and the two that decide the remedy sit in the
// middle of them. Close makes the same argument one type up for two values.
type Truncation struct {
	// Kind is the collection's kind, for the warning to name.
	Kind string
	// Count is how many rows reached stdout before it stopped.
	Count int
	// NextPageToken resumes, on the commands that have one. Empty is a real
	// answer here: `issue activity` merges a feed out of three projections
	// across every candidate issue, and no offset into that describes a place
	// a request can start from.
	NextPageToken string
	// PartialElement names the container inside a row that was clipped, for the
	// case where the rows are all present and something within one of them is
	// not. A buffered document is inspected for that; a streamed one cannot be,
	// because the rows it would inspect are already bytes on stdout. So the
	// command that knew says so, and empty means the ordinary case: the rows
	// themselves ran out.
	PartialElement string
	// Clipped names each place PartialElement stands for, where the command
	// can: which issue, which of its sources, and the command that reads that
	// source whole. Empty writes nothing, which is every command that has not
	// been taught to say.
	Clipped []Clip
	// StoppedBy is which bound ended it, from the only layer that knows.
	StoppedBy Stop
	// Total is how many rows the answer held before the bound cut it, where
	// the command knows: it held the whole answer, or the server counted it.
	// Zero means unknown and writes nothing.
	Total int
	// Boundary is where a sorted walk stopped, on a command that ordered by a
	// field the caller named. The zero value is unknown and writes nothing.
	Boundary Boundary
}

// Clip is one subresource of one issue that the server cut short and the
// command did not read whole.
//
// It exists because the rows cannot say this. `issue activity` renders events,
// and an issue whose thread was clipped need not hold a single event that
// passed the filters, so the issue the remedy wants read can be absent from
// every row in every format (issue 310). The warning is then the only place
// left to name it.
type Clip struct {
	// Issue is the key of the issue holding the clipped source.
	Issue string
	// Source is which of its subresources: comments, worklogs or changelog.
	Source string
	// Count is how many entries were read.
	Count int
	// Total is how many the server says there are, nil when it gave no count.
	// Absent means unknown and never zero, as everywhere else in the warning.
	Total *int
	// Read is the command that pages this source in full.
	Read string
}

// WriteStreamTruncation emits the warning that accompanies exit 3 for a
// streamed collection.
//
// The rows have already gone to stdout, so this is the only place the caller
// learns the set was not exhausted — which is exactly the arrangement §3.1
// describes for TSV, and why streaming is possible at all.
func WriteStreamTruncation(w io.Writer, t Truncation, f Format) error {
	return writeDiagnostic(w, truncationNodeFor(t), f)
}

// truncationNodeFor builds the warning without needing the document, since a
// streamed collection no longer has one by the time this is called.
func truncationNodeFor(t Truncation) *Node {
	return truncationNode(&Doc{
		Kind: t.Kind,
		Collection: &Collection{
			Name:          "items",
			Items:         make([]*Node, t.Count),
			NextPageToken: t.NextPageToken,
		},
	}, t)
}
