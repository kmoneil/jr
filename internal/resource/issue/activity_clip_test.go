package issue_test

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// The recorded Cloud thread on AGL-3 is comments 6 to 25 of 25, and the oldest
// one it holds was written at this second. Five comments share the second, and
// the five the server left out are older still or share it too.
const oldestHeldComment = "2026-11-06T15:57:52Z"

// TestAClippedFeedNamesTheIssueAndTheSource is issue 310's first half.
//
// The warning said `element event` and a remedy to "read that subresource with
// the command that pages it", and named neither the issue nor the subresource.
// The description promised the rows would say, and they cannot: rows are
// events, and the issue whose thread was clipped held none of the caller's, so
// it was in no row of any format. Finding it took fifteen sweeps of bisection.
//
// The recording is the real case: Cloud sent 20 of AGL-3's 25 comments.
func TestAClippedFeedNamesTheIssueAndTheSource(t *testing.T) {
	_, result, _ := runActivity(t, nil)

	if result.Complete {
		t.Fatal("a feed missing five comments reported itself complete")
	}
	if len(result.Clipped) != 1 {
		t.Fatalf("clipped = %+v, want the one clipped thread", result.Clipped)
	}
	got := result.Clipped[0]
	if got.Issue != "AGL-3" || got.Source != "comments" {
		t.Errorf("clipped names %s %s, want AGL-3 comments", got.Issue, got.Source)
	}
	if got.Count != 20 || got.Total == nil || *got.Total != 25 {
		t.Errorf("clipped counts %d of %v, want 20 of 25", got.Count, got.Total)
	}
	if want := "jr issue comment list AGL-3 --limit all"; got.Read != want {
		t.Errorf("read = %q, want %q", got.Read, want)
	}
}

// TestATailOlderThanSinceIsNotClipped is issue 310's second half.
//
// Cloud inlines the newest twenty comments and says where in the thread they
// start. When the oldest of those twenty is already before --since, every
// comment the server left out is older again, and the window excludes all of
// them: nothing the caller asked for is missing. The run used to exit 3 anyway,
// about comments it would have dropped had it held them.
//
// The second case is the boundary, and it is why the comparison is strict. The
// feed's instants are whole seconds, so a comment left out can share the oldest
// held one's second. A window that opens on that second can be missing it.
func TestATailOlderThanSinceIsNotClipped(t *testing.T) {
	for _, tc := range []struct {
		name, since string
		complete    bool
	}{
		{"the window opens after the oldest comment held", "2026-11-06T15:57:53Z", true},
		{"the window opens on the oldest comment held", oldestHeldComment, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, result, _ := runActivityOn(t, site.Cloud,
				"activity-recorded.cloud.json", "key = AGL-3", tc.since)

			if result.Complete != tc.complete {
				t.Errorf("complete = %t, want %t (clipped: %+v)",
					result.Complete, tc.complete, result.Clipped)
			}
			if tc.complete && len(result.Clipped) != 0 {
				t.Errorf("a complete feed names clipped sources: %+v", result.Clipped)
			}
			if !strings.Contains(out, "\tcomment\t") {
				t.Fatalf("no comment in the window, so this asserts nothing:\n%s", out)
			}
		})
	}
}

// TestAHeadPageIsClippedWhateverItsDates holds the exemption to a page known
// to be the tail of its source.
//
// "Its oldest entry is before --since" proves nothing about a page that starts
// at zero and stops short: what is missing there is newer, not older, and can
// be inside the window. Cloud's comment page says where it starts, so a page
// that does not start past zero is never excused.
func TestAHeadPageIsClippedWhateverItsDates(t *testing.T) {
	cassette := recordedShape(t, "activity-recorded.cloud.json")
	var rewrote bool
	for k, it := range cassette.Interactions {
		if !strings.HasSuffix(it.Request.Path, "/search/jql") {
			continue
		}
		body := strings.Replace(it.Response.Body, `"startAt":5`, `"startAt":0`, 1)
		rewrote = body != it.Response.Body
		cassette.Interactions[k].Response.Body = body
	}
	if !rewrote {
		t.Fatal("the recorded thread no longer starts at 5; this rewrote nothing")
	}
	conn, _ := replayFrom(t, cassette)

	_, result := runActivityWithConn(t, conn, recordedEventKinds, "2026-11-06T15:57:53Z")

	if result.Complete {
		t.Fatal("the first twenty of twenty-five comments were called the whole window")
	}
	if len(result.Clipped) != 1 || result.Clipped[0].Source != "comments" {
		t.Errorf("clipped = %+v, want AGL-3's comments", result.Clipped)
	}
}

// TestAChangelogTailOlderThanSinceIsNotClipped is the same rule for the
// changelog, which is clipped by a different route.
//
// Past a hundred saves the top-up asks the paged route for the newest hundred,
// so what it holds is the tail and what it lacks is older. historySaves writes
// one save a second from 14:00:00Z, so of 150 the tail is saves 50 to 149 and
// its oldest was made at 14:00:50Z.
func TestAChangelogTailOlderThanSinceIsNotClipped(t *testing.T) {
	for _, tc := range []struct {
		name, since string
		complete    bool
		rows        int
	}{
		{"the window opens after the oldest save held", "2026-08-17T14:01:00Z", true, 90},
		{"the window opens on the oldest save held", "2026-08-17T14:00:50Z", false, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			history := historySaves(150)
			projection := slices.Clone(history[110:])
			slices.Reverse(projection) // Cloud's projection is newest first.
			server := &feedServer{
				issues:  []string{feedIssue("ENG-1", 150, projection...)},
				history: map[string][]string{"ENG-1": history},
			}
			conn, err := transport.New(transport.Options{
				BaseURL:    "https://recorded.invalid",
				HTTPClient: &http.Client{Transport: server},
				Retries:    -1,
			})
			if err != nil {
				t.Fatalf("transport: %v", err)
			}

			out, result := runActivityWithConn(t, conn, []string{"field"}, tc.since)

			if want := []string{"ENG-1 startAt=50"}; !slices.Equal(server.historyAsks, want) {
				t.Fatalf("changelog requests = %q, want %q", server.historyAsks, want)
			}
			if rows := strings.Count(out, "\n") - 1; rows != tc.rows {
				t.Errorf("%d rows, want %d", rows, tc.rows)
			}
			if result.Complete != tc.complete {
				t.Fatalf("complete = %t, want %t (clipped: %+v)",
					result.Complete, tc.complete, result.Clipped)
			}
			if tc.complete {
				return
			}
			if len(result.Clipped) != 1 {
				t.Fatalf("clipped = %+v, want the one changelog", result.Clipped)
			}
			got := result.Clipped[0]
			if got.Issue != "ENG-1" || got.Source != "changelog" ||
				got.Count != 100 || got.Total == nil || *got.Total != 150 {
				t.Errorf("clipped = %+v, want ENG-1 changelog, 100 of 150", got)
			}
			if want := "jr issue history ENG-1 --limit all"; got.Read != want {
				t.Errorf("read = %q, want %q", got.Read, want)
			}
		})
	}
}

// runActivityWithConn drives `issue activity` over a conversation the caller
// built, with the kinds and the window's opening instant it names.
func runActivityWithConn(
	t *testing.T, conn *transport.Client, kinds []string, since string,
) (string, registry.StreamResult) {
	t.Helper()

	cmd, ok := registry.Lookup("issue.activity")
	if !ok {
		t.Fatal("issue activity is not registered")
	}
	flags := registry.NewFlags()
	flags.SetString("since", "-1d")
	flags.SetString("jql", "key = AGL-3")
	flags.SetInt("page-size", 50)
	for _, k := range kinds {
		flags.SetString("kind", k)
	}
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{body: catalogueJSON}, conn: conn,
			kind: site.Cloud, unscoped: true,
		},
		Flags: flags, Limit: registry.Limit{All: true},
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}
	// The conversation is fixed in time, so the window is pinned after
	// Validate resolved one against the clock.
	inv.SetValue(activitySinceKey, since)

	var buf strings.Builder
	stream, err := render.NewStream(&buf, render.TSV, render.StreamSpec{
		Kind: cmd.Kind(), Version: cmd.KindVersion(),
		Name: cmd.CollectionName, Columns: cmd.Columns,
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	result, err := cmd.Stream(t.Context(), inv, stream)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if err := stream.Close(result.Complete, result.NextPageToken); err != nil {
		t.Fatalf("close: %v", err)
	}
	return buf.String(), result
}
