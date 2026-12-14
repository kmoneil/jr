package issue_test

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// recordedMyself is the account the recording was made as. The JQL bound is
// written in the account's own zone, so the stub's account, in another zone,
// would ask for a different minute than the one recorded.
func recordedMyself(t *testing.T, fixture string) string {
	t.Helper()
	cassette, err := transport.LoadCassette(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatalf("load %s: %v", fixture, err)
	}
	for _, i := range cassette.Interactions {
		if strings.HasSuffix(i.Request.Path, "/myself") {
			return i.Response.Body
		}
	}
	t.Fatalf("%s holds no /myself", fixture)
	return ""
}

// runRecordedFeed drives `issue changes --jql 'project = ENG'` against one of
// the chained Data Center recordings scripts/dc/record-feed.sh makes, in XML,
// and fails if the run asks for anything the recording does not hold.
func runRecordedFeed(t *testing.T, fixture, since string) (string, registry.StreamResult) {
	t.Helper()
	cmd, ok := registry.Lookup("issue.changes")
	if !ok {
		t.Fatal("issue changes is not registered")
	}
	conn, replayer := replayConn(t, fixture)
	flags := registry.NewFlags()
	flags.SetString("since", since)
	flags.SetString("jql", "project = ENG")
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{
				body:   catalogueJSON,
				byPath: map[string]string{"myself": recordedMyself(t, fixture)},
			},
			conn: conn, kind: site.DataCenter, unscoped: true,
		},
		Flags: flags, Limit: registry.Limit{All: true},
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}
	var buf strings.Builder
	stream, err := render.NewStream(&buf, render.XML, render.StreamSpec{
		Kind: cmd.Kind(), Version: cmd.KindVersion(),
		Name: cmd.CollectionName, Columns: cmd.Columns,
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	result, err := cmd.Stream(t.Context(), inv, stream)
	if err != nil {
		t.Fatalf("%s: %v", fixture, err)
	}
	if err := stream.Close(result.Complete, result.NextPageToken); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := replayer.Unmatched(); len(got) != 0 {
		t.Fatalf("%s: asked for something outside the recording: %v", fixture, got)
	}
	return buf.String(), result
}

// xmlSinceToken is the cursor in an XML answer.
func xmlSinceToken(t *testing.T, doc string) string {
	t.Helper()
	_, rest, ok := strings.Cut(doc, "<next-since-token>")
	token, _, closed := strings.Cut(rest, "</next-since-token>")
	if !ok || !closed || token == "" {
		t.Fatalf("no next-since-token in:\n%s", doc)
	}
	return token
}

// recordedChangeIDs is the change ids an XML answer reports, in order.
func recordedChangeIDs(doc string) []string {
	var ids []string
	for line := range strings.SplitSeq(doc, "\n") {
		_, rest, ok := strings.Cut(line, "<change issue=")
		if !ok {
			continue
		}
		_, rest, ok = strings.Cut(rest, ` id="`)
		if !ok {
			continue
		}
		id, _, _ := strings.Cut(rest, `"`)
		ids = append(ids, id)
	}
	return ids
}

// TestTheFeedChainsAcrossRecordedDataCenterPolls is three polls a real Data
// Center answered, each from the token the one before it printed
// (scripts/dc/record-feed.sh). Until these, the feed had only met stubs.
//
// Poll 2 follows two edits, to ENG-2 and ENG-4, made in one second between
// the polls; both are reported once, and nothing poll 1 reported comes back.
// Poll 3 ran 70 ms after poll 2, in the second after poll 2's bound, so its
// window is empty and the same token comes back.
//
// This is evidence that the requests and the cursor hold against a real
// server, not a regression test for issue 321. That race needs a change
// written inside a poll's own second after its search, which a recording
// cannot place on purpose; TestAChangeWrittenInAPollsOwnSecondIsReportedByTheNext
// stages it against a stub.
func TestTheFeedChainsAcrossRecordedDataCenterPolls(t *testing.T) {
	one, r1 := runRecordedFeed(t, "changes-poll1-recorded.datacenter.json", "-10m")
	if !r1.Complete {
		t.Error("poll 1 reported itself partial")
	}
	if got, want := strings.Join(recordedChangeIDs(one), " "),
		"10126 10127 10128 10129 10130"; got != want {
		t.Errorf("poll 1 reported %s, want %s, oldest first:\n%s", got, want, one)
	}

	two, r2 := runRecordedFeed(t, "changes-poll2-recorded.datacenter.json", xmlSinceToken(t, one))
	if !r2.Complete {
		t.Error("poll 2 reported itself partial")
	}
	if got, want := strings.Join(recordedChangeIDs(two), " "), "10131 10132"; got != want {
		t.Errorf("poll 2 reported %s, want the two edits made in one second, %s:\n%s",
			got, want, two)
	}
	for _, edit := range []string{`issue="ENG-2" id="10131"`, `issue="ENG-4" id="10132"`} {
		if !strings.Contains(two, edit) {
			t.Errorf("poll 2 does not report %s:\n%s", edit, two)
		}
	}

	three, r3 := runRecordedFeed(t, "changes-poll3-recorded.datacenter.json", xmlSinceToken(t, two))
	if !r3.Complete {
		t.Error("poll 3 reported itself partial")
	}
	if ids := recordedChangeIDs(three); len(ids) != 0 {
		t.Errorf("poll 3 reported %v with nothing new:\n%s", ids, three)
	}
	if got, want := xmlSinceToken(t, three), xmlSinceToken(t, two); got != want {
		t.Errorf("poll 3's empty window moved the cursor from %s to %s", want, got)
	}
}
