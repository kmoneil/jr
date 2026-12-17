package issue_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/resource/issue"
	"github.com/kmoneil/jr/internal/site"
)

// wantCode fails unless err is this tool's structured error carrying code.
func wantCode(t *testing.T, err error, code string) *errs.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %s", code)
	}
	structured, ok := errors.AsType[*errs.Error](err)
	if !ok {
		t.Fatalf("error is not structured: %v", err)
	}
	if structured.Code != code {
		t.Fatalf("code = %q, want %s (%v)", structured.Code, code, err)
	}
	return structured
}

func TestAChangeCursorSurvivesTheRoundTrip(t *testing.T) {
	through := time.Date(2026, 8, 17, 14, 30, 45, 0, time.UTC)
	encoded := issue.EncodeChangeCursor(issue.NewChangeCursor(site.Cloud, through))
	if encoded == "" {
		t.Fatal("a minted cursor encoded to nothing")
	}

	back, err := issue.DecodeChangeCursor(encoded, site.Cloud)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	got, ok := back.Instant()
	if !ok {
		t.Fatalf("decoded cursor carries no instant: %+v", back)
	}
	if !got.Equal(through) {
		t.Errorf("instant = %s, want %s", got, through)
	}
}

// TestACursorIsTruncatedDownwardsToTheSecond holds the rounding direction, which
// decides whether a fraction of a second is claimed as reported or left for the
// next poll. Down is the safe direction: the changelog is published to the
// second, so rounding up would say a second had been reported when part of it
// had not been looked at.
func TestACursorIsTruncatedDownwardsToTheSecond(t *testing.T) {
	through := time.Date(2026, 8, 17, 14, 30, 45, 900_000_000, time.UTC)
	c := issue.NewChangeCursor(site.Cloud, through)

	got, ok := c.Instant()
	if !ok {
		t.Fatalf("cursor carries no instant: %+v", c)
	}
	want := time.Date(2026, 8, 17, 14, 30, 45, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("instant = %s, want %s", got, want)
	}
}

// TestAChangeCursorIsRefusedOnTheOtherDeployment is the same rule PageToken has,
// for a sharper reason: a cursor names a window of one site's changelog, and the
// other site's history in that window is somebody else's answer.
func TestAChangeCursorIsRefusedOnTheOtherDeployment(t *testing.T) {
	minted := issue.EncodeChangeCursor(
		issue.NewChangeCursor(site.Cloud, time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC)))

	_, err := issue.DecodeChangeCursor(minted, site.DataCenter)
	e := wantCode(t, err, "INVALID_SINCE_TOKEN")
	if e.Remedy == "" {
		t.Error("refusal carries no remedy")
	}
}

func TestAGarbledSinceTokenIsAUsageError(t *testing.T) {
	cases := map[string]string{
		"not base64":         "not a token!!",
		"not JSON":           "bm90IEpTT04",                             // "not JSON".
		"names no site":      "eyJ0IjoiMjAyNi0wOC0xN1QxNDowMDowMFoifQ",  // {"t":"2026-08-17T14:00:00Z"}.
		"carries no time":    "eyJkIjoiY2xvdWQifQ",                      // {"d":"cloud"}.
		"time is not a time": "eyJkIjoiY2xvdWQiLCJ0IjoieWVzdGVyZGF5In0", // {"d":"cloud","t":"yesterday"}.
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := issue.DecodeChangeCursor(token, site.Cloud)
			e := wantCode(t, err, "INVALID_SINCE_TOKEN")
			if e.Exit == 0 {
				t.Error("refusal carries no exit code")
			}
		})
	}
}

// TestACursorIsToldApartFromADate keeps the two --since forms from being
// diagnosed as each other. A date that failed as a cursor would be reported as a
// garbled token, which sends somebody looking for the token they never had.
func TestACursorIsToldApartFromADate(t *testing.T) {
	cursor := issue.EncodeChangeCursor(
		issue.NewChangeCursor(site.DataCenter, time.Date(2026, 8, 17, 9, 0, 0, 0, time.UTC)))
	if !issue.LooksLikeChangeCursor(cursor) {
		t.Errorf("a minted cursor %q does not look like one", cursor)
	}

	// Every date form the feed accepts, plus two that decode as base64 and are
	// still not cursors. "-7d" is not valid base64; "2026" is.
	for _, date := range []string{"-7d", "-1w 2d", "2026-08-10", "2026-08-10 14:30", "2026", "abcd"} {
		if issue.LooksLikeChangeCursor(date) {
			t.Errorf("%q was read as a cursor", date)
		}
	}
}

// TestTwoConsecutiveWindowsReportEveryChangeExactlyOnce is the property the
// whole design exists for, and it is asserted over the case a hand-written
// fixture would never contain: a bulk edit that stamps many changes with one
// timestamp, landing exactly on a window boundary.
//
// A pair cursor breaks here. It resumes from the last row it saw, so the rest of
// the tie is either re-reported (resume at the timestamp) or dropped (resume at
// the next one), and which of the two depends on the order the server returned
// them in. A window has no row in it and no tie to break.
func TestTwoConsecutiveWindowsReportEveryChangeExactlyOnce(t *testing.T) {
	at := func(s string) time.Time {
		t.Helper()
		parsed, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("parse %s: %v", s, err)
		}
		return parsed
	}

	// Four hundred changes on the boundary second, one before it, one after.
	var changes []time.Time
	changes = append(changes, at("2026-08-17T14:29:59Z"))
	for range 400 {
		changes = append(changes, at("2026-08-17T14:30:00Z"))
	}
	changes = append(changes, at("2026-08-17T14:30:01Z"))

	first, err := issue.NewChangeWindow(at("2026-08-17T14:00:00Z"), at("2026-08-17T14:30:00Z"))
	if err != nil {
		t.Fatalf("first window: %v", err)
	}
	// The second poll resumes from the first's cursor, the way a caller does.
	resumed, err := issue.DecodeChangeCursor(
		issue.EncodeChangeCursor(first.Cursor(site.Cloud)), site.Cloud)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	after, ok := resumed.Instant()
	if !ok {
		t.Fatal("resumed cursor carries no instant")
	}
	second, err := issue.NewChangeWindow(after, at("2026-08-17T15:00:00Z"))
	if err != nil {
		t.Fatalf("second window: %v", err)
	}

	for i, c := range changes {
		reported := 0
		for _, w := range []issue.ChangeWindow{first, second} {
			if w.Holds(c) {
				reported++
			}
		}
		if reported != 1 {
			t.Errorf("change %d at %s reported %d times, want exactly 1", i, c.Format(time.RFC3339), reported)
		}
	}

	// And the tie is whole on one side. The first window's clock read in its
	// second, so none of it is claimed until that second has finished, and all
	// of it belongs to the next window.
	if first.Holds(changes[1]) {
		t.Error("a change in the second the clock read in was claimed before " +
			"that second had finished")
	}
	if !second.Holds(changes[1]) {
		t.Error("the next window does not report the second the previous " +
			"clock read in")
	}
}

// TestAWindowLeavesTheSecondItsClockReadInToTheNextWindow is issue 321. The
// clock reads 14:30:00.300, the search runs, and a change is written at
// 14:30:00.700, after it. A window ending at 14:30:00 claimed that change
// although its search could not have seen it, and the next window, opening
// after 14:30:00, excluded it: reported by no poll, at exit 0, with a cursor.
func TestAWindowLeavesTheSecondItsClockReadInToTheNextWindow(t *testing.T) {
	clock := time.Date(2026, 8, 17, 14, 30, 0, 300e6, time.UTC)
	written := time.Date(2026, 8, 17, 14, 30, 0, 700e6, time.UTC)

	first, err := issue.NewChangeWindow(time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC), clock)
	if err != nil {
		t.Fatalf("first window: %v", err)
	}
	if first.Holds(written) {
		t.Errorf("a window whose clock read at %s claims a change written at %s",
			clock.Format(time.RFC3339Nano), written.Format(time.RFC3339Nano))
	}

	after, ok := first.Cursor(site.Cloud).Instant()
	if !ok {
		t.Fatal("the cursor carries no instant")
	}
	second, err := issue.NewChangeWindow(after, clock.Add(5*time.Second))
	if err != nil {
		t.Fatalf("second window: %v", err)
	}
	if !second.Holds(written) {
		t.Errorf("the change at %s is in neither window: the first ends at %s, "+
			"the second opens after %s", written.Format(time.RFC3339Nano),
			first.Through.Format(time.RFC3339), second.After.Format(time.RFC3339))
	}
}

// TestAChangeOlderThanTheWindowIsNotReported covers the other half of the
// bound: the candidate query is widened to a whole minute, so the issues it
// returns carry changes from before the window that must not be emitted again.
func TestAChangeOlderThanTheWindowIsNotReported(t *testing.T) {
	after := time.Date(2026, 8, 17, 14, 30, 30, 0, time.UTC)
	through := time.Date(2026, 8, 17, 15, 0, 0, 0, time.UTC)
	w, err := issue.NewChangeWindow(after, through)
	if err != nil {
		t.Fatalf("window: %v", err)
	}

	// Inside the minute the floor widened to, and before the window opened.
	older := time.Date(2026, 8, 17, 14, 30, 5, 0, time.UTC)
	if w.Holds(older) {
		t.Errorf("a change at %s was reported by a window opening at %s", older, after)
	}
	// After the upper bound: it belongs to the next poll, not this one.
	newer := time.Date(2026, 8, 17, 15, 0, 1, 0, time.UTC)
	if w.Holds(newer) {
		t.Errorf("a change at %s was reported by a window closing at %s", newer, through)
	}
}

// TestAWindowFloorsItsQueryBoundToTheAccountsMinute holds the two things the
// bound has to get right at once, and both have already cost somebody a session
// in this repository: JQL cannot express a second, and it reads a literal in the
// account's timezone rather than in UTC.
func TestAWindowFloorsItsQueryBoundToTheAccountsMinute(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}

	w, err := issue.NewChangeWindow(
		time.Date(2026, 8, 17, 14, 30, 45, 0, time.UTC),
		time.Date(2026, 8, 17, 15, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("window: %v", err)
	}

	got, err := w.Floor(chicago)
	if err != nil {
		t.Fatalf("floor: %v", err)
	}
	// 14:30:45Z is 09:30:45 in Chicago, and the seconds are floored away rather
	// than rounded up: the window still needs the rest of that minute.
	if want := "2026-08-17 09:30"; got != want {
		t.Errorf("floor = %q, want %q", got, want)
	}

	utc, err := w.Floor(time.UTC)
	if err != nil {
		t.Fatalf("floor in UTC: %v", err)
	}
	if utc == got {
		t.Error("the bound did not move with the account's timezone, so it is not being read in one")
	}
}

// TestAWindowFloorNeverNamesAMinuteThatHappensTwice is the night the clocks go
// back. New York reads 01:00 to 01:59 twice on 2026-11-01, so a bound of
// "01:30" names two instants an hour apart, and a server reading it as the
// later one skips an hour of changes the window still needs. The floor moves
// on to 00:59, the nearest minute down that names one instant.
func TestAWindowFloorNeverNamesAMinuteThatHappensTwice(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	// 05:30Z is 01:30 EDT, the first time round.
	w, err := issue.NewChangeWindow(
		time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	got, err := w.Floor(ny)
	if err != nil {
		t.Fatalf("floor: %v", err)
	}
	if want := "2026-11-01 00:59"; got != want {
		t.Errorf("floor = %q, want %q", got, want)
	}
}

func TestAWindowWithoutATimezoneIsRefused(t *testing.T) {
	w, err := issue.NewChangeWindow(
		time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 17, 15, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	_, err = w.Floor(nil)
	_ = wantCode(t, err, "NO_TIMEZONE")
}

// TestAWindowThatRunsBackwardsIsRefused. A cursor ahead of the site's clock is
// not a rounding error to be clamped: it came from another site, or the clock
// moved, and either way this tool cannot say what happened in between.
func TestAWindowThatRunsBackwardsIsRefused(t *testing.T) {
	_, err := issue.NewChangeWindow(
		time.Date(2026, 8, 17, 15, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC))
	e := wantCode(t, err, "SINCE_AFTER_NOW")
	if e.Detail == "" {
		t.Error("refusal does not say which two times disagreed")
	}
}

// TestAnEmptyWindowIsAllowed. Two polls inside one second are ordinary, and so
// is a bound in the second the clock reads in: a cursor minted before issue 321
// was fixed, or a --since naming the current second. Neither is ahead of the
// clock, so neither is refused, and the window ends where it began rather than
// a second earlier: a cursor that moved backwards would report that second
// again on the next poll.
func TestAnEmptyWindowIsAllowed(t *testing.T) {
	at := time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC)
	for _, clock := range []time.Time{at, at.Add(300 * time.Millisecond)} {
		w, err := issue.NewChangeWindow(at, clock)
		if err != nil {
			t.Fatalf("window at clock %s: %v", clock.Format(time.RFC3339Nano), err)
		}
		if w.Holds(at) {
			t.Error("a change at the previous bound was reported again")
		}
		if !w.Through.Equal(at) {
			t.Errorf("window from %s at clock %s ends at %s, want it to end where "+
				"it began", at.Format(time.RFC3339), clock.Format(time.RFC3339Nano),
				w.Through.Format(time.RFC3339))
		}
	}
}

// lookbackAt is a UTC instant on the day these tests use.
func lookbackAt(hms string) time.Time {
	t, err := time.Parse(time.RFC3339, "2026-08-17T"+hms+"Z")
	if err != nil {
		panic(err)
	}
	return t
}

// TestALookbackCursorSurvivesTheRoundTrip. The ids are what tell a late save
// from one already reported, so a cursor that lost them in encoding would
// report the whole span again on the next poll.
func TestALookbackCursorSurvivesTheRoundTrip(t *testing.T) {
	w, err := issue.NewChangeWindow(lookbackAt("14:00:00"), lookbackAt("14:30:00"))
	if err != nil {
		t.Fatal(err)
	}
	next := w.NextCursor(site.Cloud, issue.FeedLookback(site.Cloud), []issue.FeedSave{
		{ID: "702", Created: lookbackAt("14:29:59")},
		{ID: "700", Created: lookbackAt("14:28:30")},
		{ID: "702", Created: lookbackAt("14:29:59")}, // Two fields of one save.
		{ID: "699", Created: lookbackAt("14:27:59")}, // At the span's open end.
	})
	back, err := issue.DecodeChangeCursor(issue.EncodeChangeCursor(next), site.Cloud)
	if err != nil {
		t.Fatal(err)
	}
	if back.Lookback != 120 {
		t.Errorf("lookback = %d, want 120", back.Lookback)
	}
	if got := fmt.Sprint(back.Reported); got != "[700 702]" {
		t.Errorf("reported = %s, want [700 702]: sorted, once each, and only "+
			"inside (through-120s, through]", got)
	}
}

// TestADataCenterCursorIsUnchanged. Data Center's search lagged nothing on the
// rig, so it carries no lookback, and its cursor is byte for byte what it was
// before issue 322.
func TestADataCenterCursorIsUnchanged(t *testing.T) {
	w, err := issue.NewChangeWindow(lookbackAt("14:00:00"), lookbackAt("14:30:00"))
	if err != nil {
		t.Fatal(err)
	}
	got := issue.EncodeChangeCursor(w.NextCursor(site.DataCenter,
		issue.FeedLookback(site.DataCenter),
		[]issue.FeedSave{{ID: "700", Created: lookbackAt("14:29:00")}}))
	want := issue.EncodeChangeCursor(w.Cursor(site.DataCenter))
	if got != want {
		t.Errorf("cursor = %s, want %s", got, want)
	}
}

// TestALookbackClaimsOnlyWhatThePollRead. Before the window's start this poll
// did not search, so a save there may have been reported by an earlier poll
// and not read by this one. A set claiming that ground would make the next
// poll report it again, so a first poll an hour wide claims two minutes, and
// one ten seconds wide claims ten seconds.
func TestALookbackClaimsOnlyWhatThePollRead(t *testing.T) {
	w, err := issue.NewChangeWindow(lookbackAt("14:29:49"), lookbackAt("14:30:00"))
	if err != nil {
		t.Fatal(err)
	}
	next := w.NextCursor(site.Cloud, issue.FeedLookback(site.Cloud), nil)
	if next.Lookback != 10 {
		t.Errorf("lookback = %d, want 10: the window (14:29:49, 14:29:59]", next.Lookback)
	}
}

// TestALateSaveIsAdmittedOnceAndOnlyInsideTheLookback.
func TestALateSaveIsAdmittedOnceAndOnlyInsideTheLookback(t *testing.T) {
	cursor := issue.ChangeCursor{
		Deployment: site.Cloud, Through: "2026-08-17T14:29:59Z",
		Lookback: 120, Reported: []string{"700"},
	}
	w, err := issue.NewChangeWindow(lookbackAt("14:29:59"), lookbackAt("14:30:05"))
	if err != nil {
		t.Fatal(err)
	}
	w = w.LookBack(cursor)
	for _, tc := range []struct {
		id   string
		at   string
		want bool
	}{
		{"701", "14:30:02", true},  // In the window.
		{"702", "14:29:30", true},  // Late, and not reported.
		{"700", "14:29:30", false}, // Late, and reported already.
		{"703", "14:27:59", false}, // At the lookback's open end.
		{"704", "14:30:05", false}, // Past the window.
	} {
		if got := w.Admits(lookbackAt(tc.at), tc.id); got != tc.want {
			t.Errorf("save %s at %s: admitted %v, want %v", tc.id, tc.at, got, tc.want)
		}
	}

	// A cursor from before issue 322 carries no lookback and reads nothing again.
	old, err := issue.NewChangeWindow(lookbackAt("14:29:59"), lookbackAt("14:30:05"))
	if err != nil {
		t.Fatal(err)
	}
	old = old.LookBack(issue.ChangeCursor{Deployment: site.Cloud, Through: "2026-08-17T14:29:59Z"})
	if old.Admits(lookbackAt("14:29:30"), "702") {
		t.Error("a cursor with no lookback admitted a save before its window")
	}
}

// TestACursorClaimingAnUnboundedLookbackIsRefused. A hand-edited cursor must
// not turn a poll into a re-read of the project's history.
func TestACursorClaimingAnUnboundedLookbackIsRefused(t *testing.T) {
	for _, l := range []int{-1, 3601} {
		c := issue.ChangeCursor{Deployment: site.Cloud, Through: "2026-08-17T14:29:59Z", Lookback: l}
		_, err := issue.ParseChangeCursor(issue.EncodeChangeCursor(c))
		_ = wantCode(t, err, "INVALID_SINCE_TOKEN")
	}
}
