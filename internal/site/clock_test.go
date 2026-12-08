package site_test

import (
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/site"
)

// These moved here from internal/resource/issue with the function they cover.
// It read the site's clock for the change feed, and a diagnostic in internal/cli
// needs the same answer — which it cannot get from a resource, because only the
// edges may import one. The tests come along because a moved function whose
// tests stayed behind is a function nobody is testing where it now lives.

// TestTheSiteClockIsTheSitesAndNotThisMachines is the reason a request is spent
// on /serverInfo at all. Every timestamp it will be compared against was written
// by the server.
func TestTheSiteClockIsTheSitesAndNotThisMachines(t *testing.T) {
	doer := &stubDoer{body: `{"deploymentType":"Cloud","version":"1001.0.0",` +
		`"serverTime":"2019-03-04T05:06:07.891-0600"}`}

	got, err := site.Now(t.Context(), doer, site.Info{Kind: site.Cloud})
	if err != nil {
		t.Fatalf("site clock: %v", err)
	}
	// A date no machine running this test has on its own clock, and an offset
	// that is not UTC, so an implementation reading either would fail here.
	want := time.Date(2019, 3, 4, 11, 6, 7, 891_000_000, time.UTC)
	if !got.Equal(want) {
		t.Errorf("site clock = %s, want %s", got, want)
	}
}

func TestASiteThatReportsNoClockIsRefused(t *testing.T) {
	doer := &stubDoer{body: `{"deploymentType":"Cloud","version":"1001.0.0"}`}

	_, err := site.Now(t.Context(), doer, site.Info{Kind: site.Cloud})
	e := requireCode(t, err, "NO_SERVER_TIME")
	if e.Detail == "" {
		t.Error("refusal does not say why the clock is needed")
	}
}

func TestAClockThisToolCannotParseIsRefused(t *testing.T) {
	doer := &stubDoer{body: `{"deploymentType":"Cloud","serverTime":"last Tuesday"}`}

	_, err := site.Now(t.Context(), doer, site.Info{Kind: site.Cloud})
	_ = requireCode(t, err, "MALFORMED_TIMESTAMP")
}

// TestEveryLayoutJiraSendsIsRead covers the list itself, which is the reason
// this moved: two packages parsing Jira timestamps from two copies of one list
// is the defect this tree has paid for twice in internal/adf.
func TestEveryLayoutJiraSendsIsRead(t *testing.T) {
	want := time.Date(2026, 8, 17, 14, 30, 0, 0, time.UTC)
	for _, value := range []string{
		"2026-08-17T14:30:00.000+0000",
		"2026-08-17T09:30:00.000-0500",
		"2026-08-17T14:30:00+0000",
		"2026-08-17T14:30:00Z",
		"2026-08-17T14:30:00.000000000Z",
	} {
		got, ok := site.ParseTime(value)
		if !ok {
			t.Errorf("ParseTime(%q) refused a form Jira sends", value)
			continue
		}
		if !got.Equal(want) {
			t.Errorf("ParseTime(%q) = %s, want %s", value, got, want)
		}
	}

	if _, ok := site.ParseTime("last Tuesday"); ok {
		t.Error("ParseTime accepted something that is not a timestamp")
	}
}

// TestATimestampOutsideRFC3339sYearsIsRefusedAsJirasValue is issue 307. Each
// of these parses, and an offset carries each one past 9999 or before 0000 in
// UTC, where RFC 3339 has no spelling. Formatted anyway they reached the
// writer, which refused them as SCHEMA_VIOLATION, a bug report about this tool
// for a date Jira holds.
func TestATimestampOutsideRFC3339sYearsIsRefusedAsJirasValue(t *testing.T) {
	for _, value := range []string{
		"9999-12-31T0:01:00-2359",
		"9999-12-31T23:00:00.000-0500",
		"0000-01-01T00:00:00.000+0001",
		"0000-01-01T00:00:00+00:01",
	} {
		got, err := site.NormalizeTime("endDate", value)
		if err == nil {
			t.Errorf("NormalizeTime(%q) = %q, want MALFORMED_TIMESTAMP", value, got)
			continue
		}
		e := requireCode(t, err, "MALFORMED_TIMESTAMP")
		if !strings.Contains(e.Message, "endDate") || !strings.Contains(e.Detail, value) {
			t.Errorf("the refusal does not name the field and the value: %s; %s",
				e.Message, e.Detail)
		}
		if strings.Contains(e.Remedy, "format changed") {
			t.Errorf("the remedy blames the format for a value that parsed: %s", e.Remedy)
		}
	}
}

// TestTheEndsOfRFC3339sYearsAreStillWritten keeps the check from being one
// year too eager: an instant inside 0000 to 9999 in UTC is written, however
// close to the edge, and whatever offset brought it there.
func TestTheEndsOfRFC3339sYearsAreStillWritten(t *testing.T) {
	for value, want := range map[string]string{
		"9999-12-31T23:59:59Z":         "9999-12-31T23:59:59Z",
		"9999-12-31T23:59:59.000+0100": "9999-12-31T22:59:59Z",
		"0000-01-01T00:00:00Z":         "0000-01-01T00:00:00Z",
		"0000-01-01T00:00:00.000-0100": "0000-01-01T01:00:00Z",
		"":                             "",
	} {
		got, err := site.NormalizeTime("endDate", value)
		if err != nil {
			t.Errorf("NormalizeTime(%q) refused: %v", value, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeTime(%q) = %q, want %q", value, got, want)
		}
	}
}

// requireCode fails unless err is this tool's structured error with this code.
func requireCode(t *testing.T, err error, code string) *errs.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %s", code)
	}
	structured, ok := errs.AsError(err)
	if !ok {
		t.Fatalf("error is not structured: %v", err)
	}
	if structured.Code != code {
		t.Fatalf("code = %q, want %s (%v)", structured.Code, code, err)
	}
	return structured
}

// TestTheRateLimitDisclosureRidesTheClockRequest is why ReadStatus exists at
// all: the headers are on the response the clock already costs, so asking for
// them separately would be a second round trip for something already in hand.
func TestTheRateLimitDisclosureRidesTheClockRequest(t *testing.T) {
	doer := &stubDoer{
		body: `{"deploymentType":"Cloud","serverTime":"2019-03-04T05:06:07.891-0600"}`,
		// The canonical spelling is what http.Header.Get matches, and the wire
		// spelling of the fourth differs from it by case: a map keyed the other
		// way would silently read nothing.
		header: map[string][]string{
			"Ratelimit":             {`"jira-burst-based";r=348;t=1`},
			"Ratelimit-Policy":      {`"jira-burst-based";q=100;w=1`},
			"X-Ratelimit-Limit":     {"350"},
			"X-Ratelimit-Remaining": {"348"},
		},
	}

	status, err := site.ReadStatus(t.Context(), doer, site.Info{Kind: site.Cloud})
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if doer.calls != 1 {
		t.Errorf("calls = %d, want 1: the clock and the limits are one response", doer.calls)
	}
	if !status.Limits.Disclosed() {
		t.Fatal("the site advertised a policy and none was read")
	}
	if got := status.Limits.Policy; got != `"jira-burst-based";q=100;w=1` {
		t.Errorf("policy = %q, want the header verbatim", got)
	}
	if got := status.Limits.Remaining; got != "348" {
		t.Errorf("remaining = %q, want 348", got)
	}
	if status.Time.IsZero() {
		t.Error("the clock came back zero from a response that carried one")
	}
}

// TestASiteThatAdvertisesNothingSaysSo is the Data Center case, measured
// 2026-08-17 against 10.4.0: a normal 200 carries no rate-limit header of any
// kind. Silence is an answer, and it has to be distinguishable from a zero.
func TestASiteThatAdvertisesNothingSaysSo(t *testing.T) {
	doer := &stubDoer{
		body: `{"deploymentType":"Server","serverTime":"2019-03-04T05:06:07.891-0600"}`,
	}

	status, err := site.ReadStatus(t.Context(), doer, site.Info{Kind: site.DataCenter})
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if status.Limits.Disclosed() {
		t.Errorf("limits = %+v, and the site sent no such header", status.Limits)
	}
}
