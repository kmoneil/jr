package issue

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"time"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/jql"
	"github.com/kmoneil/jr/internal/site"
)

// A change feed resumes from a window, not from a row.
//
// The obvious cursor is the pair a keyset listing uses: the last row's
// timestamp and its key, resumed with "everything after that pair". It cannot
// be exact here, and the reason is measured rather than argued.
//
// JQL's finest bound is a minute, and neither comparison operator bisects one:
// with three issues updated at :19, :23 and :27, both `updated >= "…18:13"` and
// `updated > "…18:13"` return all three, and `>= "…18:14"` returns none. Both
// deployments, measured 2026-08-12, and written down beside dateLayouts in
// internal/jql. So a pair cursor cannot be sent to the server. It has to be
// applied here, by asking for the whole minute and dropping every row at or
// below the pair, and that drop compares timestamps as this tool publishes them
// (normalized to the second) against the order the server walked (whatever
// precision it stores). Two rows inside one second sort one way here and
// possibly the other way there, so the row on a page boundary is skipped or
// repeated. That is the same silent skip a feed exists to avoid, moved from the
// timestamp to the tie-break, and no client can measure which way a given server
// broke the tie.
//
// A window has no tie to break. One poll reports the changes created after the
// previous bound and at or before the last second the site's clock had finished
// when this poll began:
//
//	(previous bound, the last whole second before this walk's start]
//
// The upper end is a finished second, not the clock reading, because a second
// is the precision every comparison here is made at: both bounds and every
// changelog timestamp are truncated to it. A clock read at 14:30:00.300 has
// seen nothing of 14:30:00.700, yet a window ending at 14:30:00 claims it, the
// search that follows cannot see a change that does not exist yet, and the next
// window opens after 14:30:00 and excludes it. That lost every change written in
// a poll's own second after its search, at exit 0 with a cursor (issue 321).
// Ending at 14:29:59 leaves the whole of 14:30:00 to the next poll.
//
// Both ends are instants this tool chose rather than rows it saw, the next poll
// compares against the same instant with `>` where this one used `<=`, and a
// bulk edit that stamps four hundred changes with one timestamp falls entirely
// inside one window or entirely inside the next. Never half of each.
//
// The walk inside a window is then ordinary key-ordered pagination, which this
// package already has: `ORDER BY issuekey DESC` with the window's lower bound as
// an `updated >=` filter. The key is immutable, so an issue edited underneath
// the walk cannot move between pages and cannot be skipped, which is a property
// ordering by `updated` does not have on either deployment. An issue edited
// during the walk writes a change created after the upper bound, so it belongs
// to the next window, and its `updated` only moves forward, so it is still in
// the next window's candidate set. Nothing is lost by not seeing it now.
//
// All of that assumes the search can see a change once it is written, and on
// Cloud it cannot, not at once. Atlassian's search has no read-after-write
// consistency and puts the delay at seconds to minutes; on the oneil-team
// sandbox, 150 edits over 30 minutes on 2026-12-17 took a median 1.7 s to
// appear in `updated >= <the minute>`, and seven of them 10 to 28 s, in one
// two-minute episode (issue 322). A change the search did not return when its
// window was read lies behind the cursor by the time it does, and no later
// window asks for it. So a Cloud poll also reads the FeedLookback before its
// window again, and reports a save from that span it has not reported before:
// the cursor carries the id of every save it has reported there. A change is
// still lost if the search is later than the lookback, and the docs say so.

// ChangeCursor is the opaque resume point of a change feed.
//
// It carries the deployment for the same reason PageToken does: the two are
// different servers with different clocks and different changelogs, and a token
// minted against one names nothing on the other. It is refused there rather than
// read as an instant that happens to parse.
type ChangeCursor struct {
	// Deployment is the kind of site this cursor was minted against.
	Deployment site.Kind `json:"d"`
	// Through is the upper bound already reported, RFC 3339 in UTC and truncated
	// to the second. Everything created at or before it has been emitted; the
	// next poll reports what was created after it.
	Through string `json:"t"`
	// Lookback is how many seconds before Through Reported is whole for: the
	// span the next poll reads again for a change the search was late with.
	// Zero, and absent, on Data Center and on a cursor minted before issue 322.
	Lookback int `json:"l,omitempty"`
	// Reported is the id of every save created in the lookback span that the
	// feed has read, all of them reported, sorted. A late save is one whose id
	// is not here.
	Reported []string `json:"r,omitempty"`
}

// FeedLookback is how far before its window a poll on this deployment reads
// again, for a change the search had not caught up with when that window was
// read.
//
// Two minutes on Cloud: four times the worst delay measured (27.5 s, file
// comment above), where Atlassian promises only "seconds to minutes". The cost
// is linear in it: every issue changed in the span is a candidate again, and
// every save there rides in the cursor. Zero on Data Center, whose search
// lagged nothing in 40 edits on the single-node rig. A clustered Data Center
// indexes asynchronously too and has not been measured.
func FeedLookback(kind site.Kind) time.Duration {
	if kind == site.Cloud {
		return 2 * time.Minute
	}
	return 0
}

// maxCursorLookback bounds what a cursor may claim, so a hand-edited one
// cannot turn a poll into a full re-read.
const maxCursorLookback = 3600

// NewChangeCursor mints the cursor a poll ends at.
//
// through is truncated to the second, downwards, because the changelog
// timestamps it will be compared against are published to the second. A window
// hands it a second that has already finished, so the truncation changes
// nothing there; it keeps a cursor built any other way from claiming part of
// a second.
func NewChangeCursor(kind site.Kind, through time.Time) ChangeCursor {
	return ChangeCursor{
		Deployment: kind,
		Through:    through.UTC().Truncate(time.Second).Format(time.RFC3339),
	}
}

// EncodeChangeCursor renders a cursor for the caller.
//
// Unlike EncodePageToken, an empty cursor is not a meaningful value and never
// reaches here: a poll that reported nothing still has a bound, because the
// bound is the clock rather than the last row.
func EncodeChangeCursor(c ChangeCursor) string {
	if c.Through == "" {
		return ""
	}
	data, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

// ParseChangeCursor reads a --since value's own shape, and says nothing about
// which site it belongs to.
//
// Separate from DecodeChangeCursor for the reason ParsePageToken is separate
// from DecodePageToken: everything here is arithmetic on a string the caller
// typed, so a garbled cursor is refused before a session is built and the
// deployment probe's round trip is never spent on a typo.
func ParseChangeCursor(encoded string) (ChangeCursor, error) {
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ChangeCursor{}, invalidCursor().Wrap(err)
	}

	var c ChangeCursor
	if err := json.Unmarshal(data, &c); err != nil {
		return ChangeCursor{}, invalidCursor().Wrap(err)
	}
	if c.Deployment == "" {
		return ChangeCursor{}, invalidCursor().
			WithDetail("it names no deployment, and every cursor this tool mints does")
	}
	if _, ok := c.Instant(); !ok {
		return ChangeCursor{}, invalidCursor().
			WithDetail("it carries %q, which is not an instant", c.Through)
	}
	if c.Lookback < 0 || c.Lookback > maxCursorLookback {
		return ChangeCursor{}, invalidCursor().
			WithDetail("it claims a lookback of %d seconds, and no cursor this tool "+
				"mints claims more than %d", c.Lookback, maxCursorLookback)
	}
	return c, nil
}

// DecodeChangeCursor parses a --since value and checks it against the site it is
// about to be used on.
func DecodeChangeCursor(encoded string, want site.Kind) (ChangeCursor, error) {
	c, err := ParseChangeCursor(encoded)
	if err != nil {
		return ChangeCursor{}, err
	}
	if c.Deployment != want {
		// Two sites, two changelogs, two clocks. Resuming one's cursor against
		// the other would report a window of somebody else's history as this
		// site's, which is worse than refusing because it looks like an answer.
		return ChangeCursor{}, errs.Usage("INVALID_SINCE_TOKEN",
			"--since carries a cursor issued for a %s site and this is %s",
			deploymentName(c.Deployment), deploymentName(want)).
			WithRemedy("re-run with a date or an offset to start a new feed " +
				"against this site")
	}
	return c, nil
}

// LooksLikeChangeCursor reports whether a --since value is a cursor this tool
// minted rather than a date somebody typed.
//
// The two forms are told apart by shape and not by trying each in turn: a
// mistyped date that happened to be valid base64 holding valid JSON would
// otherwise be reported as a bad cursor, and a mistyped cursor as a bad date.
// Every cursor this tool mints is base64 of an object naming a deployment, and
// no date jql.ParseDate accepts is.
func LooksLikeChangeCursor(value string) bool {
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return false
	}
	var probe struct {
		Deployment string `json:"d"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return false
	}
	return probe.Deployment != ""
}

// Instant is the bound this cursor carries, and whether it carries one at all.
func (c ChangeCursor) Instant() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, c.Through)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// String renders the cursor for debugging. It is the encoded form, because the
// decoded one invites a caller to construct it by hand.
func (c ChangeCursor) String() string { return EncodeChangeCursor(c) }

func invalidCursor() *errs.Error {
	return errs.Usage("INVALID_SINCE_TOKEN",
		"--since is not a cursor this tool issued").
		WithRemedy("pass a next-since-token from a previous result, or a date " +
			"like 2026-08-10 or an offset like -7d to start a new feed")
}

// ChangeWindow is the half-open interval of changes one poll reports:
// everything created after After, up to and including Through, and on Cloud
// any save between Late and After the feed has not reported yet.
type ChangeWindow struct {
	// After is the previous poll's bound, exclusive.
	After time.Time
	// Late is where the span read again for late saves starts, exclusive.
	// It is After when there is no such span, and zero means the same.
	Late time.Time
	// reported holds the ids of the saves in (Late, After] already reported.
	reported map[string]bool
	// Through is this poll's bound, inclusive. It is the last second the
	// server's clock had finished when the walk began, and never this process's
	// clock: the timestamps it is compared against were written by the server,
	// and a client running two minutes fast would otherwise report a window it
	// had not looked at.
	Through time.Time
}

// NewChangeWindow bounds one poll from the previous bound and the site's clock,
// refusing a window that runs backwards.
//
// The window ends at the last second the clock had finished, not at the clock:
// the second it reads in is still being written, and the search cannot see the
// rest of it. The file comment above has the arithmetic.
//
// A bound in the second the clock reads in is not ahead of the clock, so it
// gets an empty window that ends where it began, and the second is reported
// once it has finished. That is a cursor from a poll made before issue 321 was
// fixed, or a --since naming the current second. Only a bound past the clock
// is refused.
//
// A cursor ahead of the server's clock is not arithmetic to be clamped. It means
// the cursor came from somewhere else, or the site's clock moved, and either way
// the honest answer is that this tool cannot say what happened in between.
func NewChangeWindow(after, now time.Time) (ChangeWindow, error) {
	a := after.UTC().Truncate(time.Second)
	current := now.UTC().Truncate(time.Second)
	if current.Before(a) {
		return ChangeWindow{}, errs.Usage("SINCE_AFTER_NOW",
			"--since names a time the site's clock has not reached").
			WithDetail("cursor %s, site clock %s",
				a.Format(time.RFC3339), current.Format(time.RFC3339)).
			WithRemedy("check the cursor came from this site, or pass a date to " +
				"start a new feed")
	}
	t := current.Add(-time.Second)
	if t.Before(a) {
		t = a
	}
	return ChangeWindow{After: a, Through: t}, nil
}

// LookBack widens a window by the span a cursor says it is whole for, so the
// poll reports a save from that span which the search had not returned when
// the earlier window was read.
func (w ChangeWindow) LookBack(c ChangeCursor) ChangeWindow {
	if c.Lookback <= 0 {
		return w
	}
	w.Late = w.After.Add(-time.Duration(c.Lookback) * time.Second)
	w.reported = make(map[string]bool, len(c.Reported))
	for _, id := range c.Reported {
		w.reported[id] = true
	}
	return w
}

// late is the start of the span read again, which is After when there is none.
func (w ChangeWindow) late() time.Time {
	if w.Late.IsZero() || w.Late.After(w.After) {
		return w.After
	}
	return w.Late
}

// Admits reports whether a save is to be reported by this poll: it belongs to
// the window, or it is in the span read again and was not reported before.
func (w ChangeWindow) Admits(created time.Time, id string) bool {
	if w.Holds(created) {
		return true
	}
	c := created.UTC().Truncate(time.Second)
	return c.After(w.late()) && !c.After(w.After) && !w.reported[id]
}

// Holds reports whether a change belongs to this window.
//
// Exclusive below and inclusive above, which is what makes two consecutive
// windows cover every instant exactly once. Both bounds are truncated to the
// second by NewChangeWindow, and the changelog timestamps this compares against
// are published to the second, so the comparison is between two values of the
// same precision rather than between a published one and a stored one.
func (w ChangeWindow) Holds(created time.Time) bool {
	c := created.UTC().Truncate(time.Second)
	return c.After(w.After) && !c.After(w.Through)
}

// Floor is the JQL bound that selects every issue this window could hold a
// change for.
//
// It is the window's lower bound rounded **down** to the minute, because a
// minute is the finest bound JQL can express. That widens the candidate set by
// up to fifty-nine seconds of issues, whose older changes Holds then drops. The
// widening is the cost of the measurement in the file comment above, and it is
// the safe direction: rounding up would ask the server to skip the part of the
// minute the window still needs.
//
// loc is the timezone on the Jira account's profile, because JQL evaluates a
// literal in that zone rather than in UTC. Passing UTC for an account on
// America/Chicago produces a bound five hours wrong, silently, and in the
// direction that drops changes.
//
// jql.MinuteBound does the rounding, the one place an instant becomes a
// literal. This truncated in the account's zone itself until 2026-10-02, which
// in the hour the clocks go back sent a minute that happens twice, and a server
// reading it as the later one skips an hour of changes.
func (w ChangeWindow) Floor(loc *time.Location) (string, error) {
	if loc == nil {
		return "", errs.Runtime("NO_TIMEZONE",
			"a change feed cannot mint a query bound without the account's timezone")
	}
	literal, _, ok := jql.MinuteBound(w.late(), loc, jql.RoundDown)
	if !ok {
		return "", errs.Usage("UNBOUNDABLE_DATE",
			"--since cannot be sent as a minute of the account's clock").
			WithDetail("bound %s, read in %s", w.After.Format(time.RFC3339), loc).
			WithRemedy("pass a date or an offset to start a new feed")
	}
	return literal, nil
}

// Cursor is the resume point a poll over this window ends at, with no
// lookback.
func (w ChangeWindow) Cursor(kind site.Kind) ChangeCursor {
	return NewChangeCursor(kind, w.Through)
}

// FeedSave is one save a poll read: its id and when it was created.
type FeedSave struct {
	ID      string
	Created time.Time
}

// NextCursor is the resume point after a whole poll, carrying the saves it
// read in the last span before Through so the next poll can tell a late save
// from one already reported.
//
// The span is span, cut to where this poll's own reading began. Before Late
// the candidate search did not look, so a save there may have been reported
// and not read here, and a set that claimed that ground would report it again.
// A first poll, and the first poll from a cursor minted before issue 322, so
// carry less than span, and the poll after carries all of it.
//
// Every save in the span is reported by the time this is minted: one in the
// window was written now, and one before it was either written now as late or
// is in the set this poll was given.
func (w ChangeWindow) NextCursor(kind site.Kind, span time.Duration, read []FeedSave) ChangeCursor {
	c := NewChangeCursor(kind, w.Through)
	from := w.Through.Add(-span)
	if from.Before(w.late()) {
		from = w.late()
	}
	if !from.Before(w.Through) {
		return c
	}
	c.Lookback = int(w.Through.Sub(from) / time.Second)
	for _, s := range read {
		at := s.Created.UTC().Truncate(time.Second)
		if at.After(from) && !at.After(w.Through) {
			c.Reported = append(c.Reported, s.ID)
		}
	}
	slices.Sort(c.Reported)
	c.Reported = slices.Compact(c.Reported)
	return c
}
