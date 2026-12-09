package render_test

import (
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/render"
)

func streamSpec() render.StreamSpec {
	return render.StreamSpec{
		Kind:    "issue.list",
		Version: 1,
		Name:    "issues",
		Columns: []render.Column{
			{Header: "key", Path: "@key"},
			{Header: "summary", Path: "summary"},
			{Header: "status", Path: "status"},
			{Header: "assignee", Path: "assignee@display"},
			{Header: "updated", Path: "updated"},
		},
	}
}

// TestStreamedTSVIsByteIdenticalToBuffered is the property that makes streaming
// safe to adopt: the output contract does not change because the rows happened
// to leave the process at a different time.
func TestStreamedTSVIsByteIdenticalToBuffered(t *testing.T) {
	doc := sampleCollection(true)

	var buffered strings.Builder
	if err := render.Write(&buffered, doc, render.TSV); err != nil {
		t.Fatalf("buffered write: %v", err)
	}

	// Stream the same items, one page at a time, in a few different shapes.
	for _, pageSize := range []int{1, 2, 5} {
		var streamed strings.Builder
		s, err := render.NewStream(&streamed, render.TSV, streamSpec())
		if err != nil {
			t.Fatalf("new stream: %v", err)
		}
		items := doc.Collection.Items
		for i := 0; i < len(items); i += pageSize {
			if err := s.Write(items[i:min(i+pageSize, len(items))]...); err != nil {
				t.Fatalf("write: %v", err)
			}
		}
		if err := s.Close(true, ""); err != nil {
			t.Fatalf("close: %v", err)
		}
		if streamed.String() != buffered.String() {
			t.Errorf("page size %d differs from buffered\n--- buffered ---\n%s\n--- streamed ---\n%s",
				pageSize, buffered.String(), streamed.String())
		}
	}
}

// TestStructuredFormatsMatchBuffered asserts the formats that cannot stream
// still produce exactly what the buffered path produces.
func TestStructuredFormatsMatchBuffered(t *testing.T) {
	for _, f := range []render.Format{render.XML, render.JSON, render.YAML} {
		t.Run(string(f), func(t *testing.T) {
			doc := sampleCollection(true)

			var buffered strings.Builder
			if err := render.Write(&buffered, doc, f); err != nil {
				t.Fatalf("buffered: %v", err)
			}

			var streamed strings.Builder
			s, err := render.NewStream(&streamed, f, streamSpec())
			if err != nil {
				t.Fatalf("new stream: %v", err)
			}
			if render.Streams(f) {
				t.Fatalf("%s claims to stream, but its envelope needs the final count", f)
			}
			for _, item := range doc.Collection.Items {
				if err := s.Write(item); err != nil {
					t.Fatalf("write: %v", err)
				}
			}
			if err := s.Close(true, ""); err != nil {
				t.Fatalf("close: %v", err)
			}
			if streamed.String() != buffered.String() {
				t.Errorf("streamed %s differs\n--- want ---\n%s\n--- got ---\n%s",
					f, buffered.String(), streamed.String())
			}
		})
	}
}

// TestRowsAppearBeforeClose is the whole point. A caller piping to head must see
// data without waiting for the last page.
func TestRowsAppearBeforeClose(t *testing.T) {
	var out strings.Builder
	s, err := render.NewStream(&out, render.TSV, streamSpec())
	if err != nil {
		t.Fatalf("new stream: %v", err)
	}

	items := sampleCollection(true).Collection.Items
	if err := s.Write(items[0]); err != nil {
		t.Fatalf("write: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "ENG-101") {
		t.Fatalf("the first row was buffered rather than written:\n%s", got)
	}
	if !strings.HasPrefix(got, "key\t") {
		t.Errorf("no header preceded the first row:\n%s", got)
	}
	// And nothing from a later page has appeared.
	if strings.Contains(got, "ENG-102") {
		t.Errorf("a row that was never written appeared:\n%s", got)
	}
}

// TestEmptyStreamStillHasAHeader covers a result with no rows: the caller asked
// for these columns, and an empty answer is still an answer.
func TestEmptyStreamStillHasAHeader(t *testing.T) {
	for _, f := range render.Formats() {
		var out strings.Builder
		s, err := render.NewStream(&out, f, streamSpec())
		if err != nil {
			t.Fatalf("new stream: %v", err)
		}
		if err := s.Close(true, ""); err != nil {
			t.Fatalf("close: %v", err)
		}
		if out.Len() == 0 {
			t.Errorf("%s: an empty result produced no output at all", f)
		}
		if f == render.TSV && !strings.HasPrefix(out.String(), "key\t") {
			t.Errorf("TSV: an empty result has no header:\n%s", out.String())
		}
	}
}

// TestABatchOfNothingWritesNothing holds the header to the first row.
//
// A walk hands the stream every page it reads, and the page that says there is
// nothing is an empty batch. Writing the header for it put bytes on stdout
// while the command could still refuse the answer, which is what `issue list`
// does when no rows came back over a project Jira does not know. The header of
// a collection that ends empty is Close's to write, and it is written once
// whichever of the two gets there first.
func TestABatchOfNothingWritesNothing(t *testing.T) {
	var out strings.Builder
	s, err := render.NewStream(&out, render.TSV, streamSpec())
	if err != nil {
		t.Fatalf("new stream: %v", err)
	}
	if err := s.Write(); err != nil {
		t.Fatalf("write of nothing: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a batch of nothing reached stdout: %q", out.String())
	}

	// A row after it still gets its header, once.
	if err := s.Write(sampleCollection(true).Collection.Items[0]); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := s.Close(true, ""); err != nil {
		t.Fatalf("close: %v", err)
	}
	got := out.String()
	if !strings.HasPrefix(got, "key\t") {
		t.Errorf("no header preceded the first row:\n%s", got)
	}
	if n := strings.Count(got, "key\t"); n != 1 {
		t.Errorf("the header was written %d times:\n%s", n, got)
	}

	// And a collection that is only ever handed nothing ends with one.
	var empty strings.Builder
	e, err := render.NewStream(&empty, render.TSV, streamSpec())
	if err != nil {
		t.Fatalf("new stream: %v", err)
	}
	if err := e.Write(); err != nil {
		t.Fatalf("write of nothing: %v", err)
	}
	if err := e.Close(true, ""); err != nil {
		t.Fatalf("close: %v", err)
	}
	if !strings.HasPrefix(empty.String(), "key\t") {
		t.Errorf("an empty result has no header:\n%q", empty.String())
	}
}

// TestTruncatedStreamCarriesItsToken checks the structured formats still report
// completeness correctly when the rows arrived incrementally.
func TestTruncatedStreamCarriesItsToken(t *testing.T) {
	var out strings.Builder
	s, err := render.NewStream(&out, render.XML, streamSpec())
	if err != nil {
		t.Fatalf("new stream: %v", err)
	}
	if err := s.Write(sampleCollection(true).Collection.Items[0]); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := s.Close(false, "eyJvIjoxfQ"); err != nil {
		t.Fatalf("close: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, `complete="false"`) {
		t.Errorf("a truncated stream claims to be complete:\n%s", got)
	}
	if !strings.Contains(got, "eyJvIjoxfQ") {
		t.Errorf("the resume token was dropped:\n%s", got)
	}
}

// TestCompleteStreamRejectsAToken keeps the invariant that a complete result
// never offers a cursor, in the streaming path too.
func TestCompleteStreamRejectsAToken(t *testing.T) {
	var out strings.Builder
	s, err := render.NewStream(&out, render.TSV, streamSpec())
	if err != nil {
		t.Fatalf("new stream: %v", err)
	}
	if err := s.Close(true, "leftover"); err == nil {
		t.Fatal("a complete stream accepted a next-page token")
	}
}

func TestStreamValidatesItsSpecBeforeWriting(t *testing.T) {
	cases := map[string]render.StreamSpec{
		"no kind":         {Version: 1, Name: "issues", Columns: []render.Column{{Header: "k", Path: "@k"}}},
		"no version":      {Kind: "k", Name: "issues", Columns: []render.Column{{Header: "k", Path: "@k"}}},
		"no container":    {Kind: "k", Version: 1, Columns: []render.Column{{Header: "k", Path: "@k"}}},
		"no columns":      {Kind: "k", Version: 1, Name: "issues"},
		"bad column path": {Kind: "k", Version: 1, Name: "issues", Columns: []render.Column{{Header: "k", Path: "a@b/c"}}},
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			if _, err := render.NewStream(&out, render.TSV, spec); err == nil {
				t.Fatal("a malformed spec was accepted")
			}
			if out.Len() != 0 {
				t.Errorf("bytes were written before the spec was rejected:\n%s", out.String())
			}
		})
	}
}

func TestStreamRejectsMixedItems(t *testing.T) {
	for _, f := range []render.Format{render.TSV, render.XML} {
		var out strings.Builder
		s, err := render.NewStream(&out, f, streamSpec())
		if err != nil {
			t.Fatalf("new stream: %v", err)
		}
		if err := s.Write(render.El("issue").Attr("key", "ENG-1")); err != nil {
			t.Fatalf("write: %v", err)
		}
		if err := s.Write(render.El("epic").Attr("key", "ENG-2")); err == nil {
			t.Errorf("%s: a stream accepted two different item elements", f)
		}
	}
}

func TestStreamRejectsWritesAfterClose(t *testing.T) {
	var out strings.Builder
	s, err := render.NewStream(&out, render.TSV, streamSpec())
	if err != nil {
		t.Fatalf("new stream: %v", err)
	}
	if err := s.Close(true, ""); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := s.Write(render.El("issue").Attr("key", "ENG-1")); err == nil {
		t.Error("a closed stream accepted a write")
	}
}

func TestStreamCounts(t *testing.T) {
	for _, f := range render.Formats() {
		var out strings.Builder
		s, err := render.NewStream(&out, f, streamSpec())
		if err != nil {
			t.Fatalf("new stream: %v", err)
		}
		for _, item := range sampleCollection(true).Collection.Items {
			if err := s.Write(item); err != nil {
				t.Fatalf("write: %v", err)
			}
		}
		if s.Count() != 2 {
			t.Errorf("%s: Count = %d, want 2", f, s.Count())
		}
		_ = s.Close(true, "")
	}
}

// TestAClippedElementKeepsItsTotal is the one place the warning already wrote a
// `total`: beside the count of a container clipped inside a row. A collection
// total there would be a second number under the same name, so the element's
// case writes none, whatever the command knew.
func TestAClippedElementKeepsItsTotal(t *testing.T) {
	var out strings.Builder
	err := render.WriteStreamTruncation(&out, render.Truncation{
		Kind: "issue.activity", Count: 2, PartialElement: "event", Total: 5,
	}, render.TSV)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if strings.Contains(out.String(), "total") {
		t.Errorf("a clipped-element warning carries a collection total:\n%s", out.String())
	}
}

// TestACutWalkStatesItsTotalAndWhereItStopped is the accepting side of the two
// guards whose refusing side the tests around it hold: rows that ran out
// against a bound write the total they were cut from beside the count, and the
// boundary after it, in the order docs/output-contract.md shows them.
//
// Nothing in this package asserted either one. The commands that know a total
// or a boundary are tested where they live, in internal/cli, and a mutation
// sweep runs a package against its own tests: a guard here that let neither
// through went unnoticed by all of them (issue 252).
func TestACutWalkStatesItsTotalAndWhereItStopped(t *testing.T) {
	var out strings.Builder
	err := render.WriteStreamTruncation(&out, render.Truncation{
		Kind: "issue.list", Count: 2, Total: 5, NextPageToken: "eyJvIjoyfQ",
		Boundary: render.Boundary{Field: "updated", Order: "desc", Reached: "2026-05-09T14:20:00Z"},
	}, render.TSV)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	want := "count\t2\ntotal\t5\nsort\tupdated\norder\tdesc\n" +
		"reached\t2026-05-09T14:20:00Z\nnext-page-token\teyJvIjoyfQ\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("the warning does not say how far the walk got:\n%s\nwant it to hold:\n%s",
			out.String(), want)
	}
}

// TestAClippedElementSaysNothingOfTheSort holds the boundary to the same terms
// as the total. It describes rows that ran out against a bound, and a clipped
// element's warning is about something inside a row: every row is there, so
// `reached` beside the element's name would say the walk stopped where it did
// not.
func TestAClippedElementSaysNothingOfTheSort(t *testing.T) {
	var out strings.Builder
	err := render.WriteStreamTruncation(&out, render.Truncation{
		Kind: "issue.list", Count: 2, PartialElement: "comments",
		Boundary: render.Boundary{Field: "updated", Order: "desc", Reached: "2026-05-09T14:20:00Z"},
	}, render.TSV)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	for _, leaf := range []string{"sort", "order", "reached"} {
		if strings.Contains(out.String(), "\n"+leaf+"\t") {
			t.Errorf("a clipped-element warning carries the boundary's %q:\n%s", leaf, out.String())
		}
	}
}

// TestAClippedElementNamesWhereItWasClipped is the warning's half of issue
// 310. `element event` said a feed was missing something and not where, and
// the rows could not say either: the clipped issue need not be in one.
//
// The list is a container in every format, so one clipped source and thirty
// are the same shape. JSON is asserted for that reason: a repeated leaf would
// have been an object for one and an array for two.
func TestAClippedElementNamesWhereItWasClipped(t *testing.T) {
	total := 50
	clip := render.Truncation{
		Kind: "issue.activity", Count: 57, PartialElement: "event",
		Clipped: []render.Clip{{
			Issue: "ENG-412", Source: "comments", Count: 20, Total: &total,
			Read: "jr issue comment list ENG-412 --limit all",
		}, {
			Issue: "ENG-7", Source: "worklogs", Count: 100,
			Read: "jr issue worklog list ENG-7 --limit all",
		}},
	}

	var tsv strings.Builder
	if err := render.WriteStreamTruncation(&tsv, clip, render.TSV); err != nil {
		t.Fatalf("write: %v", err)
	}
	want := "element\tevent\n" +
		"clipped/@count\t2\n" +
		"clipped/source[0]/@issue\tENG-412\n" +
		"clipped/source[0]/@name\tcomments\n" +
		"clipped/source[0]/@count\t20\n" +
		"clipped/source[0]/@total\t50\n" +
		"clipped/source[0]/@read\tjr issue comment list ENG-412 --limit all\n" +
		"clipped/source[1]/@issue\tENG-7\n" +
		"clipped/source[1]/@name\tworklogs\n" +
		"clipped/source[1]/@count\t100\n" +
		"clipped/source[1]/@read\tjr issue worklog list ENG-7 --limit all\n" +
		"remedy\t"
	if !strings.Contains(tsv.String(), want) {
		t.Errorf("the warning does not name what was clipped:\n%s\nwant it to hold:\n%s",
			tsv.String(), want)
	}
	if strings.Contains(tsv.String(), "read that subresource with the command that pages it") {
		t.Errorf("the remedy still tells the caller to find the command itself:\n%s",
			tsv.String())
	}

	clip.Clipped = clip.Clipped[:1]
	var doc strings.Builder
	if err := render.WriteStreamTruncation(&doc, clip, render.JSON); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !strings.Contains(strings.Join(strings.Fields(doc.String()), ""), `"source":[{`) {
		t.Errorf("one clipped source is not an array of one:\n%s", doc.String())
	}
}

// TestAClippedElementNobodyNamedKeepsItsRemedy holds the old warning for the
// commands that have not been taught to name their clips: no empty list, and
// the generic remedy, which is still true of them.
func TestAClippedElementNobodyNamedKeepsItsRemedy(t *testing.T) {
	var out strings.Builder
	err := render.WriteStreamTruncation(&out, render.Truncation{
		Kind: "issue.list", Count: 2, PartialElement: "comments",
	}, render.TSV)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if strings.Contains(out.String(), "clipped") {
		t.Errorf("a warning with nothing named carries a clipped list:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "read that subresource with the command that pages it") {
		t.Errorf("the generic remedy is gone:\n%s", out.String())
	}
}
