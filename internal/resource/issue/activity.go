package issue

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/jql"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
)

// Kinds the activity command emits.
const (
	KindActivity = "issue.activity"
	// v2 adds `truncated` and `length` to an event's body, written when
	// --body-chars cut it. v3 adds the `created` event kind (issue 278). v4
	// adds `lossy` to an event's body, written when --lossy-body dropped a
	// mark from it (issue 315).
	VersionActivity = 4
)

// Event kinds. Closed, and extendable only by a schema bump, because branching
// on this attribute is the intended use.
const (
	EventComment    = "comment"
	EventTransition = "transition"
	EventField      = "field"
	EventWorklog    = "worklog"
	// EventCreated is an issue being created, attributed to its creator.
	EventCreated = "created"
)

// EventKinds is every kind an event can have, in the order they are documented.
//
// created is last because it was added last, so the order `jr schema` and the
// contract list the older four in does not move.
func EventKinds() []string {
	return []string{EventComment, EventTransition, EventField, EventWorklog, EventCreated}
}

func init() {
	registry.Register(activityCommand())

	render.RegisterSchema(KindActivity, EventSchema())
}

// EventSchema is the shape of one thing that happened.
//
// The kind-specific parts are separate optional children rather than one
// polymorphic `detail`, because a consumer branching on `kind` wants the value
// and not a rendering of it: a transition's `from` and `to` are two values, and
// joining them into "In Progress -> Blocked" would make every reader parse the
// arrow back out.
func EventSchema() *render.Schema {
	return &render.Schema{
		Element: "event",
		Attrs: []render.Field{
			{Name: "kind", Type: render.TypeString, Enum: EventKinds()},
			{Name: "issue", Type: render.TypeString},
			// The field a transition or a field event moved. Absent on the
			// other kinds, which move nothing.
			{Name: "field", Type: render.TypeString, Optional: true},
		},
		Children: []render.Child{
			{Schema: render.Leaf("at", render.TypeTimestamp)},
			{Schema: authorSchema()},
			{Schema: valueSchema("from"), Optional: true},
			{Schema: valueSchema("to"), Optional: true},
			{Schema: eventBodySchema(), Optional: true},
			{Schema: &render.Schema{
				// A worklog's duration, as the server's own words and as the
				// seconds it resolved them to. "2h" is what somebody typed and
				// 7200 is what anything summing them needs.
				Element: "time-spent",
				Attrs:   []render.Field{{Name: "seconds", Type: render.TypeInt}},
				Text:    &render.Field{Type: render.TypeString},
			}, Optional: true},
		},
	}
}

// Event is one thing that happened to one issue.
type Event struct {
	Kind   string
	At     string
	Issue  string
	Author User

	// Field, From and To are set on a transition or a field change. HasFrom
	// and HasTo distinguish a side the server did not send from one it sent
	// empty, exactly as Change does.
	Field   string
	From    string
	FromID  string
	HasFrom bool
	To      string
	ToID    string
	HasTo   bool

	// Body is a comment's text and BodyFormat the markup it is in.
	Body       string
	BodyFormat string
	// BodyLength is the whole body's length in characters when --body-chars
	// cut it, and zero when Body is the whole body. BodyBounded records that
	// --body-chars was in effect at all, cut or not.
	BodyLength  int
	BodyBounded bool

	// TimeSpent is a worklog's duration as the server words it, and Seconds
	// the same duration resolved.
	TimeSpent string
	Seconds   int

	// note is why Body is the document rather than markdown, or what
	// --lossy-body dropped from it, and owner the name the warning gives the
	// body. Both are empty for every other event, and both are cleared with
	// the body under --no-body, since a body that is not written has nothing
	// to warn about.
	note  bodyNote
	owner string
}

// Node renders one event.
func (e Event) Node() *render.Node {
	n := render.El("event").
		Attr("kind", e.Kind).
		Attr("issue", e.Issue).
		AttrIf("field", e.Field)

	n.Leaf("at", e.At)
	n.Child(render.El("author").
		AttrIf("id", e.Author.ID).
		Attr("display", e.Author.Display))

	if e.HasFrom {
		n.Child(render.El("from").AttrIf("id", e.FromID).SetText(e.From))
	}
	if e.HasTo {
		n.Child(render.El("to").AttrIf("id", e.ToID).SetText(e.To))
	}
	if e.Body != "" {
		n.Child(e.bodyNode())
	}
	if e.TimeSpent != "" {
		n.Child(render.El("time-spent").
			Attr("seconds", strconv.Itoa(e.Seconds)).
			SetText(e.TimeSpent))
	}
	return n
}

// ActivityColumns is the default TSV column set.
//
// Every column is a value and none of them is a rendering: a row of one kind
// leaves the columns the other kinds use empty, which is what "this event has
// no such part" looks like in a format with no way to omit a cell. The two
// unbounded columns, a comment body and a changed value, are last.
func ActivityColumns() []render.Column {
	return []render.Column{
		{Header: "at", Path: "at"},
		{Header: "issue", Path: "@issue"},
		{Header: "kind", Path: "@kind"},
		{Header: "author", Path: "author@display"},
		{Header: "field", Path: "@field"},
		{Header: "time-spent", Path: "time-spent"},
		{Header: "from", Path: "from"},
		{Header: "to", Path: "to"},
		{Header: "body", Path: "body"},
	}
}

// noBodyFlag drops the text of a comment or a worklog note.
const noBodyFlag = "no-body"

// activityColumnsFor drops the body column when --no-body is given, and adds
// body-length after it when --body-chars is.
//
// The column has to go as well as the element, or TSV would carry a header for
// something no row can fill: the writer builds a row per column, so a column
// whose path resolves to nothing is an empty cell on every line rather than no
// column at all. That is the shape of the defect --field had before
// nativeColumns existed, arrived at from the other direction.
func activityColumnsFor(inv *registry.Invocation) []render.Column {
	cols := ActivityColumns()
	if inv.Flags.WasSet(bodyCharsFlag) {
		return append(cols, bodyLengthColumn)
	}
	if !inv.Flags.Bool(noBodyFlag) {
		return cols
	}
	out := make([]render.Column, 0, len(cols))
	for _, c := range cols {
		if c.Header == "body" {
			continue
		}
		out = append(out, c)
	}
	return out
}

// eventsFrom turns one issue's projections into events.
//
// Transitions and field changes are the same source and differ only in which
// field moved, so `status` becomes a transition and everything else a field
// change. That is a rendering decision made once here rather than by every
// consumer writing `if field == "status"`.
func eventsFrom(i Issue) []Event {
	var out []Event
	// Every issue was created once, and whether that is inside the window is
	// the event filter's question, asked of At like every other event's.
	if i.Created != "" {
		out = append(out, Event{
			Kind: EventCreated, At: i.Created, Issue: i.Key, Author: i.creator,
		})
	}
	for _, c := range i.Thread {
		out = append(out, Event{
			Kind: EventComment, At: c.Created, Issue: i.Key, Author: c.Author,
			Body: c.Body, BodyFormat: c.BodyFormat,
			note: c.note, owner: commentOwner(i.Key, c.ID),
		})
	}
	for _, w := range i.Work {
		out = append(out, Event{
			Kind: EventWorklog, At: w.Started, Issue: i.Key, Author: w.Author,
			TimeSpent: w.TimeSpent, Seconds: w.Seconds,
			Body: w.Comment, BodyFormat: w.BodyFormat,
			note: w.note, owner: worklogOwner(i.Key, w.ID),
		})
	}
	for _, c := range i.Changes {
		kind := EventField
		if strings.EqualFold(c.Field, "status") {
			kind = EventTransition
		}
		out = append(out, Event{
			Kind: kind, At: c.Created, Issue: i.Key, Author: c.Author,
			Field: c.Field,
			From:  c.From, FromID: c.FromID, HasFrom: c.HasFrom,
			To: c.To, ToID: c.ToID, HasTo: c.HasTo,
		})
	}
	return out
}

// sortEvents orders a batch newest first, tie-broken by issue key and kind so
// two runs over the same data produce the same rows in the same order.
//
// **The server's order is not a contract and cannot be inherited.** Measured
// 2026-08-12: Cloud returns one issue's changelog oldest-first from
// /issue/{key}/changelog and newest-first from the same data under
// expand=changelog on the search, and Data Center returns it oldest-first from
// the projection. Three orderings across two deployments and one feature, so
// this sorts what it was given and never trusts arrival order.
func sortEvents(events []Event) {
	sort.SliceStable(events, func(a, b int) bool {
		x, y := events[a], events[b]
		if x.At != y.At {
			return x.At > y.At
		}
		if x.Issue != y.Issue {
			return x.Issue < y.Issue
		}
		return x.Kind < y.Kind
	})
}

// Activity flag names.
const (
	sinceFlag = "since"
	untilFlag = "until"
	userFlag  = "user"
	kindFlag  = "kind"
)

// allProjectsFlag lifts the context's project scope.
//
// It is one constant rather than a literal in each command because two commands
// now declare it and a third would be a typo away from declaring something
// else. The name is load-bearing in both directions: `issue list` names it in
// constrainingFlags and in refuseUnconstrainedSweep, and both this command and
// that one read it to decide whether to consult the session for a project.
const allProjectsFlag = "all-projects"

func activityCommand() *registry.Command {
	return &registry.Command{
		Path:            []string{"issue", "activity"},
		ScopedBy:        []string{registry.GlobalProject},
		SeveralProjects: true,
		Summary:         "List what happened across issues, as events rather than rows",
		Description: strings.TrimSpace(`
Merges five sources into one time-ordered feed: the issue's own creation,
comments, transitions, other field changes, and worklogs. Newest first.

Newest first across the whole feed, so every candidate issue is read before a
row is written, whatever --limit says. Candidates arrive in issue-key order,
which says nothing about when anything happened on them, and the newest event
can sit on the last page. --limit keeps the newest events; it does not make the
run cheaper. When it cuts, the warning's total says how many events there were.

This is the question the filters on ` + "`issue list`" + ` each answer part of.
--involving finds issues somebody touched; --changed-by finds issues whose one
named field they moved. Neither says what was done, and assembling that by hand
is where the answer stops being checkable.

--since is required and bounds the candidate set, because a feed with no time
bound is a sweep of every issue the credential can see. It bounds each event as
well, which is a second job and the one this command is for: an issue updated
yesterday holds comments from years ago, and reporting them because their issue
matched answers a question about issues while claiming to answer one about
events. An absolute date is read in the Jira account's timezone, which is what
Jira reads it in and costs one request to learn; a relative offset names an
instant and costs nothing; a date function is refused, because computing one
here would substitute this client's notion of a boundary for the server's.

--until ends the window, in the same forms: events before its instant. --since
keeps the events at or after its own, so two windows that meet at an instant
share no event and miss none. It narrows the answer and not the search: an
issue changed inside the window may have changed again since, so every issue
updated after --since is still read, and --until makes the answer exact without
making the sweep cheaper.

The context's project scopes the candidate search, exactly as it does on
` + "`issue list`" + `, and --all-projects lifts it. Repeating --project scopes it to
several, as it does there. The scope matters more here than it does
there. This is the command somebody points at "what did I do today", and scoped
to one project it answers a narrower question in bytes identical to the wider
one: a complete, empty, exit-0 feed.

**A sweep too large to answer is refused before it starts.** Every candidate's
changelog, comments and worklogs are downloaded, and --user, --kind and the
field filters apply only afterwards, so the cost grows with everybody's updates
in the window rather than with the caller's. One request counts the candidates
first. Above ten search pages, a thousand issues at the default page size, the
run exits 2 with SWEEP_TOO_LARGE, naming the count and the fewest requests the
sweep can take. Narrow it with --project, --jql or a shorter --since, or pass
--max-requests at or above that number to accept the cost. With --user and no
--jql, the remedy spells out the --jql clause for that person's involvement and
says what it misses. A --max-requests that leaves fewer is refused the same
way, because this command has no resume token and a sweep the budget cuts short
cannot be continued. The number is a floor: an issue holding more than twenty
worklogs, or on Cloud more than forty saves in its changelog, costs one request
more for each.

**Where the comment half comes from.** Comment authorship is not searchable in
JQL on either deployment, so comments are matched here rather than by the
server, over the issues --since selected. That set is exact for a question about
a window: adding a comment moves the issue's own updated timestamp, so an issue
somebody commented on inside the window is inside the window, whatever else was
or was not done to it.

The servers also bound what they inline, differently and in different
directions. Cloud returns the newest 20 comments of a longer thread and Data
Center returns all of them; both return the *oldest* 20 worklogs, which for a
feed about recent work is the wrong twenty, so an issue with more than that
costs one further request to read them properly. Cloud bounds the changelog it
inlines at 40 saves and reports how many it holds, so an issue with more costs
one further request too, which reads up to a hundred. Anything still clipped is
reported: the run exits 3 and the warning lists each one under clipped, naming
the issue, the source, how much of it was read, and the command that reads it
whole. The rows cannot say it, because an issue with a clipped thread need not
hold a single event that passed the filters.

A source is clipped only where something inside the window could be missing.
Cloud's twenty comments are the newest twenty, and the changelog read past a
hundred saves is the newest hundred, so when the oldest entry held is already
before --since, everything the server left out is older still and the window
excludes it: that is a complete answer and exits 0. Worklogs are the exception,
because they arrive oldest first and are dated by when the work started, which
a person sets.

**--user matches the account an event is recorded against, which is not always
the person who did the work.** Jira attributes an event to whoever wrote it, and
an integration writes as itself: a commit link, a build result, and
RemoteIssueLink changes generally carry the integration's service account as
their author, not the developer whose commit named the issue. So a day spent on
an issue entirely through commits produces no events for that person, and this
command correctly reports none. That is Jira's data model rather than something
to paper over here, and knowing it is the difference between reading the empty
answer and believing it.

**A created event is the issue's creator's, which is not always its
reporter.** Jira records who made an issue in ` + "`creator`" + `, which nothing can
change, and who it is reported by in ` + "`reporter`" + `, which anybody with the
permission can. An issue filed on somebody else's behalf is reported by them
and created by whoever filed it, so --user matches the person who filed it.
The event is written when the issue's created timestamp falls inside the
window; the changelog has no entry for it on either deployment.

Exit 3 is sharper than it looks when --user is given. It means some events were
not sent, so it also means this person may have events here that you cannot
see — a comment of theirs can sit outside the twenty Cloud returned. An empty
feed that exits 3 is not the same answer as an empty feed that exits 0.`),
		Example: strings.Join([]string{
			buildinfo.App + " issue activity --since -7d",
			buildinfo.App + " issue activity --since -7d --user ada",
			buildinfo.App + " issue activity --since -2h --until -1h",
			buildinfo.App + " issue activity --since -1d --kind transition --format json",
		}, "\n"),
		Flags: []registry.Flag{{
			Name: sinceFlag, Type: registry.TypeString,
			Usage: "only events at or after this date, offset, or RFC 3339 " +
				"instant, e.g. -7d; required, and it bounds the issues searched " +
				"as well as the events reported; a date function like " +
				"startOfWeek() is refused here, because this command compares " +
				"dates itself",
			Required: true,
		}, {
			Name: untilFlag, Type: registry.TypeString,
			Usage: "only events before this date or offset, e.g. -1h; ends the " +
				"window --since starts, and bounds the events reported but not " +
				"the issues searched, so it does not make a sweep cheaper; a " +
				"date function is refused, as on --since",
		}, {
			Name: userFlag, Type: registry.TypeString,
			Usage: "only events by this person, by display name, email, or id; " +
				"the word currentUser resolves to the caller",
		}, {
			Name: kindFlag, Type: registry.TypeString, Repeatable: true,
			Usage: "only events of this kind: comment, transition, field, " +
				"worklog, or created; repeat for several",
		}, {
			Name: "jql", Type: registry.TypeString,
			Usage: "raw JQL narrowing the issues searched, combined with " +
				"--since and always parenthesized",
		}, {
			Name: changedFieldFlag, Type: registry.TypeString, Repeatable: true,
			Usage: "only events about this field, by the name the changelog " +
				"records or by its id; repeat for several; a comment and a " +
				"worklog move no field and so never match",
		}, {
			Name: notChangedFieldFlag, Type: registry.TypeString, Repeatable: true,
			Usage: "drop events about this field, e.g. Rank on a groomed " +
				"backlog; a comment and a worklog move no field and so are " +
				"never dropped; wins over --" + changedFieldFlag,
		}, rawBodyFlag(), lossyBodyFlag(), {
			Name: noBodyFlag, Type: registry.TypeBool,
			Usage: "drop comment and worklog text from the feed, keeping the " +
				"events themselves; the body is the only unbounded column and " +
				"is pure cost when the question is what was touched and when",
		}, {
			Name: bodyCharsFlag, Type: registry.TypeInt,
			Usage: "cut each comment and worklog body to its first N characters, " +
				"marking a cut body with its whole length; between the whole " +
				"text and --no-body",
		}, {
			Name: allProjectsFlag, Type: registry.TypeBool,
			Usage: "search every project the credential can see, ignoring " +
				"the context's; --since still bounds the sweep in time",
		}, {
			Name: "page-size", Type: registry.TypeInt,
			Usage: "issues per HTTP request, 1 to 100; transport tuning only",
		}},
		Paginated:      true,
		NeedsJira:      true,
		CollectionName: "events",
		Columns:        ActivityColumns(),
		ColumnsFor:     activityColumnsFor,
		Outputs: []registry.Output{
			{Kind: KindActivity, Version: VersionActivity},
			{
				Kind: jql.KindExplain, Version: jql.VersionExplain,
				When: "--explain is given",
			},
		},
		ExitCodes: []exitcode.Code{
			exitcode.Partial, exitcode.Usage, exitcode.Auth, exitcode.NotFound,
			exitcode.Permission, exitcode.RateLimit, exitcode.Remote,
		},
		Validate:   validateActivity,
		Explain:    explainActivity,
		Stream:     runActivity,
		EmptyFrame: activityEmptyFrame,
	}
}

// validateActivity refuses what cannot be honored before a byte reaches stdout,
// which for a streaming command is every check it has.
func validateActivity(ctx context.Context, inv *registry.Invocation) error {
	// The raw fragment first, so this command answers a bad --jql with the same
	// code every other command that takes one answers with. Ordering the checks
	// by which flag is most likely to be wrong would make the verdict depend on
	// which command a caller happened to use.
	if raw := inv.Flags.String("jql"); raw != "" {
		if err := jql.ValidateFragment(raw); err != nil {
			return err
		}
	}
	for _, k := range inv.Flags.StringSlice(kindFlag) {
		if !isEventKind(k) {
			return errs.Usage("UNKNOWN_EVENT_KIND",
				"%q is not an event kind", k).
				WithDetail("the kinds are %s", strings.Join(EventKinds(), ", ")).
				WithRemedy("pass one of them, or drop --kind for all four")
		}
	}
	if err := validateActivityDates(inv); err != nil {
		return err
	}
	if err := validateBodyChars(inv); err != nil {
		return err
	}
	if err := validateLossyBody(inv); err != nil {
		return err
	}
	if err := resolveActivityWindow(ctx, inv); err != nil {
		return err
	}
	if err := resolveActivityUser(ctx, inv); err != nil {
		return err
	}
	// The same server-side verdict issue list gets. Both send the fragment, so
	// both refuse a query Jira would answer with a confident empty result;
	// getting one of them is worse than getting neither, because a caller would
	// have to know which command checks.
	if err := refuseQueryJiraDoesNotUnderstand(ctx, inv); err != nil {
		return err
	}
	if err := refuseUnknownProject(ctx, inv, activityScope(inv)); err != nil {
		return err
	}
	if err := requirePageSize(inv); err != nil {
		return err
	}
	// Last of the refusals, because it is the only one that costs a request
	// whatever the flags say, and a flag that is wrong should not be paid for.
	if err := refuseSweepTooLarge(ctx, inv); err != nil {
		return err
	}

	// After every refusal, because a warning in front of a rejection is noise
	// in front of the answer. Reading the scope through activityScope means
	// --all-projects reports no scope and so cannot mismatch one, which is the
	// same rule the envelope follows.
	warnScopeMismatch(inv, activityScope(inv), inv.Flags.String("jql"))
	return nil
}

// activityScope is the scope this command's candidate query is built with:
// no project, one, or several.
//
// One expression, read here and in runActivity, so the warning cannot describe
// a scope the query did not use.
//
// --all-projects returns nothing without consulting the session at
// all, which is deliberate: ScopeWatcher records what a command *read*, so
// asking for the project and then discarding it would stamp a project onto the
// envelope of an answer that came from every project on the site. Not asking is
// how the answer reports no scope.
func activityScope(inv *registry.Invocation) []string {
	if inv.Jira == nil || inv.Flags.Bool(allProjectsFlag) {
		return nil
	}
	return inv.Jira.Projects()
}

// activityQuery is the candidate search, read by the sweep, by the count that
// sizes it, and by --explain, so none of the three can describe a query the
// others do not send.
func activityQuery(inv *registry.Invocation) QueryOptions {
	opt := QueryOptions{
		JQL:          inv.Flags.String("jql"),
		UpdatedAfter: resolvedDate(inv, sinceFlag),
	}
	opt.Project, opt.Projects = projectScope(activityScope(inv))
	return opt
}

// activityEnd is one end of the window: the flag that set it, what was typed,
// and the instant it resolved to.
type activityEnd struct {
	flag, value, instant string
}

// needsAccountZone refuses an end only Jira could compute, and reports whether
// any end is a wall clock that has to be read in the account's zone. Every
// refusal comes before the request that reads the zone, so a flag that is
// wrong is not paid for.
func needsAccountZone(ends []activityEnd) (bool, error) {
	zoned := false
	for _, end := range ends {
		switch jql.ClassifyDate(end.value) {
		case jql.DateFunction:
			// Resolving one here means computing it, and computing it means
			// substituting this client's notion of a boundary for Jira's:
			// startOfWeek() carries the server's idea of which day a week
			// starts on. docs/output-contract.md says dates are passed through
			// for that reason, and this command is the one that also has to
			// compare them. So the honest answer is to decline the combination
			// rather than to bound the issues and leave the events unbounded.
			return false, errs.Usage("UNBOUNDABLE_DATE",
				"--%s cannot take a date function on this command", end.flag).
				WithDetail("%s filters events in this process, and computing %s "+
					"here would substitute this client's boundary for Jira's",
					strings.Join([]string{buildinfo.App, "issue", "activity"}, " "),
					strings.TrimSpace(end.value)).
				WithRemedy("use an absolute date like 2026-08-10, or a relative " +
					"offset like -7d")
		case jql.DateAbsolute:
			// An absolute literal is a wall clock, and Jira reads it in the
			// account's zone. Only this form needs the request.
			zoned = true
		case jql.DateRelative, jql.DateInstant, jql.DateInvalid:
			// An offset names an instant, which is the same in every zone, so
			// this form costs no request, and an instant is one already; the
			// query's copy of an instant --since is resolveInstants' to read
			// the zone for, not the filter's. DateInvalid cannot arrive: ParseDate
			// refused it above, and ActivityCutoff reports it rather than
			// guessing.
		}
	}
	return zoned, nil
}

// resolveActivityWindow turns --since, and --until when it is given, into the
// instants the event filter uses, and refuses what it cannot turn into one.
//
// The refusal is the point. --since does two jobs: it goes to the server as
// `updated >=`, which bounds the *issues*, and it bounds each *event* here.
// This command emits events, and an issue updated yesterday holds comments from
// years ago, so a --since that reaches only the first job answers a question
// about issues while claiming to answer one about events. That is what it did
// for four of the seven forms it accepted, at exit 0 and complete="true".
// --until has only the second job, so the same refusals keep it from having
// none.
func resolveActivityWindow(ctx context.Context, inv *registry.Invocation) error {
	ends := []activityEnd{{flag: sinceFlag, value: inv.Flags.String(sinceFlag)}}
	if until := inv.Flags.String(untilFlag); until != "" {
		ends = append(ends, activityEnd{flag: untilFlag, value: until})
	}
	zoned, err := needsAccountZone(ends)
	if err != nil {
		return err
	}
	zone := zoneOnce(ctx, inv)
	var loc *time.Location
	if zoned {
		// Once, however many ends are wall clocks: they are all read in the
		// same account's zone.
		if loc, err = zone(sinceFlag); err != nil {
			return err
		}
	}

	// One reading of the clock for both ends, so a window of two offsets is
	// exactly as wide as the caller wrote it.
	now := time.Now()
	for i := range ends {
		ends[i].instant = ActivityCutoff(ends[i].value, loc, now)
		if ends[i].instant == "" {
			return errs.Usage("UNBOUNDABLE_DATE",
				"--%s cannot be resolved to an instant", ends[i].flag).
				WithDetail("input: %s", strings.TrimSpace(ends[i].value)).
				WithRemedy("use an absolute date like 2026-08-10, or a relative " +
					"offset like -7d")
		}
	}
	inv.SetValue(activitySinceKey, ends[0].instant)
	if len(ends) == 2 {
		// Both are RFC 3339 in UTC to the second, so they order as strings,
		// and a window ending where it starts holds no instant: --until is
		// exclusive.
		since, until := ends[0].instant, ends[1].instant
		if until <= since {
			return errs.Usage("EMPTY_WINDOW",
				"--%s has to be after --%s", untilFlag, sinceFlag).
				WithDetail("--%s resolved to %s and --%s to %s",
					sinceFlag, since, untilFlag, until).
				WithRemedy("--since starts the window and --until ends it, " +
					"before its own instant; check which way round the two go")
		}
		inv.SetValue(activityUntilKey, until)
	}

	// The query carries --since, and an instant there has to become a minute
	// JQL can read. Nothing it moves is reported: the minute only widens the
	// candidate search, and each event is still compared to the instant typed.
	_, err = resolveInstants(inv, activityDateBounds, zone)
	return err
}

// accountLocation reads the timezone Jira evaluates this caller's dates in.
//
// One GET to /myself, and only for the forms that need it. Both deployments
// have been recorded sending a zone, so an account without one is a refusal
// rather than a fallback.
func accountLocation(
	ctx context.Context, inv *registry.Invocation, flag string,
) (*time.Location, error) {
	if inv.Jira == nil {
		return nil, errs.Runtime("NO_SESSION",
			"--%s cannot be resolved without a connection to Jira", flag)
	}
	meta, err := inv.Jira.Metadata(ctx)
	if err != nil {
		return nil, err
	}
	me, err := site.Whoami(ctx, meta.Client, meta.Info)
	if err != nil {
		return nil, err
	}
	return me.Location()
}

func isEventKind(k string) bool {
	return slices.Contains(EventKinds(), k)
}

// activityUserKey is where the resolved --user is left for the body.
const activityUserKey = "issue.activity.user"

// resolveActivityUser turns --user into an identity the feed can match events
// against.
//
// Unlike the filters on `issue list`, this one cannot become a JQL clause: three
// of the four event kinds are matched here, in this process, against what the
// projections returned. So `currentUser` has to become an actual account rather
// than staying a function the server would have evaluated.
func resolveActivityUser(ctx context.Context, inv *registry.Invocation) error {
	value := strings.TrimSpace(inv.Flags.String(userFlag))
	if value == "" {
		return nil
	}
	if inv.Jira == nil {
		return errs.Runtime("NO_SESSION",
			"--%s cannot be resolved without a connection to Jira", userFlag)
	}
	meta, err := inv.Jira.Metadata(ctx)
	if err != nil {
		return err
	}
	if isCurrentUser(value) {
		me, err := site.Whoami(ctx, meta.Client, meta.Info)
		if err != nil {
			return err
		}
		inv.SetValue(activityUserKey, site.User{ID: me.ID, Display: me.Display})
		return nil
	}
	user, err := meta.ResolveUser(ctx, value)
	if err != nil {
		return suggestCurrentUser(err, value)
	}
	inv.SetValue(activityUserKey, user)
	return nil
}

// byUser reports whether an event is this person's.
//
// Matched on the id where both sides have one, and on the display name
// otherwise. Data Center's changelog author carries a username and Cloud's an
// accountId, and both carry a display name, so the fallback is what keeps the
// filter working where the id spellings differ.
func byUser(e Event, want site.User) bool {
	if want.ID != "" && e.Author.ID != "" {
		return strings.EqualFold(want.ID, e.Author.ID)
	}
	return want.Display != "" && strings.EqualFold(want.Display, e.Author.Display)
}

func runActivity(
	ctx context.Context, inv *registry.Invocation, out *render.Stream,
) (registry.StreamResult, error) {
	if inv.Jira == nil {
		return registry.StreamResult{},
			errs.Runtime("NO_SESSION", "issue activity has no connection to Jira")
	}
	conn, info, err := inv.Jira.Connect(ctx)
	if err != nil {
		return registry.StreamResult{}, err
	}
	client := &Client{Transport: conn, Site: info, Body: activityBodyMode(inv, out)}

	pageSize, err := resolvePageSize(inv.Flags.Int("page-size"))
	if err != nil {
		return registry.StreamResult{}, err
	}
	want := activityFilter(inv)

	var (
		events  []Event
		clipped []render.Clip
		read    int
	)
	result, err := client.ListStream(ctx, ListOptions{
		Query:    activityQuery(inv),
		Limit:    registry.Limit{All: true},
		PageSize: pageSize,
		Fields:   want.searchFields(),
		// The three projections this feed is made of, on one request per page.
		WithComments:  want.kinds[EventComment],
		WithWorklogs:  want.kinds[EventWorklog],
		WithChangelog: want.kinds[EventTransition] || want.kinds[EventField],
	}, func(page []Issue, total int) error {
		got, short, err := eventsForPage(ctx, client, page, want)
		if err != nil {
			return err
		}
		clipped = append(clipped, short...)
		events = append(events, got...)
		read += len(page)
		inv.Progress.Update(read, total)
		return nil
	})
	if err != nil {
		return registry.StreamResult{}, err
	}
	// Asked of the candidates, not the events: an issue that came back with
	// nothing on it in the window is still the project answering.
	if err := refuseNoRowsOverUnknownProject(
		ctx, inv, info, activityScope(inv), result,
	); err != nil {
		return registry.StreamResult{}, err
	}

	// Candidates arrive in issue-key order, which says nothing about when
	// anything happened on them, so the newest event can be on the last page.
	// The feed is ordered, and --limit applied, only once every candidate has
	// been read. Sorting each page as it arrived was newest first inside a page
	// and key order between pages, and a limit that stopped the walk early kept
	// whichever events page one held rather than the newest ones.
	sortEvents(events)
	say := warnFor(inv)
	bounded, err := writeRows(inv, out, events,
		func(e Event) *render.Node {
			sayBody(say, e.owner, e.note)
			return e.Node()
		})
	if err != nil {
		return registry.StreamResult{}, err
	}
	switch {
	case !result.Complete:
		// The candidate walk was cut short, and with no token to resume from,
		// saying which bound did it is the whole remedy: a spent budget here
		// is `--max-requests` and the query, never `--limit`. It comes first
		// because an unread candidate can hold an event newer than any written.
		return registry.StreamResult{
			Complete: false, StoppedBy: result.StoppedBy,
		}, nil
	case bounded:
		// Bounded by the caller. There is no resume token: an event feed is
		// merged and sorted from three projections across every candidate,
		// and an offset into the result would not describe a place any request
		// can start from. Every candidate was read before the limit applied,
		// so the total is exact, and it is what a caller needs to choose
		// between raising the limit, narrowing the query, and stopping there.
		return registry.StreamResult{
			Complete: false, StoppedBy: render.StopLimit, Total: len(events),
		}, nil
	case len(clipped) > 0:
		return registry.StreamResult{
			Complete: false, PartialElement: "event", Clipped: clipped,
		}, nil
	}
	return registry.StreamResult{Complete: true}, nil
}

// eventsForPage turns one page of issues into the events the caller asked for,
// topping up the worklogs and the changelog that the projections cut off.
//
// It reports what is still missing after that, one entry for each source of
// each issue. Comments are the one source with no second request here, and
// are reported rather than resolved: `issue comment list` is the command for
// those, so a clipped Cloud thread makes the run incomplete rather than
// costing another round trip per issue.
func eventsForPage(
	ctx context.Context, client *Client, page []Issue, want activityWant,
) ([]Event, []render.Clip, error) {
	var short []render.Clip
	var events []Event
	for _, i := range page {
		if err := topUpIssue(ctx, client, &i); err != nil {
			return nil, nil, err
		}
		short = append(short, want.clips(i)...)
		events = append(events, want.selected(i)...)
	}
	return events, short, nil
}

// clips names the sources of one issue that are short of something the window
// could hold, after the top-ups have run.
//
// Each entry carries the command that reads its source whole, because the
// rows cannot point at it: an issue whose thread was clipped need not have an
// event that passed the filters, and then it is in no row at all. Issue 310
// was that run, and finding the issue the remedy wanted read took a bisect of
// fifteen sweeps.
func (w activityWant) clips(i Issue) []render.Clip {
	var out []render.Clip
	if i.HasThread && !i.ThreadComplete() && !w.opensAfter(i.threadTailFrom()) {
		out = append(out, render.Clip{
			Issue: i.Key, Source: "comments",
			Count: len(i.Thread), Total: i.ThreadTotal,
			Read: "jr issue comment list " + i.Key + " --limit all",
		})
	}
	if i.HasWork && !i.WorkComplete() {
		out = append(out, render.Clip{
			Issue: i.Key, Source: "worklogs",
			Count: len(i.Work), Total: i.WorkTotal,
			Read: "jr issue worklog list " + i.Key + " --limit all",
		})
	}
	if i.HasChanges && !i.ChangesComplete() && !w.opensAfter(i.changesTailFrom()) {
		out = append(out, render.Clip{
			Issue: i.Key, Source: "changelog",
			Count: i.ChangeSaves, Total: i.ChangeTotal,
			Read: "jr issue history " + i.Key + " --limit all",
		})
	}
	return out
}

// opensAfter reports whether the window opens after the instant given, which
// is the oldest entry of a page known to be the tail of its source.
//
// When it does, the page holds every entry the window can: what the server
// left out of a tail is no newer than the oldest entry in it, and that one is
// already too old. Reporting such a source as clipped made a run exit 3 over
// comments the event filter would have dropped had they arrived (issue 310).
//
// The comparison is strict. Instants here are whole seconds, so an entry left
// out can share the oldest held one's second, and a window opening on that
// second can be missing it. An empty instant is a page that is not a known
// tail, and no window excuses that; nor does a feed with no opening bound.
func (w activityWant) opensAfter(oldest string) bool {
	return w.since != "" && oldest != "" && oldest < w.since
}

// threadTailFrom is when the oldest comment held was written, where the
// comments held are known to be the newest of the thread, and empty otherwise.
//
// Known, not assumed: Cloud's projection says where in the thread it starts,
// so twenty comments starting at 5 of 25 are the tail and twenty starting at 0
// are not. Without a count, or starting at zero, what is missing could be
// newer than everything here.
func (i Issue) threadTailFrom() string {
	if i.ThreadStartAt == 0 || !exhausted(i.ThreadStartAt+len(i.Thread), i.ThreadTotal) {
		return ""
	}
	at := make([]string, len(i.Thread))
	for k, c := range i.Thread {
		at[k] = c.Created
	}
	return oldestOf(at)
}

// changesTailFrom is the same for the changelog, whose tail is established by
// topUpChanges: it asks the paged route for the last page, and records that it
// got it.
func (i Issue) changesTailFrom() string {
	if !i.changesTail {
		return ""
	}
	at := make([]string, len(i.Changes))
	for k, c := range i.Changes {
		at[k] = c.Created
	}
	return oldestOf(at)
}

// oldestOf is the earliest of a page's instants, or empty when the page is
// empty or holds an entry with no instant: such an entry cannot be placed, so
// the page cannot be said to start anywhere.
func oldestOf(at []string) string {
	if len(at) == 0 || slices.Contains(at, "") {
		return ""
	}
	return slices.Min(at)
}

// selected returns the events of one issue that pass the filters, carrying only
// the parts the caller asked for.
//
// Its own function because eventsForPage is already at the complexity gate's
// limit and the two halves are genuinely separate: that one decides which
// issues were read and whether anything was clipped, this one decides which of
// their events are the answer.
func (w activityWant) selected(i Issue) []Event {
	var out []Event
	for _, e := range eventsFrom(i) {
		if !w.accepts(e) {
			continue
		}
		// Cleared after accepts and not before: a filter that read the body
		// would otherwise see one already emptied. None does today, and the
		// ordering is what stops that becoming a silent change the first time
		// one does.
		if w.noBody {
			e.Body, e.BodyFormat, e.note = "", "", bodyNote{}
		}
		if w.bodyChars > 0 {
			e = e.boundBody(w.bodyChars)
		}
		out = append(out, e)
	}
	return out
}

// topUpIssue refetches whatever one issue's projections cut off and has a
// second route. Each source reports its own shortness afterwards, through
// ChangesComplete and WorkComplete.
func topUpIssue(ctx context.Context, client *Client, i *Issue) error {
	if err := topUpChanges(ctx, client, i); err != nil {
		return err
	}
	return topUpWorklogs(ctx, client, i)
}

// topUpChanges refetches an issue's changelog when the projection cut it off.
//
// Cloud bounds the changelog it inlines in a search at forty saves, newest
// first, and says how many it holds. Its paged /issue/{key}/changelog serves
// up to a hundred, so an issue with up to a hundred saves is read whole in one
// further request, and an issue under the bound costs nothing: the projection
// has already answered for it. ListHistory carries the deployment split, and
// Data Center, which does not clip, never gets here unless its projection
// carried no count.
//
// The paged route is oldest first, so above a hundred saves this asks for the
// newest page rather than the first one. Asking from zero would trade the
// forty newest saves the projection held for the hundred oldest, which for a
// feed about recent work is the wrong hundred. Whatever is still missing stays
// visible: ChangeSaves and ChangeTotal are set from the answer, so
// ChangesComplete reports the issue short, and the run says so, rather than
// paging an issue's whole history on every poll.
func topUpChanges(ctx context.Context, client *Client, i *Issue) error {
	if !i.HasChanges || i.ChangesComplete() {
		return nil
	}
	start := 0
	if i.ChangeTotal != nil && *i.ChangeTotal > MaxPageSize {
		start = *i.ChangeTotal - MaxPageSize
	}
	topped, err := client.ListHistory(ctx, i.Key, start, MaxPageSize)
	if err != nil {
		return err
	}
	i.Changes, i.ChangeSaves, i.ChangeTotal = topped.Changes, topped.Saves, topped.Total
	// The paged route is oldest first, so a page that started past zero and
	// ran to the server's own count is the newest of the changelog.
	i.changesTail = start > 0 && exhausted(start+topped.Saves, topped.Total)
	return nil
}

// topUpWorklogs refetches an issue's worklogs when the projection cut them off.
// Whether they are still short afterwards is WorkComplete's to say, from the
// count the refetch carried.
//
// Both deployments inline the *oldest* twenty, which for a feed about what
// happened lately is precisely the wrong twenty. This is one request per issue
// that has more than twenty, and none at all for the rest: the projection has
// already answered for them.
func topUpWorklogs(ctx context.Context, client *Client, i *Issue) error {
	if !i.HasWork || i.WorkComplete() {
		return nil
	}
	topped, err := client.ListWorklogs(ctx, i.Key, 0, MaxPageSize)
	if err != nil {
		return err
	}
	// Still short unless the server said how many there are and this has them
	// all. A server that reported no count has not said the feed is whole, and
	// a feed that quietly drops entries is the one thing this command must not
	// produce.
	i.Work, i.WorkTotal = topped.Worklogs, topped.Total
	return nil
}

// activityWant is what the caller asked to see.
type activityWant struct {
	kinds map[string]bool
	user  site.User
	since string
	// until is exclusive where since is inclusive, so two windows that meet at
	// an instant share no event and miss none. Empty means now.
	until string
	// noBody drops the text of a comment or a worklog note, keeping the event.
	//
	// The event is the answer to "what did I touch"; the body is the answer to
	// a question the caller did not ask and pays for by the character. It is
	// dropped at the point the events are built rather than at the point they
	// are rendered, so no format carries it and `--format json` cannot
	// reintroduce what TSV was asked to leave out.
	noBody bool
	// bodyChars cuts a body to its first N characters, zero meaning whole. It
	// is applied where noBody is and for the same reason.
	bodyChars int
	// fields is the shared --changed-field / --not-changed-field filter, the
	// same one issue history uses, so the two commands cannot disagree about
	// what a field name matches. Nil when neither flag was given.
	fields *historyFilter
}

// accepts reports whether one event passes the filters.
//
// The `since` bound is applied to the *event* and not only to the issue: an
// issue updated yesterday can hold a comment from last year, and a feed that
// reported it because its issue matched would be answering a question about
// issues while claiming to answer one about events.
func (w activityWant) accepts(e Event) bool {
	if !w.kinds[e.Kind] {
		return false
	}
	if w.since != "" && e.At < w.since {
		return false
	}
	if w.until != "" && e.At >= w.until {
		return false
	}
	// Before the user check, because a field the caller excluded is not
	// theirs to attribute either: --not-changed-field Rank means the Rank
	// rows are gone whoever moved them.
	if w.fields.active() && !w.fields.keepField(e.Field, "") {
		return false
	}
	if w.user.ID == "" && w.user.Display == "" {
		return true
	}
	return byUser(e, w.user)
}

// searchFields is the field set each candidate is fetched with: the default
// set, and `creator` when a created event was asked for.
//
// Only then, because the default set is what every other read sends and the
// recordings replay it byte for byte. `reporter` is in it already and is not
// the same fact: see the command's description.
func (w activityWant) searchFields() []string {
	fields := DefaultFields()
	if w.kinds[EventCreated] {
		fields = append(fields, creatorField)
	}
	return fields
}

// creatorField is the field that names who made an issue.
const creatorField = "creator"

// activityFilter reads the flags into the filter the body applies.
func activityFilter(inv *registry.Invocation) activityWant {
	kinds := map[string]bool{}
	asked := inv.Flags.StringSlice(kindFlag)
	if len(asked) == 0 {
		asked = EventKinds()
	}
	for _, k := range asked {
		kinds[k] = true
	}
	user, _ := inv.Value(activityUserKey).(site.User)
	since, _ := inv.Value(activitySinceKey).(string)
	until, _ := inv.Value(activityUntilKey).(string)
	return activityWant{
		kinds: kinds, user: user, since: since, until: until,
		noBody:    inv.Flags.Bool(noBodyFlag),
		bodyChars: inv.Flags.Int(bodyCharsFlag),
		fields:    newHistoryFilter(inv),
	}
}

// validateActivityDates parses --since and --until, so a malformed one is
// refused before either is resolved against the account's clock.
func validateActivityDates(inv *registry.Invocation) error {
	if _, err := jql.ParseDate(inv.Flags.String(sinceFlag)); err != nil {
		return err
	}
	if until := inv.Flags.String(untilFlag); until != "" {
		if _, err := jql.ParseDate(until); err != nil {
			return err
		}
	}
	return nil
}

// activitySinceKey is where the resolved --since instant is left for the body.
const activitySinceKey = "issue.activity.since"

// activityUntilKey is where the resolved --until instant is left, when there is
// one.
const activityUntilKey = "issue.activity.until"

// activityEmptyFrame names the bounds an empty feed was computed over.
//
// Both notes report a *resolved* value rather than the flag that produced it,
// which is the whole reason they are worth a line. A bare `--since 2026-09-02`
// is read in the Jira account's timezone, not the caller's, and that costs a
// request to learn and is the boundary somebody most reasonably assumes is
// their own; the instant it became is on no envelope in any format.
// `--user currentUser` resolves to an account id that nothing else echoes back.
//
// --kind is deliberately absent. The caller typed it, it is still on their
// command line, and repeating input at somebody cannot tell them anything they
// did not already know. What earns a note here is a bound this command chose.
func activityEmptyFrame(inv *registry.Invocation) []string {
	want := activityFilter(inv)
	var notes []string
	if want.since != "" {
		notes = append(notes, "since="+want.since)
	}
	if want.until != "" {
		notes = append(notes, "until="+want.until)
	}
	if want.user.ID != "" {
		notes = append(notes, "user="+want.user.ID)
	}
	return notes
}

// ActivityCutoff turns --since or --until into the instant an event is compared
// against.
//
// Exported for the test that holds it to the set `jql.ParseDate` accepts,
// because getting this wrong shows up as a feed that is quietly too wide or too
// narrow rather than as a failure. It was wrong for exactly that reason: this
// carried its own list of two layouts against the four `jql` accepts, and the
// two it could not read resolved to "no bound at all".
//
// `jql.ParseDate` settles whether the input is *valid* and what the query
// should carry; this settles what the client-side filter compares to, which is
// a separate job because three of the four kinds are filtered here rather than
// by the server. Both now read the same enumeration, so a form cannot be
// accepted in one and unresolvable in the other.
//
// loc is the timezone on the Jira account's profile. An absolute literal is a
// wall clock and Jira reads it in that zone, so reading it here in UTC is wrong
// by the offset: five hours of over-reporting on America/Chicago, and nine
// hours of silently dropped events on Asia/Tokyo.
//
// An empty return means the input names no instant this process can compute,
// which is a refusal at the caller and never an unbounded filter.
func ActivityCutoff(input string, loc *time.Location, now time.Time) string {
	t, ok := jql.ResolveDate(input, loc, now)
	if !ok {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
