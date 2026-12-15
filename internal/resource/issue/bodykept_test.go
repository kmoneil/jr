package issue_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/resource/issue"
	"github.com/kmoneil/jr/internal/site"
)

// The *-kept-recorded cassettes were recorded on 2026-12-15 from the sandbox,
// against one issue made the way issue 305's was: a description whose level-3
// heading is coloured, as an issue template colours it, over a highlighted
// word, one comment with a word both coloured and highlighted, and one worklog
// whose note is underlined. Markdown can hold none of the three, so each is a
// body this tool reports as the document or refuses.
//
// Issue 305's probe held a colour alone. Since issue 337 markdown spells a
// colour, so a body holding only one converts, and the highlight is what keeps
// these bodies documents. The colour stays beside it so --lossy-body has one
// mark to keep and one to drop.
const (
	keptKey     = "AGL-29"
	keptComment = "10570"
	keptWorklog = "10094"
)

// runKeptGet runs `issue get` against the recording with the given flags, and
// returns the record, what reached stderr, and the error.
func runKeptGet(t *testing.T, set func(registry.Flags)) (*render.Doc, string, error) {
	t.Helper()
	cmd, ok := registry.Lookup("issue.get")
	if !ok {
		t.Fatal("issue get is not registered")
	}
	conn, _ := replayConn(t, "get-kept-recorded.cloud.json")
	flags := registry.NewFlags()
	flags.SetBool("with-comments", true)
	if set != nil {
		set(flags)
	}
	var stderr strings.Builder
	doc, err := cmd.Run(t.Context(), &registry.Invocation{
		Jira: &stubSession{conn: conn, kind: site.Cloud}, Args: []string{keptKey},
		Flags: flags, Format: render.XML, Stderr: &stderr,
		Progress: registry.NoProgress,
	})
	return doc, stderr.String(), err
}

// TestAColouredHeadingNoLongerCostsTheRecord is issue 305.
//
// A coloured heading refused the whole of `issue get` at exit 2, and with it
// the summary, the status and the precondition, none of which had anything
// wrong with them. The description is held exactly, so it comes back as the
// document with format="adf", and stderr says which body and why.
func TestAColouredHeadingNoLongerCostsTheRecord(t *testing.T) {
	doc, stderr, err := runKeptGet(t, nil)
	if err != nil {
		t.Fatalf("one coloured heading refused the whole record: %v", err)
	}

	for _, leaf := range []string{"summary", "status"} {
		if n, ok := doc.Record.ChildNamed(leaf); !ok || n.Text == "" {
			t.Errorf("the record lost its %s", leaf)
		}
	}
	if p, _ := doc.Record.AttrValue("precondition"); p == "" {
		t.Error("the record lost its precondition")
	}

	description, ok := doc.Record.ChildNamed("description")
	if !ok {
		t.Fatal("the record carries no description")
	}
	if format, _ := description.AttrValue("format"); format != issue.BodyADF {
		t.Errorf("description format = %q, want %q", format, issue.BodyADF)
	}
	if !json.Valid([]byte(description.Text)) ||
		!strings.Contains(description.Text, `"textColor"`) {
		t.Errorf("the description is not the document Jira sent: %s", description.Text)
	}

	comments, ok := doc.Record.ChildNamed("comments")
	if !ok || len(comments.Children) != 1 {
		t.Fatal("the record lost its comment")
	}
	body, _ := comments.Children[0].ChildNamed("body")
	if format, _ := body.AttrValue("format"); format != issue.BodyADF {
		t.Errorf("comment format = %q, want %q", format, issue.BodyADF)
	}

	if got := strings.Count(stderr, issue.BodyKeptCode); got != 2 {
		t.Errorf("%d %s warnings, want one per kept body (2):\n%s",
			got, issue.BodyKeptCode, stderr)
	}
	for _, want := range []string{
		"the description of " + keptKey,
		"comment " + keptComment + " on " + keptKey,
		"highlighted text",
		"doc &gt; paragraph &gt; text",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the warnings do not say %q:\n%s", want, stderr)
		}
	}
}

// TestRawBodyKeepsEveryBodyAndWarnsAboutNone is the other half: a caller who
// asked for the document has nothing to be told.
func TestRawBodyKeepsEveryBodyAndWarnsAboutNone(t *testing.T) {
	doc, stderr, err := runKeptGet(t, func(f registry.Flags) { f.SetBool("raw-body", true) })
	if err != nil {
		t.Fatalf("get --raw-body: %v", err)
	}
	if description, _ := doc.Record.ChildNamed("description"); description == nil {
		t.Fatal("the record carries no description")
	} else if format, _ := description.AttrValue("format"); format != issue.BodyADF {
		t.Errorf("format = %q, want %q", format, issue.BodyADF)
	}
	if strings.Contains(stderr, issue.BodyKeptCode) {
		t.Errorf("--raw-body warned about the document it was asked for:\n%s", stderr)
	}
}

// keptStream is what one streamed run against a recording produced.
type keptStream struct {
	stdout, stderr string
	err            error
}

// runKept streams a collection command against a recording, in the given
// format, after Validate. prepare runs between Validate and the stream, for a
// test that has to pin what Validate resolved against the clock.
func runKept(
	t *testing.T, command, fixture string, args []string, f render.Format,
	set func(registry.Flags), prepare func(*registry.Invocation),
) keptStream {
	t.Helper()
	return runKeptCatalogue(t, catalogueJSON, command, fixture, args, f, set, prepare)
}

// runKeptCatalogue is runKept with the field catalogue Validate resolves
// --field against, for a recording whose request names a field the shared
// stub does not list.
func runKeptCatalogue(
	t *testing.T, catalogue, command, fixture string, args []string, f render.Format,
	set func(registry.Flags), prepare func(*registry.Invocation),
) keptStream {
	t.Helper()
	cmd, ok := registry.Lookup(command)
	if !ok {
		t.Fatalf("%s is not registered", command)
	}
	conn, _ := replayConn(t, fixture)
	flags := registry.NewFlags()
	if set != nil {
		set(flags)
	}
	var stderr strings.Builder
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{body: catalogue}, conn: conn, kind: site.Cloud,
			unscoped: true,
		},
		Args: args, Flags: flags, Limit: registry.Limit{All: true},
		// The invocation's format is what the CLI resolves with no result in
		// hand, which is XML for a collection whose caller named none. Only
		// the stream is told TSV, exactly as the CLI does it.
		Format: render.XML, Stderr: &stderr, Progress: registry.NoProgress,
	}
	if n := flags.Int("limit"); n > 0 {
		inv.Limit = registry.Limit{N: n}
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if prepare != nil {
		prepare(inv)
	}

	// The columns this invocation gets, as the CLI computes them, so a flag
	// that adds one (`issue list --field description`) puts it in the TSV.
	columns := cmd.Columns
	if cmd.ColumnsFor != nil {
		columns = cmd.ColumnsFor(inv)
	}
	var stdout strings.Builder
	stream, err := render.NewStream(&stdout, f, render.StreamSpec{
		Kind: cmd.Kind(), Version: cmd.KindVersion(),
		Name: cmd.CollectionName, Columns: columns,
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	result, err := cmd.Stream(t.Context(), inv, stream)
	if err == nil {
		err = stream.Close(result.Complete, result.NextPageToken)
	}
	return keptStream{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

// assertRefusedFor checks the refusal a body markdown cannot hold earns where
// nothing beside it could say it is a document, and that its remedy names a
// way out that works there.
func assertRefusedFor(t *testing.T, got keptStream, remedy string) {
	t.Helper()
	if got.err == nil {
		t.Fatalf("a document reached a place nothing could label it:\n%s", got.stdout)
	}
	e := errs.Coerce(got.err)
	if e.Code != "ADF_UNREPRESENTABLE" || errs.ExitOf(got.err) != exitcode.Usage {
		t.Fatalf("got %s at exit %v, want ADF_UNREPRESENTABLE at exit 2",
			e.Code, errs.ExitOf(got.err))
	}
	if !strings.Contains(e.Remedy, remedy) {
		t.Errorf("the remedy does not say %q: %q", remedy, e.Remedy)
	}
	if strings.Contains(got.stdout, `"backgroundColor"`) || strings.Contains(got.stdout, `"underline"`) {
		t.Errorf("the document reached stdout anyway:\n%s", got.stdout)
	}
}

// TestATSVColumnStillRefusesADocument covers the one place the fallback does
// not reach. A TSV column carries text and nothing else, so a document in the
// body column of a comment list would be read as markdown by every caller who
// did not ask for --raw-body. The refusal stays, and names the formats that
// would carry the body with its format beside it.
func TestATSVColumnStillRefusesADocument(t *testing.T) {
	got := runKept(t, "issue.comment.list", "comments-kept-recorded.cloud.json",
		[]string{keptKey}, render.TSV, nil, nil)
	assertRefusedFor(t, got, "--format xml, json or yaml")

	got = runKept(t, "issue.worklog.list", "worklogs-kept-recorded.cloud.json",
		[]string{keptKey}, render.TSV, nil, nil)
	assertRefusedFor(t, got, "--format xml, json or yaml")
}

// TestATSVListCountsAThreadItDoesNotWrite is `issue list --with-comments`
// under TSV over a comment markdown cannot hold. TSV carries a thread as two
// numbers and no body, so the row is written and nothing is said about the
// comment. It used to be refused ADF_UNREPRESENTABLE for a body that was never
// going to be printed. In XML the same comment is in the answer, so it is
// there as the document and the warning names it.
//
// list-thread-kept.cloud.json is list-kept-recorded.cloud.json with the
// highlight taken off the description's body, so the comment is the only body
// markdown cannot hold and the description column cannot be what refuses. The
// heading keeps its colour, which markdown holds.
func TestATSVListCountsAThreadItDoesNotWrite(t *testing.T) {
	const recordedDescription = `[{"id":"description","key":"description",` +
		`"name":"Description","custom":false,"clauseNames":["description"],` +
		`"schema":{"type":"string","system":"description"}}]`
	list := func(f render.Format) keptStream {
		return runKeptCatalogue(t, recordedDescription, "issue.list",
			"list-thread-kept.cloud.json", nil, f,
			func(f registry.Flags) {
				f.SetString("jql", "key = "+keptKey)
				f.SetInt("limit", 50)
				f.SetString("field", "description")
				f.SetBool("with-comments", true)
			}, nil)
	}

	got := list(render.TSV)
	if got.err != nil {
		t.Fatalf("list --with-comments under TSV refused a body it does not print: %v",
			got.err)
	}
	if !strings.Contains(got.stdout, "\t1\t") {
		t.Errorf("the row does not count the comment:\n%s", got.stdout)
	}
	if got.stderr != "" {
		t.Errorf("TSV said something about a body it does not print:\n%s", got.stderr)
	}

	got = list(render.XML)
	if got.err != nil {
		t.Fatalf("list --with-comments --format xml: %v", got.err)
	}
	if !strings.Contains(got.stdout, `<body format="adf">`) {
		t.Errorf("the comment is not in the XML answer as the document:\n%s", got.stdout)
	}
	if !strings.Contains(got.stderr, issue.BodyKeptCode) {
		t.Errorf("nothing said the comment was kept as the document:\n%s", got.stderr)
	}
}

// TestAStructuredListCarriesTheDocument is the same two collections in the
// formats that put a format attribute beside each body.
func TestAStructuredListCarriesTheDocument(t *testing.T) {
	got := runKept(t, "issue.comment.list", "comments-kept-recorded.cloud.json",
		[]string{keptKey}, render.XML, nil, nil)
	if got.err != nil {
		t.Fatalf("comment list --format xml: %v", got.err)
	}
	if !strings.Contains(got.stdout, `<body format="adf">`) {
		t.Errorf("the comment is not reported as the document:\n%s", got.stdout)
	}
	if !strings.Contains(got.stderr, "comment "+keptComment+" on "+keptKey) {
		t.Errorf("nothing said which comment was kept:\n%s", got.stderr)
	}

	got = runKept(t, "issue.worklog.list", "worklogs-kept-recorded.cloud.json",
		[]string{keptKey}, render.JSON, nil, nil)
	if got.err != nil {
		t.Fatalf("worklog list --format json: %v", got.err)
	}
	if !strings.Contains(got.stdout, `"format": "adf"`) {
		t.Errorf("the note is not reported as the document:\n%s", got.stdout)
	}
	for _, want := range []string{
		"the note on worklog " + keptWorklog + " of " + keptKey, "underlined text",
	} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("the warning does not say %q:\n%s", want, got.stderr)
		}
	}
}

// runKeptActivity is the feed over the probe issue, with the window pinned
// before any event and the four kinds the recording was made with.
func runKeptActivity(t *testing.T, f render.Format, set func(registry.Flags)) keptStream {
	t.Helper()
	return runKept(t, "issue.activity", "activity-kept-recorded.cloud.json", nil, f,
		func(flags registry.Flags) {
			flags.SetString("since", "-1d")
			flags.SetString("jql", "key = "+keptKey)
			flags.SetInt("page-size", 50)
			for _, k := range recordedEventKinds {
				flags.SetString("kind", k)
			}
			if set != nil {
				set(flags)
			}
		},
		func(inv *registry.Invocation) { inv.SetValue(activitySinceKey, farPast) })
}

// TestTheFeedWarnsOnlyAboutBodiesItWrites holds the warning to the record
// being written rather than decoded.
//
// `issue activity` decodes every inlined body before its filters and its limit
// decide which events are the answer. Newest first, the probe issue's feed is
// the three field changes logging the work made, the worklog, and then the
// comment, so --limit 4 writes the worklog and not the comment, and a warning
// about the comment would send somebody looking for a body that is not there.
func TestTheFeedWarnsOnlyAboutBodiesItWrites(t *testing.T) {
	got := runKeptActivity(t, render.XML, nil)
	if got.err != nil {
		t.Fatalf("activity --format xml: %v", got.err)
	}
	if n := strings.Count(got.stderr, issue.BodyKeptCode); n != 2 {
		t.Errorf("%d warnings for two kept bodies:\n%s", n, got.stderr)
	}

	got = runKeptActivity(t, render.XML, func(f registry.Flags) { f.SetInt("limit", 4) })
	if got.err != nil {
		t.Fatalf("activity --limit 4: %v", got.err)
	}
	if !strings.Contains(got.stderr, "worklog "+keptWorklog) {
		t.Errorf("the written worklog's note was not warned about:\n%s", got.stderr)
	}
	if strings.Contains(got.stderr, "comment "+keptComment) {
		t.Errorf("a comment the feed did not write was warned about:\n%s", got.stderr)
	}
}

// TestTheFeedRefusesOnlyWhereABodyCannotBeWritten covers the three shapes of
// the default TSV feed: a body column, which refuses; no body column, which
// has nothing to refuse over; and a bound, which cannot cut a document in any
// format and says to drop the bound rather than to pass --raw-body, which is
// refused beside it.
func TestTheFeedRefusesOnlyWhereABodyCannotBeWritten(t *testing.T) {
	assertRefusedFor(t, runKeptActivity(t, render.TSV, nil), "--format xml, json or yaml")

	got := runKeptActivity(t, render.TSV, func(f registry.Flags) { f.SetBool("no-body", true) })
	if got.err != nil {
		t.Errorf("--no-body refused over a body it does not print: %v", got.err)
	}
	if strings.Contains(got.stderr, issue.BodyKeptCode) {
		t.Errorf("--no-body warned about a body it does not print:\n%s", got.stderr)
	}

	assertRefusedFor(t,
		runKeptActivity(t, render.XML, func(f registry.Flags) { f.SetInt("body-chars", 5) }),
		"--body-chars cannot cut a document")
}

// TestABodyThisToolCannotReadNamesACommandThatTakesRawBody is `issue list
// --field description` over a description adf.Parse refuses. Every refusal
// used to say "--raw-body emits the document exactly as Jira sent it", and
// `issue list` does not take --raw-body, so following it exited 2 on an unknown
// flag. The remedy now names `issue get --raw-body`, which every build has.
//
// list-unreadable.cloud.json is list-kept-recorded.cloud.json with the
// description's root node made a paragraph, the one shape Parse refuses that a
// server could plausibly send.
func TestABodyThisToolCannotReadNamesACommandThatTakesRawBody(t *testing.T) {
	const recordedDescription = `[{"id":"description","key":"description",` +
		`"name":"Description","custom":false,"clauseNames":["description"],` +
		`"schema":{"type":"string","system":"description"}}]`
	got := runKeptCatalogue(t, recordedDescription, "issue.list",
		"list-unreadable.cloud.json", nil, render.XML,
		func(f registry.Flags) {
			f.SetString("jql", "key = "+keptKey)
			f.SetInt("limit", 50)
			f.SetString("field", "description")
			f.SetBool("with-comments", true)
		}, nil)
	if got.err == nil {
		t.Fatal("a description this tool cannot read was listed")
	}
	e := errs.Coerce(got.err)
	if e.Code != "MALFORMED_ADF" {
		t.Fatalf("code = %q, want MALFORMED_ADF", e.Code)
	}
	if !strings.Contains(e.Remedy, "issue get <key> --raw-body") {
		t.Errorf("the remedy does not name a command that takes --raw-body: %q", e.Remedy)
	}
	if strings.HasPrefix(e.Remedy, "--raw-body") {
		t.Errorf("the remedy offers --raw-body as a flag of issue list, which has none: %q",
			e.Remedy)
	}
}
