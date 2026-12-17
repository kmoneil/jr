package issue_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/resource/issue"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// everyRow is the unbounded limit, which is what a poll normally runs with.
var everyRow = registry.Limit{All: true}

// The site's clock, and the window bound derived from it: the last second that
// clock had finished. Fixed, because a feed whose test moved with the wall clock
// would assert a different thing every run.
const (
	feedServerTime = "2026-08-17T09:30:00.000-0500" // 14:30:00Z.
	feedThrough    = "2026-08-17T14:29:59Z"
)

// feedSave is one changelog entry as Jira sends it.
func feedSave(id, created, field, from, to string) string {
	return fmt.Sprintf(`{"id":%q,"created":%q,
		"author":{"accountId":"000000:aaa","displayName":"Ada Lovelace"},
		"items":[{"field":%q,"fieldtype":"jira","fromString":%q,"toString":%q}]}`,
		id, created, field, from, to)
}

// feedIssue is one search row carrying a changelog projection.
//
// total is what the server says the changelog holds, which is the number that
// decides whether the projection was clipped. Passing more than len(saves) is
// how a test says "Cloud sent forty of fifty-eight".
func feedIssue(key string, total int, saves ...string) string {
	return fmt.Sprintf(`{"key":%q,"fields":{"summary":"a row"},
		"changelog":{"startAt":0,"maxResults":%d,"total":%d,"histories":[%s]}}`,
		key, len(saves), total, strings.Join(saves, ","))
}

// feedServer answers the three requests one poll makes: the site's clock, the
// account's timezone, and the search.
//
// It is a stub rather than a cassette because what is under test is the window
// arithmetic and the cursor, not the shape of a Jira response — that shape is
// already evidenced by activity-recorded.cloud.json, whose changelog projection
// this mirrors, down to the bound it reports.
type feedServer struct {
	issues []string
	// pages, when set, replaces issues: one response each, with Cloud's cursor
	// naming the next.
	pages    [][]string
	searches int
	queries  []string
	// history is the whole changelog of an issue, oldest first, served from
	// Cloud's paged /issue/{key}/changelog the way Cloud serves it. A key with
	// no entry is answered 404, so a top-up nobody expected fails the run
	// rather than reading an empty page as an answer.
	history map[string][]string
	// historyAsks is every changelog request, as "KEY startAt=N".
	historyAsks []string
	// clock, when set, is the serverTime this stub answers instead of
	// feedServerTime, so a test can move the site's clock between two polls.
	clock string
}

// changelogPage answers one request to the paged changelog route.
func (f *feedServer) changelogPage(r *http.Request) (int, string) {
	parts := strings.Split(r.URL.Path, "/")
	key := parts[len(parts)-2]
	startAt, _ := strconv.Atoi(r.URL.Query().Get("startAt"))
	maxResults, _ := strconv.Atoi(r.URL.Query().Get("maxResults"))
	f.historyAsks = append(f.historyAsks, fmt.Sprintf("%s startAt=%d", key, startAt))
	saves, ok := f.history[key]
	if !ok {
		return http.StatusNotFound, `{"errorMessages":["no history in this stub"]}`
	}
	end := min(startAt+maxResults, len(saves))
	start := min(startAt, end)
	return http.StatusOK, fmt.Sprintf(
		`{"startAt":%d,"maxResults":%d,"total":%d,"isLast":%t,"values":[%s]}`,
		startAt, maxResults, len(saves), end == len(saves),
		strings.Join(saves[start:end], ","))
}

// page answers one search. Without pages every issue arrives on a single last
// page, which is what most of these tests are about.
func (f *feedServer) page(cursor string) string {
	if f.pages == nil {
		return fmt.Sprintf(`{"issues":[%s],"isLast":true}`,
			strings.Join(f.issues, ","))
	}
	n := 0
	if cursor != "" {
		n, _ = strconv.Atoi(strings.TrimPrefix(cursor, "page-"))
	}
	if n+1 < len(f.pages) {
		return fmt.Sprintf(`{"issues":[%s],"isLast":false,"nextPageToken":"page-%d"}`,
			strings.Join(f.pages[n], ","), n+1)
	}
	return fmt.Sprintf(`{"issues":[%s],"isLast":true}`,
		strings.Join(f.pages[n], ","))
}

func (f *feedServer) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := http.StatusOK, `{}`
	switch {
	case strings.HasSuffix(r.URL.Path, "/changelog"):
		status, body = f.changelogPage(r)
	case strings.HasSuffix(r.URL.Path, "/serverInfo"):
		clock := feedServerTime
		if f.clock != "" {
			clock = f.clock
		}
		body = fmt.Sprintf(`{"deploymentType":"Cloud","version":"1001.0.0",
			"serverTime":%q}`, clock)
	case strings.Contains(r.URL.Path, "/search"):
		f.searches++
		f.queries = append(f.queries, r.URL.Query().Get("jql"))
		body = f.page(r.URL.Query().Get("nextPageToken"))
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}, nil
}

// runFeed drives `issue changes` and hands back the rendered document, so a test
// can read the envelope the cursor lives in.
func runFeed(
	t *testing.T, server *feedServer, format render.Format, limit registry.Limit,
	set ...func(registry.Flags),
) (string, registry.StreamResult) {
	t.Helper()

	cmd, ok := registry.Lookup("issue.changes")
	if !ok {
		t.Fatal("issue changes is not registered")
	}
	conn, err := transport.New(transport.Options{
		BaseURL:    "https://recorded.invalid",
		HTTPClient: &http.Client{Transport: server},
		Retries:    -1,
	})
	if err != nil {
		t.Fatalf("transport: %v", err)
	}

	flags := registry.NewFlags()
	flags.SetString("since", "-1h")
	for _, apply := range set {
		if apply != nil {
			apply(flags)
		}
	}
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{
				body:   catalogueJSON,
				byPath: map[string]string{"myself": accountJSON},
			},
			conn: conn, kind: site.Cloud, unscoped: true,
		},
		Flags: flags, Limit: limit,
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}

	var buf strings.Builder
	stream, err := render.NewStream(&buf, format, render.StreamSpec{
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

// sinceTokenOf reads the cursor out of a JSON answer, which is where a poller
// reads it from.
func sinceTokenOf(t *testing.T, doc string) string {
	t.Helper()
	var envelope struct {
		Complete bool   `json:"complete"`
		Token    string `json:"next-since-token"`
	}
	if err := json.Unmarshal([]byte(doc), &envelope); err != nil {
		t.Fatalf("unmarshal %s: %v", doc, err)
	}
	return envelope.Token
}

// TestTheFeedBoundsItsWindowWithTheSiteClock is the whole argument for spending
// a request on /serverInfo. The changelog timestamps a window is compared
// against were written by the server, so a client running behind the site would
// claim to have reported through an instant the site had not reached, and
// anything written in between would never be reported and never asked for again.
func TestTheFeedBoundsItsWindowWithTheSiteClock(t *testing.T) {
	server := &feedServer{issues: []string{
		feedIssue("ENG-1", 2,
			feedSave("101", "2026-08-17T14:00:00.000+0000", "status", "To Do", "In Progress"),
			feedSave("102", "2026-08-17T14:29:59.000+0000", "summary", "old", "new")),
	}}

	doc, result := runFeed(t, server, render.JSON, everyRow)
	if !result.Complete {
		t.Fatalf("a whole window reported itself incomplete: %s", doc)
	}

	token := sinceTokenOf(t, doc)
	if token == "" {
		t.Fatal("a complete poll issued no cursor, so the next one cannot resume")
	}
	cursor, err := issue.DecodeChangeCursor(token, site.Cloud)
	if err != nil {
		t.Fatalf("the cursor it issued cannot be read back: %v", err)
	}
	got, ok := cursor.Instant()
	if !ok {
		t.Fatal("the cursor carries no instant")
	}
	want, err := time.Parse(time.RFC3339, feedThrough)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !got.Equal(want) {
		t.Errorf("cursor = %s, want %s, the last second the site's clock had "+
			"finished (not this machine's)", got, want)
	}
}

// TestTheFeedReportsEachChangeExactlyOnceAcrossPolls drives the property the
// design exists for through the command rather than through the window: two
// polls, the second resuming from the first's cursor, over a changelog holding a
// bulk edit stamped with one timestamp.
func TestTheFeedReportsEachChangeExactlyOnceAcrossPolls(t *testing.T) {
	// Four saves at the same instant, which is what a bulk edit writes, plus one
	// either side of it.
	saves := []string{
		feedSave("100", "2026-08-17T14:00:00.000+0000", "status", "To Do", "In Progress"),
		feedSave("101", "2026-08-17T14:29:59.000+0000", "labels", "", "a"),
		feedSave("102", "2026-08-17T14:29:59.000+0000", "labels", "", "b"),
		feedSave("103", "2026-08-17T14:29:59.000+0000", "labels", "", "c"),
		feedSave("104", "2026-08-17T14:29:59.000+0000", "labels", "", "d"),
	}
	server := &feedServer{issues: []string{feedIssue("ENG-1", len(saves), saves...)}}

	first, result := runFeed(t, server, render.JSON, everyRow)
	if !result.Complete {
		t.Fatalf("first poll incomplete: %s", first)
	}
	token := sinceTokenOf(t, first)

	// The second poll sees the same server state: nothing new happened.
	second, result := runFeed(t, server, render.JSON, everyRow,
		func(f registry.Flags) { f.SetString("since", token) })
	if !result.Complete {
		t.Fatalf("second poll incomplete: %s", second)
	}

	counted := map[string]int{}
	for _, doc := range []string{first, second} {
		for _, id := range changeIDs(t, doc) {
			counted[id]++
		}
	}
	for _, save := range []string{"100", "101", "102", "103", "104"} {
		if counted[save] != 1 {
			t.Errorf("save %s was reported %d times across two polls, want exactly 1\n"+
				"first:  %s\nsecond: %s", save, counted[save], first, second)
		}
	}
}

// TestAChangeWrittenInAPollsOwnSecondIsReportedByTheNext is issue 321 through
// the command. The first poll reads the site's clock at 14:30:00.300 and
// searches; a save is written at 14:30:00.700, after the search; the second
// poll resumes from the first's cursor five seconds later. Before the fix the
// first poll's cursor claimed all of 14:30:00 and the second excluded it, so
// the save was reported by neither, at exit 0, with a cursor each time.
func TestAChangeWrittenInAPollsOwnSecondIsReportedByTheNext(t *testing.T) {
	before := feedSave("500", "2026-08-17T14:29:00.000+0000", "status", "To Do", "Done")
	server := &feedServer{
		clock:  "2026-08-17T09:30:00.300-0500",
		issues: []string{feedIssue("ENG-1", 1, before)},
	}
	first, result := runFeed(t, server, render.JSON, everyRow)
	if !result.Complete {
		t.Fatalf("first poll incomplete: %s", first)
	}
	token := sinceTokenOf(t, first)

	// Written after the first poll's search, in the second its clock read in.
	server.issues = []string{feedIssue("ENG-1", 2, before,
		feedSave("501", "2026-08-17T14:30:00.700+0000", "summary", "a", "b"))}
	server.clock = "2026-08-17T09:30:05.000-0500"
	second, result := runFeed(t, server, render.JSON, everyRow,
		func(f registry.Flags) { f.SetString("since", token) })
	if !result.Complete {
		t.Fatalf("second poll incomplete: %s", second)
	}

	counted := map[string]int{}
	for _, doc := range []string{first, second} {
		for _, id := range changeIDs(t, doc) {
			counted[id]++
		}
	}
	for _, save := range []string{"500", "501"} {
		if counted[save] != 1 {
			t.Errorf("save %s was reported %d times across two polls, want exactly 1\n"+
				"first:  %s\nsecond: %s", save, counted[save], first, second)
		}
	}
}

// changeIDs reads the save ids out of a JSON answer.
func changeIDs(t *testing.T, doc string) []string {
	t.Helper()
	var envelope struct {
		Changes []struct {
			ID string `json:"id"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(doc), &envelope); err != nil {
		t.Fatalf("unmarshal %s: %v", doc, err)
	}
	out := make([]string, 0, len(envelope.Changes))
	for _, c := range envelope.Changes {
		out = append(out, c.ID)
	}
	return out
}

// TestTheFeedLeavesAChangeNewerThanItsWindowForTheNextPoll. The upper bound is
// the last second finished before the walk's start, so anything written while
// the walk was running belongs to the next answer. Without that, a change
// written after the walk passed its issue would be inside the reported window
// and outside the answer.
func TestTheFeedLeavesAChangeNewerThanItsWindowForTheNextPoll(t *testing.T) {
	server := &feedServer{issues: []string{
		feedIssue("ENG-1", 3,
			feedSave("200", "2026-08-17T14:29:00.000+0000", "status", "To Do", "Done"),
			// In the second the site clock read in, which had not finished.
			feedSave("202", "2026-08-17T14:30:00.000+0000", "labels", "", "a"),
			// One second after the site clock this poll read.
			feedSave("201", "2026-08-17T14:30:01.000+0000", "summary", "a", "b")),
	}}

	doc, result := runFeed(t, server, render.JSON, everyRow)
	if !result.Complete {
		t.Fatalf("incomplete: %s", doc)
	}
	got := changeIDs(t, doc)
	if len(got) != 1 || got[0] != "200" {
		t.Errorf("reported %v, want only the save inside the window", got)
	}
}

// TestTheFeedIssuesNoCursorWhenItWasCutShort is the rule that keeps a truncated
// poll from losing what it did not report. Advancing the cursor past a window
// that was only partly reported is exactly how a feed drops a change and says
// nothing.
func TestTheFeedIssuesNoCursorWhenItWasCutShort(t *testing.T) {
	server := &feedServer{issues: []string{
		feedIssue("ENG-1", 3,
			feedSave("300", "2026-08-17T14:00:00.000+0000", "status", "To Do", "In Progress"),
			feedSave("301", "2026-08-17T14:10:00.000+0000", "labels", "", "a"),
			feedSave("302", "2026-08-17T14:20:00.000+0000", "summary", "a", "b")),
	}}

	// The limit is on the invocation and not on the flags: --limit is bound
	// before a command runs, and writeRows reads what it was bound to.
	doc, result := runFeed(t, server, render.JSON, registry.Limit{N: 1})

	if result.Complete {
		t.Error("a feed cut short by --limit reported itself complete")
	}
	if result.NextPageToken != "" {
		t.Errorf("a resume token was invented for merged rows: %q", result.NextPageToken)
	}
	if token := sinceTokenOf(t, doc); token != "" {
		t.Errorf("a truncated poll issued a cursor %q, so the next poll would "+
			"start after changes this one never reported", token)
	}
}

// twoPageFeed is a window over two candidates, one per page. Candidates arrive
// in issue-key order, which says nothing about when a change was made: the
// higher key, on page one, holds the newer save, and the lower key, on page
// two, holds the older one.
func twoPageFeed() *feedServer {
	return &feedServer{pages: [][]string{
		{feedIssue("ENG-2", 1,
			feedSave("601", "2026-08-17T14:20:00.000+0000", "labels", "", "newer"))},
		{feedIssue("ENG-1", 1,
			feedSave("600", "2026-08-17T14:00:00.000+0000", "status", "To Do", "Done"))},
	}}
}

// TestTheFeedIsOldestFirstAcrossPages is the ordering promise over more than one
// page. A consumer applies these rows in order, so a feed sorted one page at a
// time hands it page two's older change after page one's newer one.
func TestTheFeedIsOldestFirstAcrossPages(t *testing.T) {
	server := twoPageFeed()
	doc, result := runFeed(t, server, render.JSON, everyRow)

	if server.searches != 2 {
		t.Fatalf("%d searches, want 2: this asserts nothing about pages", server.searches)
	}
	if !result.Complete {
		t.Fatalf("a poll that read every candidate is incomplete: %s", doc)
	}
	if ids := changeIDs(t, doc); len(ids) != 2 || ids[0] != "600" {
		t.Errorf("changes = %v, want the older save 600 first: the feed is "+
			"oldest first only within a page", ids)
	}
}

// TestALimitedFeedKeepsTheOldest is the same promise under --limit. No cursor is
// issued either way, so nothing is lost for good; what is wrong is which change
// the answer holds, and a caller reading it cannot tell.
func TestALimitedFeedKeepsTheOldest(t *testing.T) {
	doc, result := runFeed(t, twoPageFeed(), render.JSON, registry.Limit{N: 1})

	if result.Complete {
		t.Error("a poll cut at --limit reported itself complete")
	}
	if ids := changeIDs(t, doc); len(ids) != 1 || ids[0] != "600" {
		t.Errorf("changes = %v, want only the older save 600: --limit 1 kept "+
			"page one's newer change", ids)
	}
	if result.Total != 2 {
		t.Errorf("Total = %d, want 2: the window held two changes and the "+
			"answer carries one", result.Total)
	}
}

// TestTheFeedIssuesNoCursorWhenTheChangelogWasClipped is the same rule for the
// other way a poll can be short, and it is why this command could not be built
// before the clip was detectable: Cloud bounds the changelog projection at
// forty saves, and a feed that emitted what it got and advanced anyway would
// skip the rest for good.
func TestTheFeedIssuesNoCursorWhenTheChangelogWasClipped(t *testing.T) {
	// Two saves sent, a hundred and fifty held: past what the one further
	// request the feed spends on a clipped changelog can read, so the issue
	// is still short after its top-up.
	history := historySaves(150)
	server := &feedServer{
		issues:  []string{feedIssue("ENG-1", len(history), history[149], history[148])},
		history: map[string][]string{"ENG-1": history},
	}

	doc, result := runFeed(t, server, render.JSON, everyRow)

	if result.Complete {
		t.Error("a poll over a clipped changelog reported itself complete")
	}
	if result.PartialElement != "change" {
		t.Errorf("PartialElement = %q, want change", result.PartialElement)
	}
	if token := sinceTokenOf(t, doc); token != "" {
		t.Errorf("a clipped poll issued a cursor %q, so the saves it could not "+
			"read would never be asked for again", token)
	}
}

// TestTheFeedSendsOneAbsoluteBoundForEveryPage. A relative offset would be
// re-evaluated against a later clock on each page of the walk, moving the bound
// forward mid-run and dropping whatever sat in the band it moved past. The bound
// is minted once, and it is a minute because that is the finest JQL expresses.
func TestTheFeedSendsOneAbsoluteBoundForEveryPage(t *testing.T) {
	server := &feedServer{issues: []string{
		feedIssue("ENG-1", 1,
			feedSave("500", "2026-08-17T14:00:00.000+0000", "status", "To Do", "Done")),
	}}

	if _, _ = runFeed(t, server, render.TSV, everyRow); server.searches == 0 {
		t.Fatal("no search was made")
	}
	query := server.queries[0]
	// 13:30Z is 08:30 in America/Chicago, which is the account's zone in the
	// stub, and the window opened an hour before the site's 14:30Z clock.
	if !strings.Contains(query, `updated >= "2026-08-17 08:30"`) {
		t.Errorf("query = %q, want an absolute minute bound in the account's zone", query)
	}
	if strings.Contains(query, "-1h") {
		t.Errorf("query = %q, carries the caller's offset rather than a bound "+
			"this poll minted; a relative bound moves between pages", query)
	}
}

// TestAnInstantOpensTheFeedExactly is issue 213 on issue changes. An instant
// typed as --since is the window's lower bound to the second; the search is
// bounded at the account's minute below it, because that is all JQL reads, and
// the save in that minute from before the instant is still left out.
func TestAnInstantOpensTheFeedExactly(t *testing.T) {
	server := &feedServer{issues: []string{
		feedIssue("ENG-1", 2,
			feedSave("500", "2026-08-17T13:30:10.000+0000", "status", "To Do", "Doing"),
			feedSave("501", "2026-08-17T13:31:00.000+0000", "status", "Doing", "Done")),
	}}

	doc, _ := runFeed(t, server, render.TSV, everyRow, func(f registry.Flags) {
		f.SetString("since", "2026-08-17T13:30:30Z")
	})
	if server.searches == 0 {
		t.Fatal("no search was made")
	}
	// 13:30:30Z is 08:30:30 in America/Chicago, the stub account's zone.
	if query := server.queries[0]; !strings.Contains(query, `updated >= "2026-08-17 08:30"`) {
		t.Errorf("query = %q, want the account's minute at or below the instant", query)
	}
	if !strings.Contains(doc, "2026-08-17T13:31:00Z") {
		t.Errorf("the save after the instant is missing:\n%s", doc)
	}
	if strings.Contains(doc, "2026-08-17T13:30:10Z") {
		t.Errorf("the save before the instant was reported:\n%s", doc)
	}
}

// TestTheFeedRefusesACursorFromTheOtherDeployment. Two sites are two changelogs
// and two clocks, so replaying one's cursor against the other would report a
// window of somebody else's history as this site's.
func TestTheFeedRefusesACursorFromTheOtherDeployment(t *testing.T) {
	minted := issue.EncodeChangeCursor(
		issue.NewChangeCursor(site.DataCenter, time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC)))
	server := &feedServer{issues: []string{feedIssue("ENG-1", 0)}}

	cmd, ok := registry.Lookup("issue.changes")
	if !ok {
		t.Fatal("issue changes is not registered")
	}
	conn, err := transport.New(transport.Options{
		BaseURL:    "https://recorded.invalid",
		HTTPClient: &http.Client{Transport: server},
		Retries:    -1,
	})
	if err != nil {
		t.Fatalf("transport: %v", err)
	}
	flags := registry.NewFlags()
	flags.SetString("since", minted)
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{
				body:   catalogueJSON,
				byPath: map[string]string{"myself": accountJSON},
			},
			conn: conn, kind: site.Cloud, unscoped: true,
		},
		Flags: flags, Limit: registry.Limit{All: true},
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
	// It passes the shape check, because the shape is fine. What it cannot pass
	// is the site it is pointed at, and that needs the session.
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate refused a well-formed cursor: %v", err)
	}

	var buf strings.Builder
	stream, err := render.NewStream(&buf, render.JSON, render.StreamSpec{
		Kind: cmd.Kind(), Version: cmd.KindVersion(),
		Name: cmd.CollectionName, Columns: cmd.Columns,
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	_, err = cmd.Stream(t.Context(), inv, stream)
	_ = wantCode(t, err, "INVALID_SINCE_TOKEN")
	if buf.String() != "" {
		t.Errorf("a refused poll wrote %q to stdout", buf.String())
	}
}

// TestACloudFeedReportsASaveTheSearchWasLateWith is issue 322. Cloud's search
// does not return an issue the moment it is edited: on the sandbox the delay
// was a median 1.7 s and up to 27.5 s. The first poll's search here does not
// return ENG-2 although its save 601 is inside that poll's window, and the
// cursor moves past it. The second poll's search returns it. Before the fix
// the second window started after 601, so it was reported by neither poll, at
// exit 0, with a cursor each time.
//
// The third poll asserts the other half: the lookback reads 600 and 601 again
// and reports neither, because the cursor carries their ids.
func TestACloudFeedReportsASaveTheSearchWasLateWith(t *testing.T) {
	inWindow := feedSave("600", "2026-08-17T14:29:30.000+0000", "status", "To Do", "Done")
	late := feedSave("601", "2026-08-17T14:29:58.000+0000", "summary", "a", "b")
	// Older than the lookback when the search first returns it, which is the
	// limit the docs state: a save later than FeedLookback is not recovered.
	tooLate := feedSave("602", "2026-08-17T14:27:30.000+0000", "labels", "", "x")

	server := &feedServer{issues: []string{feedIssue("ENG-1", 1, inWindow)}}
	first, result := runFeed(t, server, render.JSON, everyRow)
	if !result.Complete {
		t.Fatalf("first poll incomplete: %s", first)
	}

	server.issues = []string{
		feedIssue("ENG-1", 1, inWindow),
		feedIssue("ENG-2", 1, late),
		feedIssue("ENG-3", 1, tooLate),
	}
	server.clock = "2026-08-17T09:30:05.000-0500"
	second, result := runFeed(t, server, render.JSON, everyRow,
		func(f registry.Flags) { f.SetString("since", sinceTokenOf(t, first)) })
	if !result.Complete {
		t.Fatalf("second poll incomplete: %s", second)
	}

	server.clock = "2026-08-17T09:30:10.000-0500"
	third, result := runFeed(t, server, render.JSON, everyRow,
		func(f registry.Flags) { f.SetString("since", sinceTokenOf(t, second)) })
	if !result.Complete {
		t.Fatalf("third poll incomplete: %s", third)
	}

	counted := map[string]int{}
	for _, doc := range []string{first, second, third} {
		for _, id := range changeIDs(t, doc) {
			counted[id]++
		}
	}
	for save, want := range map[string]int{"600": 1, "601": 1, "602": 0} {
		if counted[save] != want {
			t.Errorf("save %s was reported %d times across three polls, want %d\n"+
				"first:  %s\nsecond: %s\nthird:  %s",
				save, counted[save], want, first, second, third)
		}
	}
	if got := changeIDs(t, second); len(got) != 1 || got[0] != "601" {
		t.Errorf("the second poll reported %v, want only the late save 601", got)
	}
}

// TestALookbackWidensTheQueryBound. The late save's issue is only a candidate
// if the search asks back as far as the lookback, so the bound moves with it:
// the second poll's window opens at 14:29:59 and its query at 14:27, the
// minute holding 14:27:59, in the account's zone.
func TestALookbackWidensTheQueryBound(t *testing.T) {
	server := &feedServer{issues: []string{feedIssue("ENG-1", 0)}}
	first, result := runFeed(t, server, render.JSON, everyRow)
	if !result.Complete {
		t.Fatalf("first poll incomplete: %s", first)
	}
	server.clock = "2026-08-17T09:30:05.000-0500"
	server.queries = nil
	if _, result = runFeed(t, server, render.JSON, everyRow,
		func(f registry.Flags) { f.SetString("since", sinceTokenOf(t, first)) }); !result.Complete {
		t.Fatal("second poll incomplete")
	}
	if len(server.queries) == 0 || !strings.Contains(server.queries[0], `"2026-08-17 09:27"`) {
		t.Errorf("second poll searched %q, want a bound at 09:27 in the account's zone",
			server.queries)
	}
}
