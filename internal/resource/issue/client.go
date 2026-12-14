package issue

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// Page size bounds. These are transport-level tuning, not a user intent:
// --limit says how many results the caller wants, and the client pages until it
// has them.
const (
	// MinPageSize is the smallest page worth requesting.
	MinPageSize = 1
	// MaxPageSize is what Jira accepts for a search. Asking for more does not
	// fail; it silently returns fewer, which is exactly the kind of quiet
	// disagreement this tool refuses to build on.
	MaxPageSize = 100
	// DefaultPageSize is the largest page the search accepts, because a round
	// trip is the unit of cost in this tool and nothing is paid for the size.
	//
	// It used to be 50, said to balance round trips against wasted rows when
	// --limit is small, and that reason described a problem the arithmetic
	// already solves: wantFor asks for min(pageSize, remaining), so a small
	// --limit never over-fetches at any page size. `--limit 10` is one request
	// for ten rows here and was one request for ten rows at 50. Nor does the
	// default invocation change, because registry.DefaultLimit is 50 and
	// min(100, 50) is 50 — one request, the same bytes, either way.
	//
	// What moves is every run above the default limit, and it halves:
	// `--limit all` over five thousand issues is fifty sequential requests
	// rather than a hundred. A search sends a narrow `fields` list and never
	// asks for a description, so a page is bounded by ten small fields per row
	// and the per-request cost is dominated by the query rather than by the
	// rows. Halving the count also halves the exposure to an attempt timeout,
	// which discards the whole run: ListStream returns a resumable truncation
	// for a spent request budget and a bare error for anything else.
	//
	// Following MaxPageSize is the intent and not an accident — the default is
	// "the biggest page the server honours". If that cap ever moves far, price
	// the buffering before letting this follow it: this is one page held in
	// memory at a time, and a thousand-row page is a different question from a
	// hundred-row one.
	DefaultPageSize = MaxPageSize
)

// Doer is the part of the transport this resource needs.
type Doer interface {
	Do(ctx context.Context, r transport.Request) (*transport.Response, error)
}

// Client queries issues.
type Client struct {
	Transport Doer
	Site      site.Info
	// Body says how a Cloud description, comment, or worklog note is
	// reported. The zero value converts it to markdown; --raw-body asks for
	// the document instead. It lives here rather than on each options struct
	// because every read that can carry a body answers the same question.
	Body BodyMode
	// BodyFormat says how a body a caller sent should be read: --body-format,
	// empty for the default. Here for the same reason Body is — every write
	// that takes a body answers the same question.
	BodyFormat string
	// Warn reports something worth saying that is not an error, and is nil on
	// a path with nothing to say.
	//
	// A sink rather than an invocation, because this package's request
	// builders are pure functions of their options and a client. Handing them
	// an invocation would let any of them read a flag, and what a request
	// contains would stop being a function of what was passed in.
	Warn func(code, message string)
	// FieldInfo maps a resolved field id to what the site's catalogue says
	// about it: its name, so a requested field can report what it is called,
	// and whether its value is a point in time, so it is written as one.
	//
	// Here rather than on each options struct for the reason Body gives: every
	// read that can carry a requested field answers the same question. It is
	// nil on a command that resolved no fields, which is the common one, and
	// an absent name renders as no attribute rather than as an empty one.
	FieldInfo map[string]FieldInfo
}

// FieldInfo is what the catalogue says about one requested field, taken while
// the request was resolved, because the catalogue is in hand then and nowhere
// downstream.
type FieldInfo struct {
	// Name is the field's name in the catalogue.
	Name string
	// Instant says the catalogue types the field `datetime`, so its value is
	// written the way `created` and `updated` are: RFC 3339, in UTC, and in
	// the zone --tz names. A `date` is not one. A calendar date has no zone,
	// and Jira already sends it as YYYY-MM-DD.
	Instant bool
	// Sprint says the catalogue types the field as Jira Software's sprint
	// field, so a Cloud value, an array of sprint objects, is read as
	// sprints rather than as objects that merely look like them. See
	// cloudSprints.
	Sprint bool
}

// ListOptions is one `issue list` request.
type ListOptions struct {
	// Query is the structured filter set. The client renders it through the
	// JQL builder each page, rather than being handed a finished string,
	// because keyset pagination narrows the query itself — and narrowing a
	// rendered string would mean concatenating JQL.
	Query QueryOptions
	// JQL overrides Query with an already-rendered query. It exists for tests
	// and for a caller that has one in hand; a request using it cannot page by
	// keyset, because there is no builder to narrow.
	JQL string
	// Limit is the caller's intent, decoupled from the page size.
	Limit registry.Limit
	// PageSize tunes the transport. Zero means DefaultPageSize.
	PageSize int
	// PageToken resumes a previous result set.
	PageToken string
	// Fields narrows what Jira returns.
	Fields []string
	// WithWorklogs and WithChangelog inline the other two subresources on the
	// same request, for the activity feed. They are separate booleans rather
	// than one because each costs response size and a caller asking for a
	// transition feed should not pay for comment bodies.
	WithWorklogs  bool
	WithChangelog bool
	// WithComments asks for each row's comment thread in the same request.
	//
	// It is a projection rather than a second call: `comment` goes into the
	// same `fields` list every other column comes from, so a page of fifty
	// issues costs the one request it already cost. What it does cost is
	// response size, and the two deployments bound that differently — see
	// Issue.ThreadStartAt.
	WithComments bool
	// ThreadCounted says the thread is counted and not written: TSV carries a
	// thread as its two numbers and no comment body. A body nothing prints is
	// no reason to refuse the row, and a warning about one sends somebody
	// looking for text that is not in the answer.
	ThreadCounted bool
	// SortField is the field id the query is ordered by, when the caller named
	// one, so the last row's value can say where a cut walk stopped. It is
	// fetched beside Fields and never added to them, for the reason `comment`
	// is not: Fields is what becomes elements, and the caller did not ask for
	// this one to be shown.
	SortField string
}

// ListResult is a page-spanning result plus everything needed to say honestly
// whether it is complete.
type ListResult struct {
	Issues []Issue
	// Keyset reports whether paging was stable. It is false when the request
	// fell back to offsets, where an issue created mid-run shifts every later
	// page.
	Keyset bool
	// Fetched counts every issue seen, whether it was accumulated or streamed
	// straight out.
	Fetched int
	// Total is what the server said the whole result set holds, when it says.
	// Cloud's cursor API does not.
	Total int
	// Owed is how many rows the walk's own query held by the count on its
	// first response, less any a resumed walk had already passed: the size of
	// the answer a limit or a budget cut short. Total is overwritten by every
	// page, and a keyset page counts a narrower query than the first did.
	// Nil when the server gave no count.
	Owed *int
	// Complete is true only if the result set is exhaustive. It is false when
	// a limit or a budget cut it short, and then NextPageToken resumes.
	Complete      bool
	NextPageToken string
	// StoppedBy is which of those two it was. The caller's fix depends on it
	// and cannot be read off anything else here: both arrive as rows plus a
	// token.
	StoppedBy render.Stop
	// Requests is how many HTTP calls this cost, for --debug and for tests
	// that assert the client did not over-fetch.
	Requests int
}

// searchResponse covers both deployments. Cloud sends nextPageToken and isLast;
// Data Center sends startAt, maxResults, and total.
type searchResponse struct {
	Issues        []json.RawMessage `json:"issues"`
	NextPageToken string            `json:"nextPageToken"`
	IsLast        *bool             `json:"isLast"`
	StartAt       *int              `json:"startAt"`
	MaxResults    *int              `json:"maxResults"`
	Total         *int              `json:"total"`
}

// searchPath is the endpoint for each deployment. Cloud's offset-based
// /rest/api/3/search was removed in 2025; /search/jql is the cursor one.
func (c *Client) searchPath() string {
	if c.Site.CursorPaginated() {
		return c.Site.APIBase() + "/search/jql"
	}
	return c.Site.APIBase() + "/search"
}

// List returns issues matching a query, paging until the limit is satisfied.
//
// --limit is a user intent and the page size is transport tuning. The client
// loops until it has what was asked for, so a caller never has to page by hand
// and never has to know which pagination model the server uses.
//
// If the result set runs out first, the result is complete. If the limit or the
// request budget stops it first, the result is not complete and carries a token
// to resume from. There is no third state.
// List collects every page before returning. It is the buffered form, kept for
// callers that genuinely need the whole set in hand.
func (c *Client) List(ctx context.Context, opt ListOptions) (*ListResult, error) {
	return c.ListStream(ctx, opt, nil)
}

// ListStream calls onPage as each page arrives, so a caller can emit rows
// without waiting for the last request.
//
// That matters more than it sounds: a `--limit all` over a large project is a
// hundred requests, and buffering means no output for the whole run, nothing
// to show for an interrupt, and no way for a downstream `head` to stop early.
//
// onPage receives each page and the total the server reported, which is zero
// when it reported none — Cloud's cursor API does not. It may be nil, in which
// case every issue is accumulated into the result instead.
func (c *Client) ListStream(
	ctx context.Context, opt ListOptions, onPage func(page []Issue, total int) error,
) (*ListResult, error) {
	pageSize, err := resolvePageSize(opt.PageSize)
	if err != nil {
		return nil, err
	}
	token, err := DecodePageToken(opt.PageToken, c.Site.Kind)
	if err != nil {
		return nil, err
	}

	out := &ListResult{Keyset: c.canKeyset(opt)}
	var seen counted
	for {
		want, satisfied := wantFor(opt.Limit, pageSize, out.Fetched)
		if satisfied {
			return truncated(out, seen, token, render.StopLimit)
		}

		read, err := c.readPage(ctx, opt, token, want, out, onPage)
		if err != nil {
			// A spent request budget is not a failure: it means there is more,
			// and the caller gets what was fetched plus a way to resume.
			if transport.IsBudgetExceeded(err) && out.Fetched > 0 {
				return truncated(out, seen, token, render.StopBudget)
			}
			return nil, err
		}
		seen.first(read.page, read.reread)

		next, last := c.advance(out.Keyset, token, read, want)
		if last {
			return exhaustive(out, seen)
		}
		token = next

		if stopEarly(opt.Limit, out.Fetched, len(read.issues)) {
			return truncated(out, seen, token, render.StopLimit)
		}
	}
}

// exhausted reports whether have items out of a server-reported total is the
// whole set.
//
// The total is a pointer because an absent one is not a zero. It used to be an
// int, and `total` missing from a response decoded to 0, so the first
// non-empty page satisfied `have >= 0` and every listing reported itself
// complete after one request. Two of three comments reached stdout with
// complete="true" and exit 0, which is the one thing this project's output is
// not allowed to say.
//
// An absent total is not an answer, so it is never yes. The caller keeps
// asking, and the empty page it eventually gets is the answer instead.
func exhausted(have int, total *int) bool {
	return total != nil && have >= *total
}

// reportedTotal is the count the server gave, or zero when it gave none.
//
// It exists for the progress line and nothing else, where zero makes Update
// render a bare count rather than a ratio against nothing, and where the worst
// a wrong number can do is misdraw a line on a terminal. It must never reach
// stdout: an embedded thread used to take its `total` from here, which wrote
// zero beside real comments, and that attribute is optional now so it can say
// nothing instead. It must not be used to decide whether a result is complete
// either. That is what exhausted is for, and reading an absent total as zero is
// exactly the bug exhausted exists to prevent.
func reportedTotal(total *int) int {
	if total == nil {
		return 0
	}
	return *total
}

// beyond is the count a server gave for an answer that was cut short, when it
// says there was more than was written, for the truncation warning to set
// beside the rows written: "100 of 104" and "100 of 5,000" call for different
// next steps. Zero, which the warning reads as unknown, when there was no
// count, or when the count is no larger than the rows written, because that
// describes an answer that grew under the walk rather than its size.
func beyond(count *int, written int) int {
	if count == nil || *count <= written {
		return 0
	}
	return *count
}

// counted is the number of rows the server said the walk's own query holds,
// kept so the walk can check its answer against it before claiming to be
// complete.
//
// Every other stop condition in ListStream is read off the page just fetched: a
// page shorter than the one asked for, an offset past the total, a page with no
// rows at all. Each of those is the server answering about the *bounded* query
// it was just sent, so a bound that excludes more than the walk has consumed
// makes all three say "finished" while rows the caller asked for were never
// requested. That is what `issuekey <` did across projects, and the walk
// reported 111 of 697 rows at complete="true" and exit 0.
//
// The count on the first response is the one number in the exchange that is
// about the whole query rather than about one page of it, which is what makes
// it the thing to check against. Data Center sends it on every search. Cloud's
// cursor API sends none, so the check is inert there, and that is right: those
// cursors are authoritative about where the set ends.
type counted struct {
	rows  int
	from  int
	known bool
}

// first records the count from the walk's first response and ignores every
// later one.
//
// Later ones are counts of narrower queries (a keyset walk's second page is
// bounded below the first page's last key), so they shrink as the walk goes.
// Checking against the last of them would compare the walk to a count of the
// rows it had already decided not to ask for, which is the tautology this whole
// type exists to avoid.
//
// The offset comes with it because the count is not always about the rows this
// walk will see. Measured on Jira 10.4.0 Data Center, 2026-09-04, over eleven
// issues at two per page:
//
//	startAt=0    echoed startAt=0   total=11   2 rows
//	startAt=8    echoed startAt=8   total=11   2 rows
//	startAt=10   echoed startAt=10  total=11   1 row
//	issuekey < "ENG-3"              total=2    2 rows
//
// An offset does not narrow the query, so `total` stays the size of the whole
// set and a run resuming at row eight is owed three rows, not eleven. A keyset
// bound narrows the query itself, so its total is already the remainder and the
// echoed offset is zero. Subtracting the offset is what makes the two the same
// arithmetic.
//
// reread is how many rows of that first response the walk had already emitted,
// which is one when a resumed walk's first request re-read its anchor row.
// Counting from where the response started would then owe the walk a row it is
// deliberately not collecting, and a correct walk would end in
// PAGINATION_SHORT.
func (c *counted) first(page *searchResponse, reread int) {
	if c.known || page.Total == nil {
		return
	}
	c.rows, c.known = *page.Total, true
	if page.StartAt != nil {
		c.from = *page.StartAt + reread
	}
}

// owed is how many rows the walk is owed by the server's first count, or nil
// when there was no count to read.
func (c counted) owed() *int {
	if !c.known {
		return nil
	}
	n := c.rows - c.from
	return &n
}

// verify refuses a claim of completeness the server's own count contradicts.
//
// Fetching more than the count is not a disagreement: rows created while the
// walk ran are counted by the later requests and not by the first, and a walk
// that picks them up has still seen everything it set out to.
func (c counted) verify(fetched int) error {
	owed := c.owed()
	if owed == nil || fetched >= *owed {
		return nil
	}
	return errs.Remote("PAGINATION_SHORT",
		"paging stopped before it had returned every row Jira counted").
		WithDetail("Jira counted %d rows for this query and paging returned %d",
			*owed, fetched).
		WithRemedy("re-run the query; if it repeats, lower --page-size to at " +
			"most the rows one page returned")
}

// streamOffsetPaged writes an offset-paged sub-resource to a stream.
//
// Comments and worklogs both hang off an endpoint that has no cursor, so a
// result cut short by the caller's limit carries no resume token: an offset
// shifts when a row is added above it, and resuming from one would skip or
// repeat. They were two copies of this loop, which is two places for the
// completeness rule to drift.
func streamOffsetPaged[T any](
	inv *registry.Invocation, out *render.Stream, pageSize int,
	fetch func(startAt, want int) (items []T, total *int, err error),
	node func(T) *render.Node,
) (registry.StreamResult, error) {
	startAt := 0
	for {
		items, total, err := fetch(startAt, pageSize)
		if err != nil {
			return registry.StreamResult{}, err
		}
		if len(items) == 0 {
			// The server ran out, whatever its total claimed. A loop bounded
			// only by what the server says is a loop the server controls.
			return registry.StreamResult{Complete: true}, nil
		}

		bounded, err := writeRows(inv, out, items, node)
		if err != nil {
			return registry.StreamResult{}, err
		}
		if bounded {
			// Bounded by the caller, so it is not complete and says so, beside
			// the server's count of the whole sub-resource.
			return registry.StreamResult{
				Complete: false, StoppedBy: render.StopLimit,
				Total: beyond(total, out.Count()),
			}, nil
		}
		inv.Progress.Update(out.Count(), reportedTotal(total))

		startAt += len(items)
		if exhausted(startAt, total) {
			return registry.StreamResult{Complete: true}, nil
		}
		// A server that reported no total costs one more request: the loop runs
		// until a page comes back empty. That is the price of an honest answer,
		// and it is paid only by a deployment that does not say.
	}
}

// writeRows emits one page, stopping at the caller's limit. It reports whether
// the limit is what stopped it.
func writeRows[T any](
	inv *registry.Invocation, out *render.Stream, items []T, node func(T) *render.Node,
) (bounded bool, err error) {
	for _, item := range items {
		if !inv.Limit.All && out.Count() >= inv.Limit.N {
			return true, nil
		}
		if err := out.Write(node(item)); err != nil {
			return false, err
		}
	}
	return false, nil
}

// wantFor is how many rows to ask the server for, and whether the caller's
// limit is already satisfied without asking at all.
//
// Never ask for more than is wanted: over-fetching costs the caller's rate
// limit for rows that are thrown away.
func wantFor(limit registry.Limit, pageSize, fetched int) (want int, satisfied bool) {
	if limit.All {
		return pageSize, false
	}
	remaining := limit.N - fetched
	if remaining <= 0 {
		return 0, true
	}
	return min(pageSize, remaining), false
}

// stopEarly reports whether to stop before the server has said there is no
// more: the limit has been reached, or the page came back empty without
// claiming to be the last, which would otherwise loop forever.
func stopEarly(limit registry.Limit, fetched, pageLen int) bool {
	return (!limit.All && fetched >= limit.N) || pageLen == 0
}

// pageRead is one page of a walk, after the row it was asked to re-read has
// been accounted for.
//
// The two counts are different questions and were one variable until an offset
// page started carrying a row the walk had already emitted. `issues` is what
// the caller gets and what `--limit` counts; `sent` is how many rows the server
// put in the page, which is the only number the offset arithmetic may use,
// because the server's own `startAt` is about its page and not about ours.
type pageRead struct {
	page   *searchResponse
	issues []Issue
	sent   int
	// reread is 1 when the first row of this page was the previous page's last
	// row, dropped here rather than emitted twice.
	reread int
}

// readPage fetches one page, decodes it, checks that it starts where the last
// one ended, hands it to the caller, and checks the ordering that a keyset
// cursor depends on.
func (c *Client) readPage(
	ctx context.Context, opt ListOptions, token PageToken, want int,
	out *ListResult, onPage func(page []Issue, total int) error,
) (pageRead, error) {
	fetch, ask := c.overlapFetch(out.Keyset, token, want)

	page, err := c.fetch(ctx, opt, fetch, ask)
	if err != nil {
		return pageRead{}, err
	}
	out.Requests++

	issues, err := decodeIssues(page.Issues, ExtraFieldNames(opt.Fields), c.FieldInfo,
		c.Body, opt.projections(), opt.SortField)
	if err != nil {
		return pageRead{}, err
	}
	read := pageRead{page: page, issues: issues, sent: len(issues)}

	if fetch.Offset != token.Offset {
		read.issues, read.reread, err = dropOverlap(issues, token)
		if err != nil {
			return pageRead{}, err
		}
	}

	out.Fetched += len(read.issues)
	if page.Total != nil {
		out.Total = *page.Total
	}
	if onPage == nil {
		out.Issues = append(out.Issues, read.issues...)
	} else if err := onPage(read.issues, out.Total); err != nil {
		return pageRead{}, err
	}

	if out.Keyset {
		// Verify the server ordered the way this client assumes. If JQL's key
		// comparison differs from ours, a keyset cursor would silently skip or
		// repeat rows; failing here turns that into a loud error rather than a
		// result that is quietly missing issues.
		if err := verifyDescendingBelow(read.issues, token.AfterKey); err != nil {
			return pageRead{}, err
		}
	}
	return read, nil
}

// overlapRow is the one row an offset page deliberately fetches again.
const overlapRow = 1

// overlapFetch turns the walk's position into the request that can prove it.
//
// An offset names a count of rows to skip, so it points at a different row the
// moment anything above it joins or leaves the result set, and every stop
// condition a walk has stays true while that happens. Measured on the rig at
// Jira 10.4.0, 2026-09-17, over six rows at two per page, with one row removed
// from above the cursor and one added below it between page one and page two:
// six rows came back, the count reconciled, and `complete="true"` at exit 0 was
// wrong about a row nobody had read.
//
// So the page after the first is asked for one row early. That row is already
// on stdout, `dropOverlap` refuses the page when it is not the one that arrives,
// and the cost is a row per page rather than a request per page.
//
// Keyset and cursor walks are left alone: a key bound and a server cursor both
// name a place in the data rather than a count, which is the whole reason they
// are preferred where they are available.
func (c *Client) overlapFetch(keyset bool, token PageToken, want int) (PageToken, int) {
	if c.Site.CursorPaginated() || keyset || token.Anchor == "" || token.Offset <= 0 {
		return token, want
	}
	fetch := token
	fetch.Offset = token.Offset - overlapRow
	// Never ask for more than the search accepts: a server that caps the page
	// silently returns fewer, and one row of a hundred is a page shorter, not a
	// walk that breaks.
	return fetch, min(want+overlapRow, MaxPageSize)
}

// dropOverlap removes the row this page was asked to re-read, or refuses the
// page because it is not there.
//
// A page that no longer begins with the row the last one ended on is a page
// whose offsets have moved, and there is no honest way to read it: the rows it
// holds are some unknown distance from the rows the walk is owed. Both
// directions are wrong and both were measured. A row leaving above the cursor
// slides an unread row past the next page's first position, and a row joining
// there hands the same row back twice, which for `issue activity` is one
// issue's entire changelog written into the feed a second time.
//
// An empty page is not a shift. It means the set shrank past where the walk is
// standing, which ends the walk, and `counted.verify` is what says whether it
// ended short.
func dropOverlap(issues []Issue, token PageToken) ([]Issue, int, error) {
	if len(issues) == 0 {
		return nil, 0, nil
	}
	if issues[0].Key != token.Anchor {
		return nil, 0, errs.Remote("PAGINATION_SHIFTED",
			"the result set changed while paging, so a page did not start "+
				"where the one before it ended").
			WithDetail("row %d was %s when the previous page ended and is %s now",
				token.Offset-overlapRow, token.Anchor, issues[0].Key).
			WithRemedy("re-run the query; scope it to one project, where paging " +
				"is by issue key and cannot shift; or narrow it so the walk " +
				"makes fewer requests")
	}
	return issues[1:], overlapRow, nil
}

// truncated is the one place a result becomes incomplete.
//
// Four paths through ListStream stop early: the request budget ran out
// mid-run, the limit was already satisfied before a page was asked for, the
// limit was reached by the page just fetched, or the server sent an empty page
// without claiming it was the last. All four mean one thing to a caller, and
// all four have to say it the same way — not complete, plus the cursor that
// would have fetched the next page.
//
// They were four spellings of that answer: two computing it inline and two
// falling through to a shared postlude, which also meant the postlude could not
// say which case had reached it. `complete="false"` or exit 3 is the single
// invariant this project exists to hold, and this is where it is decided for
// the most-used command in the tool. Four sites computing one answer is four
// places for them to drift, and the drift would be silent in the one way that
// matters: a result reported complete when it was cut short.
//
// The error return is always nil. It is there so every early exit is one line
// that reads as a return of the same answer, rather than two assignments a
// future edit can separate.
func truncated(
	out *ListResult, seen counted, token PageToken, stop render.Stop,
) (*ListResult, error) {
	out.Complete = false
	out.NextPageToken = EncodePageToken(token)
	out.StoppedBy = stop
	out.Owed = seen.owed()
	return out, nil
}

// exhaustive is the one place a result becomes complete, and the counterpart of
// truncated for the same reason: the claim is worth making in one place, where
// it can be checked before it is made.
//
// The check is the whole of it. Every caller of this reached it because the
// server said there was no more: a page shorter than the one asked for, an
// offset past the total, a page with no rows. Each of those is an answer about
// the bounded query the server was just sent rather than about the query the
// caller asked. seen holds what the server said the walk's own query held
// before any of that narrowing, which makes it the only thing the claim can be
// measured against.
func exhaustive(out *ListResult, seen counted) (*ListResult, error) {
	if err := seen.verify(out.Fetched); err != nil {
		return nil, err
	}
	out.Complete = true
	return out, nil
}

// canKeyset reports whether this request can page by key rather than by offset.
//
// Four things have to hold. The deployment must be offset-paginated, since
// Cloud's cursors are already stable. The query must be built here, so the
// keyset bound can go through the builder. The ordering must be the key
// ordering, because a cursor is only meaningful in the order it was taken in.
//
// And the query must already be confined to one project, which is the condition
// that was missing. `ORDER BY issuekey` orders across projects, by project key
// and then by number, which is what Key.Compare implements. `issuekey <` does
// not compare across them at all. Measured on Jira 10.4.0 Data Center and
// on Cloud, 2026-09-04, against two projects ABC and ENG where ORDER BY
// interleaves neither:
//
//	ORDER BY issuekey DESC        ENG-5 … ENG-1 ABC-6 … ABC-1
//	issuekey < "ENG-1"            no rows, though six sort below it
//	issuekey > "ENG-1"            ENG-5 … ENG-2, and no ABC row
//
// So a bound taken from the last row of a page selects inside that row's own
// project and silently drops every project the walk has not reached. The walk
// then sees a short page, reads it as the set running out, and reports
// complete="true" over the first project alone. Scoped to one project the two
// agree, which is why every test and every scoped run was right.
func (c *Client) canKeyset(opt ListOptions) bool {
	return !c.Site.CursorPaginated() && opt.JQL == "" &&
		opt.Query.SortsByKey() && opt.Query.Project != ""
}

// advance computes the token for the next page and reports whether this was the
// last one.
func (c *Client) advance(
	keyset bool, current PageToken, read pageRead, want int,
) (PageToken, bool) {
	page, issues := read.page, read.issues
	// The rows the server sent, not the rows the walk kept. An offset page
	// carries one row the walk had already emitted, and the arithmetic below is
	// about positions in the server's result set rather than about this answer.
	got := read.sent

	if c.Site.CursorPaginated() {
		// Cloud is authoritative about the end: isLast, or no further token.
		if (page.IsLast != nil && *page.IsLast) || page.NextPageToken == "" {
			return PageToken{}, true
		}
		return PageToken{Deployment: c.Site.Kind, Cursor: page.NextPageToken}, false
	}
	if got == 0 {
		return PageToken{}, true
	}
	if keyset {
		return c.advanceKeyset(page, issues, want)
	}

	// Offset paging. The total is the cheapest way to know the end, and also
	// the reason this mode is unstable: the count it is compared against
	// changes as issues are created.
	//
	// The arithmetic starts from where this page was *fetched*, which is one row
	// above the walk's position whenever a row was re-read, and never from where
	// the walk stands.
	next := current.Offset - read.reread + got
	if page.StartAt != nil {
		next = *page.StartAt + got
	}
	if page.Total != nil && next >= *page.Total {
		return PageToken{}, true
	}
	token := PageToken{Deployment: c.Site.Kind, Offset: next}
	if n := len(issues); n > 0 {
		// The row the next page has to come back holding. An empty page leaves
		// it unset, and a walk with nothing to anchor against stops here anyway.
		token.Anchor = issues[n-1].Key
	}
	return token, false
}

// advanceKeyset computes the next keyset cursor from the last row of a page.
func (c *Client) advanceKeyset(page *searchResponse, issues []Issue, want int) (PageToken, bool) {
	got := len(issues)
	if got == 0 {
		return PageToken{}, true
	}
	// A short page means the result set ran out: with a keyset bound there is
	// no offset arithmetic to second-guess it. Short against what the server
	// would send, though, and not against what was asked: Data Center caps a
	// page at jira.search.views.default.max, which an administrator can lower
	// below any --page-size, and echoes the cap it applied in maxResults. A
	// page holding that many rows is full. Measured on the rig at a cap of 3:
	// asked 5, echoed 3, and the walk ended after one page as PAGINATION_SHORT.
	if got < pageCap(page, want) {
		return PageToken{}, true
	}
	if page.Total != nil && got >= *page.Total {
		return PageToken{}, true
	}
	return PageToken{
		Deployment: c.Site.Kind,
		AfterKey:   issues[got-1].Key,
	}, false
}

// pageCap is how many rows a full page holds: what was asked, or the smaller
// maxResults a server echoes when it capped the page. A server that sends no
// maxResults, or a nonsensical one, is taken at the request's word.
func pageCap(page *searchResponse, want int) int {
	if page.MaxResults != nil && *page.MaxResults > 0 && *page.MaxResults < want {
		return *page.MaxResults
	}
	return want
}

// verifyDescendingBelow checks that a keyset page really is ordered the way this
// client assumed, and really does start below the cursor.
//
// It exists because the whole scheme rests on JQL comparing issue keys by
// project and number. If a server compared them as text instead, "ENG-1000"
// would sort below "ENG-999" and pages would silently skip issues. This turns
// that into an error naming the two keys.
func verifyDescendingBelow(issues []Issue, afterKey string) error {
	bound, hasBound := ParseKey(afterKey)

	var previous Key
	for i, issue := range issues {
		key, ok := ParseKey(issue.Key)
		if !ok {
			return errs.Remote("UNPARSEABLE_KEY",
				"Jira returned an issue key this client cannot order").
				WithDetail("%q", issue.Key).
				WithRemedy("re-run with --sort updated to page by offset instead")
		}
		if hasBound && !key.Before(bound) {
			return errs.Remote("PAGINATION_ORDER",
				"Jira returned an issue at or above the page cursor").
				WithDetail("cursor %s, got %s", bound, key).
				WithRemedy("this client's key ordering disagrees with the server's; " +
					"re-run with --sort updated to page by offset instead")
		}
		if i > 0 && !key.Before(previous) {
			return errs.Remote("PAGINATION_ORDER",
				"Jira returned issues out of descending key order").
				WithDetail("%s followed %s", key, previous).
				WithRemedy("this client's key ordering disagrees with the server's; " +
					"re-run with --sort updated to page by offset instead")
		}
		previous = key
	}
	return nil
}

// renderQuery builds the JQL for one page.
//
// A keyset bound is added through the builder rather than appended to a
// rendered string, because appending would be concatenating JQL — the one thing
// this project does not do.
func renderQuery(opt ListOptions, token PageToken) (string, error) {
	if opt.JQL != "" {
		return opt.JQL, nil
	}
	q := opt.Query
	q.BeforeKey = token.AfterKey
	return BuildQuery(q)
}

// requestFields is what one page asks Jira for.
//
// `comment` is added here rather than in ListOptions.Fields, which holds the
// fields a caller named and is what ExtraFieldNames turns into columns. Putting
// it there would make the thread render as an extra column, which is the
// 196 KB-in-one-cell defect UNRENDERABLE_FIELD exists to refuse — the flag
// would have reintroduced by the back door exactly what the refusal keeps out
// of the front.
func requestFields(opt ListOptions) []string {
	out := opt.Fields
	for _, p := range []struct {
		want bool
		name string
	}{{opt.WithComments, "comment"}, {opt.WithWorklogs, "worklog"}} {
		if p.want {
			out = append(append([]string{}, out...), p.name)
		}
	}
	// The key is on every issue without being a field, and a field already in
	// the list is already asked for.
	if s := opt.SortField; s != "" && s != SortKey && !slices.Contains(out, s) {
		out = append(append([]string{}, out...), s)
	}
	return out
}

// projections is what the decoder has to look for, derived from what the
// request asked for so the two cannot disagree.
func (o ListOptions) projections() Projections {
	return Projections{
		Comments: o.WithComments, CommentsCounted: o.ThreadCounted,
		Worklogs: o.WithWorklogs, Changelog: o.WithChangelog,
	}
}

func (c *Client) fetch(
	ctx context.Context, opt ListOptions, token PageToken, want int,
) (*searchResponse, error) {
	jqlText, err := renderQuery(opt, token)
	if err != nil {
		return nil, err
	}

	query := url.Values{}
	query.Set("jql", jqlText)
	query.Set("maxResults", strconv.Itoa(want))
	if fields := requestFields(opt); len(fields) > 0 {
		query.Set("fields", strings.Join(fields, ","))
	}
	if opt.WithChangelog {
		// An expand rather than a field, and it works on the search on both
		// deployments — which is what makes a feed over many issues cost one
		// request per page rather than one per issue.
		query.Set("expand", "changelog")
	}
	if param, value, ok := token.resumeValue(c.Site); ok {
		query.Set(param, value)
	}

	resp, err := c.Transport.Do(ctx, transport.Request{
		Method: transport.MethodGet,
		Path:   c.searchPath(),
		Query:  query,
	})
	if err != nil {
		return nil, err
	}

	if err := transport.Err(resp); err != nil {
		return nil, err
	}

	var page searchResponse
	if err := json.Unmarshal(resp.Body, &page); err != nil {
		return nil, errs.Remote("MALFORMED_SEARCH",
			"Jira returned a search result this tool cannot read").
			WithRequestID(resp.RequestID).Wrap(err)
	}
	return &page, nil
}

// resolvePageSize validates --page-size.
//
// A value above the server's cap is refused rather than clamped. Clamping would
// mean the tool silently did something other than what was asked, which is the
// habit this project exists to break.
// It takes zero to mean unset, which is right here and wrong one layer up:
// ListOptions.PageSize is a struct field a library caller leaves alone, so its
// zero carries no intent. A caller who *types* `--page-size 0` has said
// something, and requirePageSize is where that is refused, because only the
// flag layer can tell the two apart.
func resolvePageSize(n int) (int, error) {
	if n == 0 {
		return DefaultPageSize, nil
	}
	if n < MinPageSize || n > MaxPageSize {
		return 0, invalidPageSize(n)
	}
	return n, nil
}

// invalidPageSize is the one refusal, so the bound and its wording cannot
// differ between the layer that resolves a value and the layer that checks one.
func invalidPageSize(n int) error {
	return errs.Usage("INVALID_PAGE_SIZE",
		"--page-size must be between %d and %d", MinPageSize, MaxPageSize).
		WithDetail("got %d", n).
		WithRemedy("--page-size tunes the transport; use --limit to say how many " +
			"results you want")
}

// Get fetches one issue.
//
// The key is validated locally first. Sending "foo" to Jira costs a round trip
// to be told what this package can see for itself, and a 404 for a malformed
// key reads like a missing issue rather than a typo.
func (c *Client) Get(ctx context.Context, key string, fields []string) (Issue, error) {
	parsed, ok := ParseKey(key)
	if !ok {
		return Issue{}, errs.Usage("INVALID_KEY", "%q is not an issue key", key).
			WithDetail("an issue key looks like ENG-123").
			WithRemedy("pass a key, not an id or a summary")
	}

	query := url.Values{}
	if len(fields) > 0 {
		query.Set("fields", strings.Join(fields, ","))
	}

	resp, err := c.Transport.Do(ctx, transport.Request{
		Method: transport.MethodGet,
		Path:   c.Site.APIBase() + "/issue/" + parsed.String(),
		Query:  query,
	})
	if err != nil {
		return Issue{}, err
	}
	if err := transport.Err(resp); err != nil {
		return Issue{}, err
	}

	issues, err := decodeIssues([]json.RawMessage{resp.Body}, ExtraFieldNames(fields),
		c.FieldInfo, c.Body, Projections{}, "")
	if err != nil {
		return Issue{}, err
	}
	if len(issues) != 1 {
		return Issue{}, errs.Remote("MALFORMED_ISSUE",
			"Jira returned no usable issue for %s", parsed).
			WithRequestID(resp.RequestID)
	}
	return issues[0], nil
}
