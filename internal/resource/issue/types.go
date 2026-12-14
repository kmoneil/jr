// Package issue is the issue resource.
//
// It knows nothing about any other resource, and nothing outside cmd, mcp,
// workflow, and internal/commands may import it, which is what keeps it
// independently compilable and what makes compile-out work.
package issue

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/kmoneil/jr/internal/adf"
	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
)

// Kinds and schema versions this resource emits. Bump a version in the same
// commit that changes the corresponding golden file.
const (
	KindList = "issue.list"
	// v11 adds `lossy` to the description and to a comment's body, written
	// when --lossy-body dropped a mark from it (issue 315).
	VersionList = 11
	KindGet     = "issue.get"
	// v13 adds `lossy`, as issue.list v11 does.
	VersionGet = 13
)

// Body formats a description can arrive in.
//
// The attribute is always present and always accurate. A caller that wants to
// render the text has to know which it got, and guessing — or converting
// silently — is how markup ends up mangled with nothing to indicate it.
const (
	// BodyWiki is Data Center's wiki markup, carried through unchanged.
	BodyWiki = "wiki"
	// BodyADF is Cloud's Atlassian Document Format, exactly as Jira sent it.
	// --raw-body produces it for every body. Without the flag it is what a
	// body markdown cannot hold comes back as, beside the BODY_KEPT_AS_ADF
	// warning, wherever the output has a format attribute to say so.
	BodyADF = "adf"
	// BodyMarkdown is a Cloud document converted by internal/adf. The
	// conversion is lossless or it fails, so a body reported as markdown holds
	// everything the document did, unless it also says lossy="true", which
	// only a caller who passed --lossy-body ever sees.
	BodyMarkdown = "markdown"
)

// lossyAttr is the attribute a body carries when --lossy-body dropped a mark
// from it. Absent means the markdown holds everything the document did, so a
// caller about to write the body back can tell a copy from a reading.
const lossyAttr = "lossy"

// bodyNote is what a command says on stderr about one body, when it writes the
// record carrying it. The zero value says nothing.
type bodyNote struct {
	// kept is why the body is the document rather than markdown.
	kept *errs.Error
	// dropped is what --lossy-body left out of the markdown.
	dropped adf.Dropped
}

// lossy is the value of the body's lossy attribute: "true" when a mark was
// dropped, and empty, which writes no attribute, when none was.
func (n bodyNote) lossy() string {
	if n.dropped.Any() {
		return "true"
	}
	return ""
}

// lossyField declares lossyAttr on a body's schema.
func lossyField() render.Field {
	return render.Field{Name: lossyAttr, Type: render.TypeBool, Optional: true}
}

// BodyMode says how a Cloud body is reported.
//
// The zero value converts or refuses, because a body with nothing beside it
// to say which format it is in has to be markdown or nothing. A read sets
// ModeFallback wherever a format attribute travels with the body, which is
// every read except a TSV collection. Asking for the document itself is the
// deliberate act.
type BodyMode int

// Body modes.
const (
	// ModeMarkdown converts an ADF document to markdown, or fails naming the
	// construct that stopped it.
	//
	// It is for a body nothing beside it can describe: a TSV column holds
	// only text, so a document in it could not be told from markdown.
	ModeMarkdown BodyMode = iota
	// ModeRaw emits the document exactly as Jira sent it.
	ModeRaw
	// ModeFallback converts, and reports the document exactly as Jira sent
	// it where markdown cannot hold it, recording why so the command can say
	// so when it writes the record.
	//
	// Issue 305: a coloured heading from an issue template refused the whole
	// of `issue get`, summary, status and precondition included, for a value
	// the tool held exactly and could have reported. The document is not an
	// approximation, and the format attribute says which one came back.
	//
	// Only a refusal of the conversion falls back. A document this tool cannot
	// parse at all is MALFORMED_ADF still, because it may not be a document.
	ModeFallback
	// ModeBounded converts or refuses, like ModeMarkdown, and is set by
	// --body-chars: a cut document is not a document, so a body that cannot be
	// markdown cannot be bounded either. It differs only in what the refusal
	// tells the caller to do.
	ModeBounded
	// ModeEcho converts, and reports the document itself rather than failing.
	//
	// The constants above are the modes. modeLossy below is not one of them.
	//
	// Only a write's echo uses it, and only because the write already
	// happened. `issue comment add --body-format adf` with a document holding
	// a coloured span created the comment and then exited 2 rendering it, and
	// a caller told their comment failed adds it again. Reporting the exact
	// document is not an approximation — the format attribute says which one
	// came back — and it is the only answer that does not invent a second
	// comment.
	ModeEcho
)

// modeLossy is set beside a mode by --lossy-body, and is not a mode of its own.
//
// It changes what a conversion may drop: the marks markdown has no spelling
// for, which issue 315 asked to trade for a body that can be read without
// walking a document. What happens to a body that still cannot be markdown
// after that is the mode's to decide, exactly as it is without the flag, so a
// TSV column still refuses one and a bound still cannot cut one. That is why
// this is a bit beside the mode rather than three more modes.
const modeLossy BodyMode = 1 << 8

// lossy reports whether --lossy-body asked for marks to be dropped.
func (m BodyMode) lossy() bool { return m&modeLossy != 0 }

// base is the mode without modeLossy, which is what every comparison against
// the constants above has to read.
func (m BodyMode) base() BodyMode { return m &^ modeLossy }

// as is base swapped for another mode, keeping modeLossy as it was.
func (m BodyMode) as(base BodyMode) BodyMode { return base | m&modeLossy }

// Issue is one issue, in the shape this tool reports rather than the shape
// Jira returns.
type Issue struct {
	Key      string
	ID       string
	Summary  string
	Status   Status
	Assignee User
	Reporter User
	Priority string
	Type     string
	Project  string
	Created  string
	Updated  string
	Labels   []string

	// The fields below are populated by `issue get` and left empty by
	// `issue list`, which does not request them. The node shape is the same
	// either way, so a caller parses a listed issue and a fetched one
	// identically.
	Description string
	// BodyFormat names the markup Description is in: wiki, markdown, or adf.
	BodyFormat string
	// descriptionNote is why Description is the document rather than
	// markdown, or what --lossy-body dropped from it, and says nothing when
	// neither happened. Unexported because it is said on stderr when the
	// record is written; only its lossy attribute is in the record.
	descriptionNote bodyNote
	Resolution      string
	Parent          string
	Components      []string
	FixVersions     []string
	// Extra holds fields the caller asked for with --field that this package
	// has no native shape for. They are carried through rather than dropped:
	// a field that was fetched and then discarded is a flag that did nothing.
	Extra []ExtraField

	// Thread is the comment thread, set only by --with-comments and nil
	// otherwise. HasThread is what distinguishes "not asked for" from "asked
	// for and empty", which a nil slice cannot: an issue nobody has commented
	// on is a fact, and it is not the same fact as a listing that did not
	// fetch comments at all.
	Thread    []Comment
	HasThread bool
	// ThreadTotal is the server's count of the whole thread and ThreadStartAt
	// the offset of the first comment returned.
	//
	// Both are needed because the deployments inline different parts of the
	// thread. Data Center returns all of it from the oldest; Cloud caps at 20
	// and returns the *newest* 20, so a 25-comment issue arrives as comments 6
	// to 25 with ThreadStartAt 5. A count and a completeness flag together
	// cannot say which end you are holding — measured 2026-08-12 against both.
	//
	// ThreadTotal is nil when the projection carried no count, which is not the
	// same as a thread of length zero: nil means this tool does not know how
	// long the thread is, and there is no second request to ask with. See
	// exhausted in client.go.
	ThreadTotal   *int
	ThreadStartAt int

	// Work is the worklog projection and Changes the changelog, populated the
	// same way and on the same terms as Thread. Both deployments cap the
	// worklog projection at 20 and return the *oldest* 20, so WorkTotal is the
	// number that decides whether the recent work is even in here. It is nil on
	// the same terms as ThreadTotal, and for the same reason.
	Work      []Worklog
	HasWork   bool
	WorkTotal *int
	// Changes is the changelog projection. It arrives in opposite orders on the
	// two deployments and is sorted by whoever consumes it.
	//
	// **Cloud clips it at forty and says so; nothing here used to listen.** The
	// projection is a paged bean, and the recorded Cloud conversation in
	// testdata/activity-recorded.cloud.json carried
	// `startAt=0 maxResults=40 total=58 histories=40` when it was made on
	// 2026-08-12, and `total=85` since its re-recording on 2026-11-06: the rest
	// of that issue's saves are not in the response. This field said the opposite in
	// a comment for as long as the recording sat beside it, `attachChanges` threw
	// the count away, and `issue activity` therefore dropped the oldest saves of
	// any Cloud issue with more than forty and reported `complete="true"` at exit
	// 0. Data Center reports `maxResults` mirroring the count, so its number says
	// nothing about a bound and everything it sent is everything it has, which is
	// the same shape `issue history` measured there. The two feeds that read
	// this projection top a clipped one up through topUpChanges.
	//
	// ChangeSaves is what the projection sent and ChangeTotal what the server
	// says it holds. Both count *saves*, not the flattened rows in Changes: one
	// save that moved three fields is one entry and three rows, so comparing
	// len(Changes) against the total would call a clipped changelog complete.
	// ChangeTotal is nil on the same terms as ThreadTotal, and for the same
	// reason.
	Changes     []Change
	HasChanges  bool
	ChangeSaves int
	ChangeTotal *int
	// changesTail is set when Changes is known to hold the newest saves of a
	// longer changelog, which only a top-up that asked for the last page can
	// establish. `issue activity` reads it to tell a changelog missing saves
	// older than its window from one that may be missing saves inside it.
	changesTail bool

	// URL is where a person opens this issue, set by --url and empty
	// otherwise.
	//
	// It is not a field Jira sends. Jira's `self` is the REST endpoint, which
	// is the wrong link for a human: it returns JSON. This is built from the
	// deployment's own baseUrl, so it is one string per row that nobody asked
	// for unless they did.
	URL string
	// Age is how long ago the issue was last updated, in words, and is set
	// only when --age asked for it. Like URL it is not a field Jira sends: it
	// is derived here, from `updated` and the clock, and it never replaces the
	// timestamp it is derived from.
	Age string

	// Precondition is the opaque token a caller passes to `--if-unchanged`,
	// set by `issue get` and empty on a listed row. See precondition.go for
	// why a row does not carry one.
	Precondition string

	// updatedRaw is Jira's own `updated`, kept exactly as it arrived.
	//
	// Updated above is normalized to the second, which is what this tool
	// publishes and all a reader needs. A precondition needs the millisecond
	// the server actually recorded, so the raw value is carried here rather
	// than the published one being widened — widening it would move every
	// timestamp in every golden to answer a question only one command asks.
	// Unexported because it is an input to EncodePrecondition and not a field
	// of the output contract.
	updatedRaw string

	// sortValue is this row's value for the field a sorted walk is ordered
	// by, read only off the last row written, for the truncation warning.
	// Unexported for the reason updatedRaw is: the field is fetched to be
	// reported once, in the warning, and is not an element of the row.
	sortValue string

	// creator is who made the issue, which is not always its reporter. It is
	// asked for only by `issue activity`, which attributes a created event to
	// it, and is unexported because no kind renders it: adding it to the row
	// would be an element nobody asked for on every issue.list and issue.get.
	creator User
}

// ExtraField is one field requested by id and reduced to a scalar.
type ExtraField struct {
	ID string
	// Name is the field's name in the site's catalogue, empty when the
	// catalogue was not consulted.
	//
	// It is the *catalogue's* name and not the one the caller typed, which is
	// what makes it safe to emit: `--field 'Story Points'` and
	// `--field customfield_10042` resolve to one id and render identical
	// bytes. Echoing the typed spelling would make the output depend on which
	// synonym was used, which is the thing ExtraColumns refuses to do.
	Name string
	// Set says the issue has a value for this field.
	//
	// Four different payloads reduce to an empty cell and a caller cannot tell
	// them apart from the value alone: the key absent from `fields` entirely,
	// an explicit null, an empty string, and an empty array. Reporting an
	// empty element and leaving the caller to guess whether that is a value, a
	// blank, or a broken response is the defect this exists for.
	Set   bool
	Value string
	// sprints is set when the value was Data Center's sprint field: an array
	// of Greenhopper toString dumps. It is unexported because it exists to
	// give Node something to render structurally, and Value carries the same
	// sprints flattened for anything that wants one cell.
	sprints []sprintRef
	// instant is set when the catalogue types the field `datetime`. Value is
	// then RFC 3339 in UTC, and the element says so, so a zone moves it.
	instant bool
}

// Status is an issue's workflow state, plus the category the state belongs to.
//
// The category matters more than the name for anything automated: a project can
// rename "In Progress" to anything, but the category stays one of three values.
type Status struct {
	Name     string
	Category string
}

// User is whoever an issue is assigned to or reported by.
//
// ID is an accountId on Cloud and a username on Data Center. The two are not
// interchangeable, which is why the field is named for what it is rather than
// for either one.
type User struct {
	ID      string
	Display string
}

// Status categories, normalized. Jira's own keys are "new", "indeterminate",
// and "done", which are not words anyone would guess.
const (
	CategoryToDo       = "to-do"
	CategoryInProgress = "in-progress"
	CategoryDone       = "done"
	CategoryUnknown    = "unknown"
)

// rawIssue is the JSON Jira returns. It is separate from Issue so that a change
// in Jira's shape is one struct to adjust rather than a change to the output
// contract.
type rawIssue struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
		Status  struct {
			Name           string `json:"name"`
			StatusCategory struct {
				Key  string `json:"key"`
				Name string `json:"name"`
			} `json:"statusCategory"`
		} `json:"status"`
		Assignee *rawUser `json:"assignee"`
		Reporter *rawUser `json:"reporter"`
		// Creator is asked for only by `issue activity`, and is not
		// rendered: see Issue.creator.
		Creator  *rawUser `json:"creator"`
		Priority *struct {
			Name string `json:"name"`
		} `json:"priority"`
		IssueType *struct {
			Name string `json:"name"`
		} `json:"issuetype"`
		Project *struct {
			Key string `json:"key"`
		} `json:"project"`
		Created     string          `json:"created"`
		Updated     string          `json:"updated"`
		Labels      []string        `json:"labels"`
		Description json.RawMessage `json:"description"`
		Resolution  *struct {
			Name string `json:"name"`
		} `json:"resolution"`
		Parent *struct {
			Key string `json:"key"`
		} `json:"parent"`
		Components []struct {
			Name string `json:"name"`
		} `json:"components"`
		FixVersions []struct {
			Name string `json:"name"`
		} `json:"fixVersions"`
	} `json:"fields"`
}

// rawUser covers both deployments: Cloud identifies a user by accountId, Data
// Center by name.
type rawUser struct {
	AccountID   string `json:"accountId"`
	Name        string `json:"name"`
	Key         string `json:"key"`
	DisplayName string `json:"displayName"`
}

func (u *rawUser) convert() User {
	if u == nil {
		return User{}
	}
	id := u.AccountID
	if id == "" {
		id = u.Name
	}
	if id == "" {
		id = u.Key
	}
	return User{ID: id, Display: u.DisplayName}
}

// normalizeTime converts a timestamp Jira served to RFC 3339 in UTC, or
// refuses it: see site.NormalizeTime, which the sprint resource shares.
func normalizeTime(field, value string) (string, error) {
	return site.NormalizeTime(field, value)
}

// normalizeCategory maps Jira's status category key onto a stable name.
func normalizeCategory(key, name string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "new", "undefined":
		return CategoryToDo
	case "indeterminate":
		return CategoryInProgress
	case "done":
		return CategoryDone
	}
	// Some Data Center versions omit the key and send only a name.
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "to do", "new":
		return CategoryToDo
	case "in progress":
		return CategoryInProgress
	case "done", "complete":
		return CategoryDone
	}
	return CategoryUnknown
}

func (r rawIssue) convert(mode BodyMode) (Issue, error) {
	created, err := normalizeTime("created", r.Fields.Created)
	if err != nil {
		return Issue{}, err
	}
	updated, err := normalizeTime("updated", r.Fields.Updated)
	if err != nil {
		return Issue{}, err
	}

	out := Issue{
		Key:     r.Key,
		ID:      r.ID,
		Summary: r.Fields.Summary,
		Status: Status{
			Name: r.Fields.Status.Name,
			Category: normalizeCategory(
				r.Fields.Status.StatusCategory.Key,
				r.Fields.Status.StatusCategory.Name,
			),
		},
		Assignee:   r.Fields.Assignee.convert(),
		Reporter:   r.Fields.Reporter.convert(),
		creator:    r.Fields.Creator.convert(),
		Created:    created,
		Updated:    updated,
		updatedRaw: r.Fields.Updated,
		Labels:     r.Fields.Labels,
	}
	if r.Fields.Priority != nil {
		out.Priority = r.Fields.Priority.Name
	}
	if r.Fields.IssueType != nil {
		out.Type = r.Fields.IssueType.Name
	}
	if r.Fields.Project != nil {
		out.Project = r.Fields.Project.Key
	}
	if r.Fields.Resolution != nil {
		out.Resolution = r.Fields.Resolution.Name
	}
	if r.Fields.Parent != nil {
		out.Parent = r.Fields.Parent.Key
	}
	for _, c := range r.Fields.Components {
		out.Components = append(out.Components, c.Name)
	}
	for _, v := range r.Fields.FixVersions {
		out.FixVersions = append(out.FixVersions, v.Name)
	}
	out.Description, out.BodyFormat, out.descriptionNote, err = decodeDescription(
		r.Fields.Description, mode)
	if err != nil {
		return Issue{}, err
	}
	return out, nil
}

// decodeDescription reads a description, which is a different type on each
// deployment.
//
// Data Center sends a string of wiki markup, which is carried through
// unchanged: it is markup this tool does not read and has nothing to convert
// it to. Cloud sends an Atlassian Document Format document, which becomes
// markdown unless the caller asked for the document itself.
//
// The format attribute names what the caller got either way, so nothing has to
// be guessed from the shape of the text. note says why a Cloud body came back
// as the document under ModeFallback or ModeEcho, or what modeLossy dropped
// from one that came back as markdown, and nothing for every other body.
func decodeDescription(
	raw json.RawMessage, mode BodyMode,
) (text, format string, note bodyNote, err error) {
	lossy := mode.lossy()
	mode = mode.base()
	trimmed := strings.TrimSpace(string(raw))
	switch {
	case trimmed == "" || trimmed == "null":
		return "", "", bodyNote{}, nil
	case trimmed[0] == '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			// Unreachable through a decoded issue, because encoding/json
			// validates a RawMessage as part of its parent. It is here because
			// "cannot happen" is a claim, and returning the undecoded bytes as
			// if they were the markup would make a broken body look like a
			// body with quotes in it.
			return "", "", bodyNote{}, errs.Remote("MALFORMED_BODY",
				"Jira returned a body this tool cannot read").
				Wrap(err)
		}
		return s, BodyWiki, bodyNote{}, nil
	case mode == ModeRaw:
		return trimmed, BodyADF, bodyNote{}, nil
	}

	doc, err := adf.Parse(raw)
	if err != nil {
		if mode == ModeEcho {
			return trimmed, BodyADF, bodyNote{kept: errs.Coerce(err)}, nil
		}
		return "", "", bodyNote{}, errs.Coerce(err).WithRemedy("%s", unreadableRemedy)
	}
	markdown, dropped, err := toMarkdown(doc, lossy)
	if err != nil {
		if mode == ModeEcho || mode == ModeFallback {
			return trimmed, BodyADF, bodyNote{kept: errs.Coerce(err)}, nil
		}
		return "", "", bodyNote{}, refuseBody(mode, err)
	}
	// A document that held nothing but empty paragraphs converts to no text,
	// and no text is no description — the same answer an absent field gives.
	if markdown == "" {
		return "", "", bodyNote{}, nil
	}
	return markdown, BodyMarkdown, bodyNote{dropped: dropped}, nil
}

// unreadableRemedy is the way out of a body adf.Parse refuses. It names the
// two commands that take --raw-body whatever the body is, because the one that
// failed may not: `issue list --field description` reaches here and has no
// such flag, and naming it there sent the caller to `unknown flag`.
var unreadableRemedy = "`" + buildinfo.App + " issue get <key> --raw-body` and `" +
	buildinfo.App + " issue comment list <key> --raw-body` emit a body exactly " +
	"as Jira sent it, unread"

// toMarkdown is the conversion a mode asks for: lossless, or with the marks
// markdown cannot hold dropped when --lossy-body was passed.
func toMarkdown(doc adf.Node, lossy bool) (string, adf.Dropped, error) {
	if lossy {
		return adf.ToLossyMarkdown(doc)
	}
	markdown, err := adf.ToMarkdown(doc)
	return markdown, adf.Dropped{}, err
}

// refuseBody is the conversion's refusal with a remedy for the mode that made
// it a refusal rather than a fallback.
//
// The converter's own remedy cannot know which that was, and the two answers
// differ: under TSV the way out is a format with an attribute to carry the
// document's format, and under --body-chars it is dropping the bound, since
// --raw-body is refused beside it. Neither names --raw-body as the answer,
// because `issue list` reaches here and does not declare it.
func refuseBody(mode BodyMode, err error) error {
	refusal := errs.Coerce(err)
	if refusal.Code != adf.UnrepresentableCode {
		return err
	}
	if mode == ModeBounded {
		return refusal.WithRemedy("--body-chars cannot cut a document, so drop it; " +
			"a body like this one then comes back whole as the document Jira sent, " +
			`format="adf", under --format xml, json or yaml`)
	}
	return refusal.WithRemedy("a TSV column cannot say which format a body is in; " +
		"--format xml, json or yaml reports a body like this one as the document " +
		`Jira sent, format="adf", and the rest as markdown`)
}

// decodeIssues converts a page of raw issues. extras names the fields the
// caller asked for beyond the default set, want says which projections the
// request asked for, and sortField is the field id a walk is ordered by, empty
// when nothing needs to read it.
func decodeIssues(
	raw []json.RawMessage, extras []string, known map[string]FieldInfo,
	mode BodyMode, want Projections, sortField string,
) ([]Issue, error) {
	out := make([]Issue, 0, len(raw))
	for i, data := range raw {
		var r rawIssue
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, errs.Remote("MALFORMED_ISSUE",
				"Jira returned an issue this tool cannot read").
				WithDetail("issue %d of the page", i+1).
				Wrap(err)
		}
		issue, err := r.convert(mode)
		if err != nil {
			return nil, err
		}
		issue.Extra, err = extraFields(data, extras, known)
		if err != nil {
			return nil, err
		}
		if sortField != "" {
			issue.sortValue = boundaryValue(issue, data, sortField)
		}
		if err := attachProjections(&issue, data, mode, want); err != nil {
			return nil, err
		}
		out = append(out, issue)
	}
	return out, nil
}

// Projections says which of the three subresources a search was asked to
// inline. Each is a field or an expand on the same request, so asking for none
// costs nothing and asking for all three costs no extra round trip.
type Projections struct {
	Comments bool
	// CommentsCounted is ListOptions.ThreadCounted: the thread is read for
	// its count and its bodies are not written anywhere.
	CommentsCounted bool
	Worklogs        bool
	Changelog       bool
}

// attachProjections reads whichever subresources the request asked for.
func attachProjections(
	issue *Issue, data json.RawMessage, mode BodyMode, want Projections,
) error {
	if want.Comments {
		if err := attachThread(issue, data, mode, want.CommentsCounted); err != nil {
			return err
		}
	}
	if want.Worklogs {
		if err := attachWork(issue, data, mode); err != nil {
			return err
		}
	}
	if want.Changelog {
		if err := attachChanges(issue, data); err != nil {
			return err
		}
	}
	return nil
}

// attachWork reads the worklog projection.
//
// Both deployments cap it at 20 and return the oldest 20, measured 2026-08-12,
// so an issue with more work than that has its most recent entries missing here
// and the total is what says so.
func attachWork(issue *Issue, data json.RawMessage, mode BodyMode) error {
	var envelope struct {
		Fields struct {
			Worklog *struct {
				Worklogs []rawWorklog `json:"worklogs"`
				Total    *int         `json:"total"`
			} `json:"worklog"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return errs.Remote("MALFORMED_WORKLOGS",
			"Jira returned worklogs this tool cannot read").
			WithDetail("issue %s", issue.Key).
			Wrap(err)
	}
	p := envelope.Fields.Worklog
	if p == nil {
		return nil
	}
	issue.HasWork = true
	issue.WorkTotal = p.Total
	for _, raw := range p.Worklogs {
		converted, err := raw.convert(mode)
		if err != nil {
			return err
		}
		issue.Work = append(issue.Work, converted)
	}
	return nil
}

// attachChanges reads the changelog an expand returns.
//
// It sits beside `fields` rather than inside it, which is why this decodes a
// different part of the envelope from the other two.
func attachChanges(issue *Issue, data json.RawMessage) error {
	var envelope struct {
		Changelog *struct {
			Histories []rawHistory `json:"histories"`
			Values    []rawHistory `json:"values"`
			Total     *int         `json:"total"`
		} `json:"changelog"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return errs.Remote("MALFORMED_HISTORY",
			"Jira returned a changelog this tool cannot read").
			WithDetail("issue %s", issue.Key).
			Wrap(err)
	}
	if envelope.Changelog == nil {
		return nil
	}
	issue.HasChanges = true
	saves := envelope.Changelog.Histories
	if len(saves) == 0 {
		saves = envelope.Changelog.Values
	}
	issue.ChangeSaves = len(saves)
	issue.ChangeTotal = envelope.Changelog.Total
	for _, save := range saves {
		changes, err := save.flatten()
		if err != nil {
			return err
		}
		issue.Changes = append(issue.Changes, changes...)
	}
	return nil
}

// WorkComplete reports whether every worklog arrived.
//
// A projection that carried no total has not said the worklog is whole, so it
// is not complete. There is no request to make that would settle it here: the
// projection came inside a search response.
func (i Issue) WorkComplete() bool { return exhausted(len(i.Work), i.WorkTotal) }

// ChangesComplete reports whether every save arrived.
//
// It counts saves rather than the rows they flattened into, because the total
// the server sends counts saves: a page of forty entries holding sixty field
// moves is forty against the count, and comparing sixty against it would report
// a clipped changelog as whole.
//
// A projection that carried no count has not said the changelog is whole, so it
// is not complete, on the same terms as WorkComplete. That is not the same as an
// issue nobody has ever edited: an issue with no changelog at all leaves
// HasChanges false and never reaches here.
func (i Issue) ChangesComplete() bool { return exhausted(i.ChangeSaves, i.ChangeTotal) }

// attachThread reads the comment projection a search returns when `comment` is
// among the requested fields.
//
// The issue is decoded a second time for the same reason extraFields does it:
// two struct fields sharing a JSON tag makes encoding/json ignore both, which
// would silently empty every typed field on the issue.
//
// A field the server did not send leaves HasThread false rather than producing
// an empty thread. Asking for comments and being told nothing is a condition
// the caller should be able to see, and it is not the same as an issue nobody
// has commented on.
//
// counted is a thread that is counted and not written, which is what TSV does
// with one. Its bodies are kept as the document wherever markdown cannot hold
// them rather than refused, and nothing is said about them: a refusal or a
// warning about a body that is not in the answer sends somebody looking for
// it (issue 315's TSV listing warned about comments it never printed).
func attachThread(issue *Issue, data json.RawMessage, mode BodyMode, counted bool) error {
	if counted {
		mode = mode.as(ModeFallback)
	}
	var envelope struct {
		Fields struct {
			Comment *struct {
				Comments   []rawComment `json:"comments"`
				Total      *int         `json:"total"`
				StartAt    int          `json:"startAt"`
				MaxResults int          `json:"maxResults"`
			} `json:"comment"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return errs.Remote("MALFORMED_COMMENTS",
			"Jira returned a comment thread this tool cannot read").
			WithDetail("issue %s", issue.Key).
			Wrap(err)
	}
	projection := envelope.Fields.Comment
	if projection == nil {
		return nil
	}

	issue.HasThread = true
	issue.ThreadTotal = projection.Total
	issue.ThreadStartAt = projection.StartAt
	for _, raw := range projection.Comments {
		converted, err := raw.convert(mode)
		if err != nil {
			return err
		}
		if counted {
			converted.note = bodyNote{}
		}
		issue.Thread = append(issue.Thread, converted)
	}
	return nil
}

// ThreadComplete reports whether the whole thread arrived.
//
// It reads the server's own total rather than comparing against a page size:
// exactly as many comments as the cap is a complete thread and not a truncated
// one, and deciding from a full page would report every such issue as partial
// forever. That was settled once for `issue get --with-comments`; the search
// projection reaches the same question by a different route.
//
// An absent total is therefore not complete rather than trivially complete. It
// used to be an int, so a projection with no `total` decoded to zero and every
// thread satisfied `>= 0`: a clipped Cloud thread published complete="true" and
// exit 0, on a row whose whole purpose is to say when it holds part of
// something.
func (i Issue) ThreadComplete() bool {
	return exhausted(len(i.Thread), i.ThreadTotal)
}

// extraFields pulls the requested non-default fields out of the raw payload.
//
// It decodes the issue a second time rather than capturing the field object
// alongside the typed one: two struct fields sharing a JSON tag makes
// encoding/json ignore both, which silently empties every typed field.
//
// A field the server did not return is reported as present-and-empty rather
// than omitted, so a caller can tell "this issue has no value for it" from "I
// asked for something that does not exist" — the latter shows up as empty on
// every row.
//
// A field the catalogue types `datetime` is normalized the way `created` is,
// and refused the way `created` is when it does not parse. Both deployments
// send it as `2026-11-04T13:50:16.000-0500`, in the server's zone with no
// colon in the offset, and passing that through put two spellings of the same
// instant in one row, only one of which --tz moved.
func extraFields(data json.RawMessage, names []string, known map[string]FieldInfo) ([]ExtraField, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var envelope struct {
		Fields map[string]json.RawMessage `json:"fields"`
	}
	// The same bytes already decoded as an issue, so this cannot fail on a
	// payload that reached here. If it does, the requested fields are not
	// readable, and an empty row would say the issue had no value for them.
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, errs.Remote("MALFORMED_ISSUE",
			"Jira returned an issue this tool cannot read").Wrap(err)
	}
	fields := envelope.Fields

	out := make([]ExtraField, 0, len(names))
	for _, name := range names {
		raw := fields[name]
		info := known[name]
		f := ExtraField{ID: name, Name: info.Name, Value: scalarize(raw)}
		if refs, ok := sprintValue(raw); ok {
			f.sprints = refs
			f.Value = joinSprintNames(refs)
		} else if refs, ok := cloudSprints(raw, info); ok {
			f.sprints = refs
			f.Value = joinSprintNames(refs)
		} else if info.Instant {
			value, err := normalizeTime(name, f.Value)
			if err != nil {
				return nil, err
			}
			f.Value, f.instant = value, true
		}
		// A sprint list is a value even though it contributes no text of its
		// own, so it is asked about separately rather than through Value.
		f.Set = f.Value != "" || len(f.sprints) > 0
		out = append(out, f)
	}
	return out, nil
}

// sprintValue reads a field value as Data Center's sprint field, which is an
// array of Java toString dumps and nothing else.
//
// Cloud sends an array of objects for the same field, which does not decode
// into []string. cloudSprints reads that, anchored on the catalogue rather than
// on the value. Neither deployment is special-cased: Data Center's value
// carries its own anchor, and Cloud's is in the catalogue.
func sprintValue(raw json.RawMessage) ([]sprintRef, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, false
	}
	return sprintRefs(values)
}

// joinSprintNames flattens sprints to one cell, the way every other list-valued
// field flattens. A sprint with no name falls back to its id rather than
// contributing an empty entry to a comma-separated list.
func joinSprintNames(refs []sprintRef) string {
	names := make([]string, 0, len(refs))
	for _, r := range refs {
		if r.Name == "" {
			names = append(names, r.ID)
			continue
		}
		names = append(names, r.Name)
	}
	return strings.Join(names, ", ")
}

// scalarize reduces a field value to one cell.
//
// Jira custom fields arrive in several shapes: a bare string or number, a
// {"value": …} for a select, a {"displayName": …} for a user, or an array of
// those for a multi-select. Anything that does not reduce is emitted as compact
// JSON rather than dropped — an unreadable value in the output is still better
// than a silently missing one.
func scalarize(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return strings.TrimSpace(string(raw))
	}
	return scalarizeValue(v, raw)
}

func scalarizeValue(v any, raw json.RawMessage) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, scalarizeValue(item, nil))
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		// The keys Jira uses to name the human-readable side of a structured
		// value, most specific first.
		for _, key := range []string{"value", "name", "displayName", "key"} {
			if inner, ok := t[key].(string); ok && inner != "" {
				return inner
			}
		}
	}
	if len(raw) > 0 {
		return strings.Join(strings.Fields(string(raw)), " ")
	}
	compact, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(compact)
}

// Node renders one issue.
//
// Long text is a child element and short scalars are attributes, so a
// description containing newlines never has to be escaped into an attribute.
func (i Issue) Node() *render.Node {
	n := render.El("issue").
		Attr("key", i.Key).
		Attr("id", i.ID).
		Leaf("summary", i.Summary).
		Child(render.El("status").
			Attr("category", i.Status.Category).
			SetText(i.Status.Name))

	assignee := render.El("assignee").
		Attr("id", i.Assignee.ID).
		Attr("display", i.Assignee.Display)
	n.Child(assignee)

	// The reporter, on the same terms as the assignee. It was asked for on
	// every request from the beginning — it is in DefaultFields — parsed into
	// this struct, and then rendered nowhere at all, so `--reporter ada` could
	// filter on a value no output could show. Found by asking why
	// `--field reporter` did nothing, which it also did.
	n.Child(render.El("reporter").
		Attr("id", i.Reporter.ID).
		Attr("display", i.Reporter.Display))

	n.AttrIf("type", i.Type)
	n.AttrIf("priority", i.Priority)
	n.AttrIf("project", i.Project)
	n.AttrIf("resolution", i.Resolution)
	n.AttrIf("parent", i.Parent)
	// `issue get` always mints one and `issue list` mints one per row when
	// asked, so both kinds declare it and neither requires it. AttrIf rather
	// than a branch on the command: an issue Jira reports no `updated` for
	// gets no token, and absence is how that is said.
	n.AttrIf("precondition", i.Precondition)
	n.LeafIf("created", i.Created)
	n.LeafIf("updated", i.Updated)
	n.LeafIf("url", i.URL)
	n.LeafIf("age", i.Age)

	// Long text is a child element with its markup named, and mixed content
	// goes in a CDATA section so newlines and fenced code survive untouched.
	if i.Description != "" {
		n.Child(render.El("description").
			Attr("format", i.BodyFormat).
			AttrIf(lossyAttr, i.descriptionNote.lossy()).
			SetCDATA(i.Description))
	}

	labels := make([]*render.Node, 0, len(i.Labels))
	for _, l := range i.Labels {
		labels = append(labels, render.El("label").SetText(l))
	}
	n.Child(render.ListEl("labels", "label", labels...))

	if len(i.Components) > 0 {
		n.Child(render.ListEl("components", "component", textNodes("component", i.Components)...))
	}
	if len(i.FixVersions) > 0 {
		n.Child(render.ListEl("fix-versions", "fix-version",
			textNodes("fix-version", i.FixVersions)...))
	}

	// A requested field becomes an element named for its id, so it addresses
	// like any other: `--format json` gives "customfield_10042": "3", and a
	// TSV column path is just the id.
	for _, f := range i.Extra {
		if len(f.sprints) > 0 {
			n.Child(sprintNode(f.ID, f.sprints).AttrIf("name", f.Name))
			continue
		}
		// `set` is written only when false, because the common field has a
		// value and would otherwise pay for an attribute on every row saying
		// so. Its absence means the element's text is the value.
		el := render.El(f.ID).AttrIf("name", f.Name).SetText(f.Value)
		el.Instant = f.instant
		if !f.Set {
			el.Attr("set", "false")
		}
		n.Child(el)
	}

	if i.HasThread {
		n.Child(i.threadNode())
	}
	return n
}

// threadNode is the comment container a row carries under --with-comments.
//
// It is the same element `issue get --with-comments` emits, with one attribute
// that record has no use for: `start-at`. Cloud inlines the *newest* twenty
// comments in a search projection, so a 25-comment issue arrives as comments 6
// to 25, and `count` with `complete` cannot distinguish that from the first
// twenty. The offset is written only when it is non-zero, because on Data
// Center, and on `issue get`, it always is zero and an attribute that is always
// the same value is noise on every row.
//
// `total` is written only when the server reported one. An absent attribute is
// this tool saying it does not know how long the thread is, which is a thing it
// has to be able to say: writing zero beside five comments, or beside
// complete="false", is a worse answer than not answering.
func (i Issue) threadNode() *render.Node {
	items := make([]*render.Node, 0, len(i.Thread))
	for _, c := range i.Thread {
		items = append(items, c.Node())
	}
	n := render.ListEl("comments", "comment", items...)
	if i.ThreadTotal != nil {
		n.Attr("total", strconv.Itoa(*i.ThreadTotal))
	}
	n.Attr(render.CompleteAttr, strconv.FormatBool(i.ThreadComplete()))
	if i.ThreadStartAt > 0 {
		n.Attr("start-at", strconv.Itoa(i.ThreadStartAt))
	}
	return n
}

// textNodes builds a list of text-only elements.
func textNodes(name string, values []string) []*render.Node {
	out := make([]*render.Node, 0, len(values))
	for _, v := range values {
		out = append(out, render.El(name).SetText(v))
	}
	return out
}

// DetailFields is what `issue get` asks Jira for: everything `issue list`
// needs, plus the fields only worth fetching one issue at a time.
func DetailFields() []string {
	return append(DefaultFields(),
		"description", "resolution", "parent", "components", "fixVersions")
}

// nativeFields are the fields this package models itself. A caller naming one
// of these with --field changes nothing, because it is already in the output.
//
// `issuekey` is the one Jira never fills. The catalogue lists it as "Key" on
// both deployments, and on Cloud with `key`, `id` and `issue` among its clause
// names, so `--field key` resolves to it; asked for by id, it still never
// appears in `fields`, because the key is the issue's top-level property, which
// every row already leads with. Left out of this set, it became a column empty
// on every row and an element saying `set="false"` about an issue that plainly
// had a key (issue 274).
var nativeFields = map[string]bool{
	"summary": true, "status": true, "assignee": true, "reporter": true,
	"priority": true, "issuetype": true, "project": true,
	"created": true, "updated": true, "labels": true,
	"description": true, "resolution": true, "parent": true,
	"components": true, "fixversions": true, "fixVersions": true,
	"issuekey": true,
}

// reservedNames are the element and attribute names an issue already uses. A
// requested field cannot take one of them without colliding.
var reservedNames = map[string]bool{
	"key": true, "id": true, "summary": true, "status": true, "assignee": true,
	"reporter": true, "type": true, "priority": true, "project": true,
	"created": true, "updated": true, "labels": true, "description": true,
	"resolution": true, "parent": true, "components": true,
}

// fieldID is what an id may look like once resolved. It is narrow because the
// id becomes an XML element name, and a field whose id is not a valid name
// cannot be rendered at all.
var fieldID = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)

// ResolveFields turns what a caller typed after --field into field ids.
//
// Every value goes through the catalogue, including one that already looks like
// an id: a mistyped customfield_1004 is otherwise sent for Jira to reject with
// a 400 that names nothing, which is the exact row §5.2 exists to fix. The
// catalogue is cached for a day, so this costs one request on a cold cache and
// none after it.
//
// The returned ids are in the order given, so the columns a caller asked for
// appear in the order they asked for them.
func ResolveFields(catalogue *site.Catalogue, requested []string) ([]string, error) {
	out := make([]string, 0, len(requested))
	for _, name := range requested {
		field, err := catalogue.Resolve(name)
		if err != nil {
			return nil, err
		}
		if err := checkRenderable(name, field); err != nil {
			return nil, err
		}
		out = append(out, field.ID)
	}
	return out, nil
}

// subresourceTypes are the schema types whose value is a structure with no
// scalar form, mapped to the command that reads one properly. An empty string
// means there is no such command and the field simply has no column.
//
// `scalarize` reduces a structure by looking for `value`, `name`, `displayName`,
// or `key`, and falls back to the raw JSON when a map holds none of them. Every
// type here holds none of them, so every one of them used to print its whole
// serialized object into a cell: `--field comment` on five issues came to 196 KB
// with the gravatar URLs in it.
var subresourceTypes = map[string]string{
	"comments-page": "jr issue get <key> --with-comments",
	"timetracking":  "",
	"progress":      "",
	"votes":         "",
	"watches":       "",
	// Cloud only; Data Center has no such field. Its value is
	// {"issuerestrictions":{},"shouldDisplay":true}, which was written into
	// the element whole.
	"issuerestriction": "",
}

// neverReturned are fields the catalogue lists that Jira never puts in an
// issue's fields, mapped to where what they name can be read.
//
// thumbnail ("Images") is in GET /field on both deployments, with no schema,
// and was measured absent from every issue on 2026-12-14: on the Cloud
// sandbox it was one of four system ids missing when every one was asked for,
// and on the Data Center rig GET /issue/ENG-4?fields=thumbnail,attachment
// answered no thumbnail key on an issue with an attachment. Rendering it
// wrote set="false" on every issue, a claim that each had no images.
var neverReturned = map[string]string{
	"thumbnail": "jr issue attachment list <key>",
}

// subresourceItems are the array element types with the same problem. An array
// scalarizes each element and joins them, so `labels` (items `string`),
// `components` (items `component`) and `fixVersions` (items `version`) all
// produce something a column can hold. These do not.
var subresourceItems = map[string]string{
	"attachment": "jr issue attachment list <key>",
	"worklog":    "jr issue worklog list <key>",
}

// subresourceIDs are the fields the catalogue cannot distinguish by schema.
//
// `issuelinks` and `subtasks` are both `array` of `issuelinks` and are not the
// same shape: a subtask element carries `key` and scalarizes to `ENG-6, ENG-7`,
// which is a useful column, and a link element carries a nested `type` and
// `outwardIssue` and scalarizes to JSON. Refusing by element type would take
// `--field subtasks` away from every caller who has it working today, so this
// one is named by id, and the reason is here rather than in a card.
var subresourceIDs = map[string]string{
	"issuelinks": "jr issue link list <key>",
}

// checkRenderable refuses a field this tool cannot turn into output.
//
// Two of the three cases are about the id rather than what the caller typed:
// the id is what becomes an element name, so it is the id that has to be a
// legal name and the id that can collide with one an issue already uses. The
// third is about the field's schema, and it is a deny list on purpose. A type
// nobody here has seen goes through `scalarize` like any other and prints
// badly at worst; an allow list missing a type refuses a field that works
// today, on every site whose custom types were not in front of whoever wrote
// the list. The cost of that choice is that an unfamiliar structure still
// reaches the JSON fallback, which is narrowed here and not closed. Closing it
// needs a renderer per subresource.
func checkRenderable(input string, f site.Field) error {
	switch {
	case !fieldID.MatchString(f.ID):
		return errs.Usage("INVALID_FIELD",
			"%q resolves to %q, which cannot be an element name", input, f.ID).
			WithDetail("an id must start with a letter and hold only letters, " +
				"digits, and underscores").
			WithRemedy("this field cannot be rendered; report it")
	case reservedNames[f.ID] && !nativeFields[f.ID]:
		return errs.Usage("INVALID_FIELD",
			"%q collides with a field this tool already reports", f.ID)
	}
	if verb, ok := neverReturned[f.ID]; ok {
		named := f.ID
		if f.Name != "" && !strings.EqualFold(f.Name, f.ID) {
			named += " (" + f.Name + ")"
		}
		return errs.Usage("UNRENDERABLE_FIELD",
			"%s is never returned in an issue's fields, so it has no value to show",
			named).
			WithDetail("the site's catalogue lists it and Jira leaves it out of every "+
				"issue; rendering it would say every issue had none").
			WithRemedy("drop it from --field; an issue's images are its attachments, "+
				"read with `%s`", verb)
	}
	if verb, ok := subresource(f); ok {
		err := errs.Usage("UNRENDERABLE_FIELD",
			"%q is a %s, which has no value a column can hold", input, describe(f))
		if verb == "" {
			return err.WithRemedy("this field has no single value; drop it from --field")
		}
		return err.WithRemedy("read it with `%s` instead", verb)
	}
	return nil
}

// subresource reports whether a field is one of the structures above, and the
// command that reads it.
func subresource(f site.Field) (string, bool) {
	if verb, ok := subresourceIDs[f.ID]; ok {
		return verb, true
	}
	if verb, ok := subresourceTypes[f.Type]; ok {
		return verb, true
	}
	if f.Type == "array" {
		if verb, ok := subresourceItems[f.Items]; ok {
			return verb, true
		}
	}
	return "", false
}

// describe names a field's shape the way the catalogue does, so the refusal
// says what was wrong with the field rather than what was wrong with the flag.
func describe(f site.Field) string {
	if f.Type == "array" && f.Items != "" {
		return "list of " + f.Items + " objects"
	}
	if f.Type == "" {
		return "structure"
	}
	return f.Type + " structure"
}

// ExtraFieldNames returns the resolved ids that are not already reported
// natively, deduplicated and in the order given.
//
// Two spellings of the same field resolve to one id and collapse here, so
// `--field "Story Points" --field customfield_10042` produces one column rather
// than two identical ones.
func ExtraFieldNames(resolved []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(resolved))
	for _, id := range resolved {
		if nativeFields[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// nativeColumns is the TSV column a native field produces when --field names
// one, keyed by the id ResolveFields returns.
//
// It exists because "already in the output" was true of the XML and false of
// TSV, which is the default format. `--field created` resolved, was fetched,
// was rendered as an element, and added no column — so on the format almost
// everybody sees, the flag did nothing at all and said nothing about it. That
// is the third time a --field bug has had this shape, and the invariant written
// after the first two is that a flag either affects the output or does not
// exist.
//
// The five fields ListColumns already projects are deliberately absent: naming
// one is not a no-op, it asks for something already there, and adding a second
// `updated` column would be a stranger answer than doing nothing. Every other
// native field is here, and the paths are the node's own shape rather than the
// field's name — issuetype renders as the `type` attribute, and fixVersions as
// the `fix-versions` list.
var nativeColumns = map[string]render.Column{
	"reporter":    {Header: "reporter", Path: "reporter@display"},
	"priority":    {Header: "priority", Path: "@priority"},
	"issuetype":   {Header: "type", Path: "@type"},
	"project":     {Header: "project", Path: "@project"},
	"created":     {Header: "created", Path: "created"},
	"resolution":  {Header: "resolution", Path: "@resolution"},
	"parent":      {Header: "parent", Path: "@parent"},
	"description": {Header: "description", Path: "description"},
	"labels":      {Header: "labels", Path: "labels"},
	"components":  {Header: "components", Path: "components"},
	"fixversions": {Header: "fix-versions", Path: "fix-versions"},
	"fixVersions": {Header: "fix-versions", Path: "fix-versions"},
}

// ExtraColumns returns the TSV columns for the resolved ids, appended after the
// defaults.
//
// The header is the id rather than the name the caller typed, so the output of
// `--field "Story Points"` is byte-identical to that of
// `--field customfield_10042`. How a request was spelled is not part of the
// contract; what came back is.
//
// Without these, --field would change the XML and leave TSV — the default
// format — looking exactly as it did before, which is the same as doing
// nothing.
func ExtraColumns(resolved []string) []render.Column {
	out := make([]render.Column, 0, len(resolved))
	seen := map[string]bool{}
	for _, id := range resolved {
		if seen[id] {
			continue
		}
		seen[id] = true

		// A native field points at where the node already puts it; anything
		// else is an element named for its own id.
		col, native := nativeColumns[id]
		switch {
		case native:
			out = append(out, col)
		case nativeFields[id]:
			// Already one of the default columns. Asking for it is honoured by
			// it being there, and a second copy would be the surprise.
		default:
			out = append(out, render.Column{Header: id, Path: id})
		}
	}
	return dedupeColumns(out)
}

// dedupeColumns collapses two spellings of one field to a single column.
// `--field fixVersions --field fixversions` resolves to two ids pointing at one
// place in the node, and a caller who names a field twice wants it once.
func dedupeColumns(cols []render.Column) []render.Column {
	out := make([]render.Column, 0, len(cols))
	seen := map[string]bool{}
	for _, c := range cols {
		if seen[c.Header] {
			continue
		}
		seen[c.Header] = true
		out = append(out, c)
	}
	return out
}

// ListColumns is the default TSV column set for `issue list`.
//
// Adding a column here is a major version bump: agents diff output, and a new
// column shifts every field after it.
func ListColumns() []render.Column {
	return []render.Column{
		{Header: "key", Path: "@key"},
		{Header: "status", Path: "status"},
		{Header: "assignee", Path: "assignee@display"},
		{Header: "updated", Path: "updated"},
		{Header: "summary", Path: "summary"},
	}
}
