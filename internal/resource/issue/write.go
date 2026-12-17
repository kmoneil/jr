//go:build write

// The mutating verbs are compiled only into a build that declares the write
// tag. A reader binary does not contain this file, so it cannot change an issue
// even if something asked it to — the guarantee is the linker's, not a runtime
// check that could be bypassed.

package issue

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/idem"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// Kinds the mutating verbs emit.
const (
	KindCreate    = "issue.create"
	VersionCreate = 1
	KindEdit      = "issue.edit"
	VersionEdit   = 3
	KindMove      = "issue.move"
	VersionMove   = 4
)

func init() {
	registry.Register(createCommand())
	registry.Register(editCommand())
	registry.Register(moveCommand())
}

// echoMode is bodyMode for the report a write makes about what it just did.
//
// A caller who asked for the document still gets the document. A caller who
// did not gets markdown where it converts and the document where it does not,
// because the write has already happened and refusing to describe it would
// send them to do it again.
//
// It lives here rather than beside bodyMode in comment.go because only the
// write verbs echo, and a file with no tag compiles into every profile: a
// reader binary carried this function and could never reach it.
func echoMode(mode BodyMode) BodyMode {
	if mode.base() == ModeRaw {
		return ModeRaw
	}
	return ModeEcho
}

// writeExits are the statuses every mutating verb can end with. Blocked is what
// read-only mode and a missing confirmation produce; Conflict is a precondition
// that failed, including a reused idempotency key.
func writeExits() []exitcode.Code {
	return []exitcode.Code{
		// Usage covers a malformed key, a bad duration, and a body
		// --body-format cannot read. Every write verb can produce one.
		exitcode.Usage,
		exitcode.Blocked, exitcode.Auth, exitcode.NotFound, exitcode.Permission,
		exitcode.Conflict, exitcode.RateLimit, exitcode.Remote,
	}
}

// dryRunFlag is declared on every mutating verb rather than added implicitly,
// because the contract test reads the declaration — and a flag that exists only
// at runtime is one `jr schema` cannot describe.
func dryRunFlag() registry.Flag {
	return registry.Flag{
		Name: "dry-run", Type: registry.TypeBool,
		Usage: "print the request that would be sent, and send nothing",
	}
}

func createCommand() *registry.Command {
	return &registry.Command{
		Path:     []string{"issue", "create"},
		ScopedBy: []string{registry.GlobalProject},
		Summary:  "Create an issue",
		Description: strings.TrimSpace(`
Creates one issue in the resolved project.

On Data Center the create is checked against the project's create screen for
--type before anything is sent, --dry-run included: a type the project does not
have is refused with the types it does, and a field the screen does not hold is
refused as FIELD_NOT_ON_SCREEN, since Data Center refuses that create. The
screen is cached for a day and read again from the site before it refuses.
Cloud was measured creating with fields its create screen does not list, so
there the screen, and the type, are Jira's to check.

--idempotency-key makes a retry safe. The key is recorded before the request is
sent, and a second run with the same key returns the original issue instead of
making another one. Without a key nothing is blocked, but an identical create
that succeeded in the last minute produces a warning on stderr — two deliberate
identical issues are a legitimate thing to want.

--dry-run prints the exact request, body included, and sends nothing.

--description is sent as plain text by default. No markup is interpreted:
**bold** reaches Jira as six characters. On Cloud the text is wrapped in the
document structure the API requires, because containing text is exact where
interpreting it is not.

--body-format markdown converts it instead, refusing by name anything the
subset cannot hold rather than approximating it. Coloured text is
{color:#0747a6}text{color}, as Jira's wiki markup writes it, with the colour
as # and six hex digits. --body-format adf takes an Atlassian Document Format
document as JSON and sends it as given. Both are Cloud only: Data Center
stores wiki markup, and there is no converter to it.

--field sets anything the flags above do not name, by field id or by field
name: --field customfield_10140=5 or --field 'Story Points=5'. The value is
typed from the site's own catalogue, so a number field refuses a value that is
not a number, and an unknown field is refused with the near misses rather than
sent. Repeat one id to build an array; nothing is split on commas, because a
comma is a character a value may contain.

A paragraph (multi-line text) custom field and Environment are rich text. On
Cloud their value is read by --body-format exactly as --description is: sent as
text by default, converted from markdown, or taken as a document. Data Center
stores them as text and gets the characters as typed.

--field-json sets a field to a JSON value sent exactly as written, for a field
whose type this tool will not guess at. A schema type of "any" is the common
case, and Epic Link is one: --field-json customfield_11350='"ENG-42"'. A field
a typed flag already owns is refused by name, because two spellings of one
write is a silent last-one-wins.`),
		Example: strings.Join([]string{
			buildinfo.App + " issue create --type Bug --summary 'Retry drops the last error'",
			buildinfo.App + " issue create --type Task --summary Ship --idempotency-key deploy-42",
			buildinfo.App + " issue create --type Bug --summary Probe --dry-run",
			buildinfo.App + " issue create --type Story --summary Retry --field 'Story Points=5'",
		}, "\n"),
		Flags: []registry.Flag{
			{
				Name: "type", Short: "t", Type: registry.TypeString, Required: true,
				Usage: "issue type, by name or id, e.g. Bug",
			},
			{
				Name: "summary", Type: registry.TypeString, Required: true,
				Usage: "the issue summary",
			},
			{
				Name: "description", Type: registry.TypeString,
				Usage: "the issue description, as plain text",
			},
			{
				Name: "priority", Type: registry.TypeString,
				Usage: "priority name, e.g. High",
			},
			{
				Name: "label", Type: registry.TypeString, Repeatable: true,
				Usage: "label to set; repeat for several",
			},
			{
				Name: "assignee", Short: "a", Type: registry.TypeString,
				Usage: "assignee, by display name, email, or id; " +
					"the word unassigned leaves it unset",
			},
			{
				Name: "parent", Type: registry.TypeString,
				Usage: "parent issue key: the epic on Cloud, or the issue a " +
					"subtask belongs to",
			},
			{
				Name: "idempotency-key", Type: registry.TypeString,
				Usage: "make a retry safe: the same key returns the original issue",
			},
			fieldSetFlagDecl(),
			fieldJSONFlagDecl(),
			bodyFormatFlag(),
			dryRunFlag(),
		},
		Mutating:     true,
		NeedsJira:    true,
		RequiresTags: []string{"write"},
		Outputs: []registry.Output{
			{Kind: KindCreate, Version: VersionCreate},
			registry.DryRunOutput(),
		},
		ExitCodes: writeExits(),
		Validate:  validateCreate,
		Run:       runCreate,
	}
}

func validateCreate(ctx context.Context, inv *registry.Invocation) error {
	if err := validateAssignee(ctx, inv, inv.Flags.String("assignee")); err != nil {
		return err
	}
	if key := inv.Flags.String("idempotency-key"); key != "" {
		if err := idem.ValidateKey(key); err != nil {
			return err
		}
	}
	if strings.TrimSpace(inv.Flags.String("summary")) == "" {
		return errs.Usage("EMPTY_SUMMARY", "--summary cannot be blank").
			WithRemedy("an issue with no summary is unfindable; give it one")
	}
	if parent := inv.Flags.String("parent"); parent != "" {
		if _, ok := ParseKey(parent); !ok {
			return errs.Usage("INVALID_KEY", "%q is not an issue key", parent).
				WithDetail("an issue key looks like ENG-123").
				WithRemedy("--parent takes the key of the issue this belongs under")
		}
	}
	// Last, because it is the only check here that can cost a request. An
	// invocation that was going to be refused for a local reason is refused
	// without fetching a catalogue nobody will read.
	return resolveFieldWrites(ctx, inv, "create")
}

// CreateOptions is one `issue create` request, before it becomes JSON.
type CreateOptions struct {
	Project     string
	Type        string
	Summary     string
	Description string
	Priority    string
	Labels      []string
	Assignee    string
	Parent      string
	// Fields is everything --field and --field-json resolved to, keyed by
	// field id and already encoded. It cannot collide with the typed options
	// above: a field one of them owns is refused during validation.
	Fields map[string]any
}

// CreateRequest builds the request without sending it.
//
// It is separate from Create so --dry-run prints the very bytes that would have
// gone out. A dry run that rendered a description of the request instead would
// be a second implementation of it, and the two would drift.
func (c *Client) CreateRequest(opt CreateOptions) (transport.Request, error) {
	fields := map[string]any{
		"project":   map[string]any{"key": opt.Project},
		"issuetype": map[string]any{"name": opt.Type},
		"summary":   opt.Summary,
	}

	if opt.Description != "" {
		// How the text is read is --body-format's answer, and every format
		// ends in a document on Cloud and a string on Data Center. See
		// bodyValue.
		value, findings, err := bodyValue(c.Site.Kind, opt.Description, c.BodyFormat)
		if err != nil {
			return transport.Request{}, err
		}
		c.warnWiki(findings)
		fields["description"] = value
	}
	if opt.Priority != "" {
		fields["priority"] = map[string]any{"name": opt.Priority}
	}
	if len(opt.Labels) > 0 {
		fields["labels"] = opt.Labels
	}
	if opt.Parent != "" {
		// The sentinel has no meaning here: there is nothing to clear on an
		// issue that does not exist yet, and letting it through would send
		// "parent": null — a field the caller never asked for. Refused rather
		// than dropped, because dropping it would create the issue anyway and
		// report success for a request nobody made.
		if strings.EqualFold(opt.Parent, ParentSentinel) {
			return transport.Request{}, errs.Usage("INVALID_KEY",
				"%q is not an issue key", opt.Parent).
				WithDetail("an issue being created has no parent to clear").
				WithRemedy("omit --parent to create an issue with no parent")
		}
		// Canonicalized, not passed through: a create and an edit that name the
		// same parent should send the same bytes, and only one of them did.
		value, err := parentValue(opt.Parent)
		if err != nil {
			return transport.Request{}, err
		}
		fields["parent"] = value
	}
	if opt.Assignee != "" {
		fields["assignee"] = c.assigneeValue(opt.Assignee)
	}
	mergeFieldWrites(fields, opt.Fields)

	body, err := json.Marshal(map[string]any{"fields": fields})
	if err != nil {
		return transport.Request{}, errs.Runtime("ENCODE_FAILED",
			"cannot encode the create request").Wrap(err)
	}
	return transport.Request{
		Method: transport.MethodPost,
		Path:   c.Site.APIBase() + "/issue",
		Header: jsonHeader(),
		Body:   body,
	}, nil
}

// ParentSentinel is the word that clears an issue's parent.
//
// It cannot be mistaken for a key, because ParseKey requires a project and a
// number: a site with a project named NONE still spells its issues NONE-1, so
// nothing a caller could legitimately mean collides with the bare word.
const ParentSentinel = "none"

// validateParent refuses a parent that is neither a key nor the sentinel, and
// refuses an issue named as its own parent.
//
// Both are settled locally, so a typo costs no round trip. The self check is
// SELF_EPIC's argument at the other end of the same relationship: Jira would
// reject the cycle anyway, and the caller learns sooner and without a request.
func validateParent(key, parent string) error {
	if parent == "" || strings.EqualFold(parent, ParentSentinel) {
		return nil
	}
	parsed, ok := ParseKey(parent)
	if !ok {
		return errs.Usage("INVALID_KEY", "%q is not an issue key", parent).
			WithDetail("an issue key looks like ENG-123").
			WithRemedy("--parent takes the key of the issue this belongs under, " +
				"or the word none to clear it")
	}
	if own, ok := ParseKey(key); ok && own.String() == parsed.String() {
		return errs.Usage("SELF_PARENT", "an issue cannot be its own parent").
			WithDetail("%s", parsed.String()).
			WithRemedy("name a different issue, or none to clear the parent")
	}
	return nil
}

// parentValue names the parent the way Jira expects, or nil to clear it.
//
// The key is canonicalized rather than passed through, so `--parent eng-42`
// reaches Jira as ENG-42. That is the same rule the agile verbs keep, and the
// reason both use ParseKey rather than a local copy of what a key looks like.
func parentValue(parent string) (map[string]any, error) {
	if strings.EqualFold(parent, ParentSentinel) {
		// An explicit null is how Jira is told to clear the field, exactly as
		// --assignee unassigned clears an assignee. Omitting it would leave the
		// issue under whatever it is under now, which is the opposite of what
		// was asked.
		return nil, nil
	}
	parsed, ok := ParseKey(parent)
	if !ok {
		return nil, errs.Usage("INVALID_KEY", "%q is not an issue key", parent).
			WithDetail("an issue key looks like ENG-123")
	}
	return map[string]any{"key": parsed.String()}, nil
}

// assigneeValue names a user the way this deployment expects.
//
// Cloud identifies a user by accountId and Data Center by name. The two are not
// interchangeable, and sending the wrong one is a 400 that says nothing useful
// about which field was wrong.
func (c *Client) assigneeValue(assignee string) map[string]any {
	if strings.EqualFold(assignee, "unassigned") || strings.EqualFold(assignee, "empty") {
		// An explicit null is how Jira is told to clear the field. Omitting it
		// would leave the current assignee in place, which is the opposite of
		// what was asked.
		return nil
	}
	if c.Site.Kind == site.Cloud {
		return map[string]any{"accountId": assignee}
	}
	return map[string]any{"name": assignee}
}

func jsonHeader() map[string][]string {
	return map[string][]string{"Content-Type": {"application/json"}}
}

// Created is what a create returned.
type Created struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	// Replayed reports that this came from the ledger rather than from Jira.
	Replayed bool `json:"-"`
}

// Create sends the request and reports what it made.
func (c *Client) Create(ctx context.Context, req transport.Request) (Created, error) {
	resp, err := c.Transport.Do(ctx, req)
	if err != nil {
		return Created{}, err
	}
	if err := transport.Err(resp); err != nil {
		return Created{}, err
	}

	var made Created
	if err := json.Unmarshal(resp.Body, &made); err != nil || made.Key == "" {
		return Created{}, errs.Landed(errs.Remote(createUnread,
			"%s did not report the issue it created", req.Path).
			WithRequestID(resp.RequestID).Wrap(err),
			"the issue was created",
			"do not send the create again; find the issue among the project's "+
				"newest before doing anything else")
	}
	return made, nil
}

// createUnread is a create Jira accepted whose answer did not name the issue.
const createUnread = "MALFORMED_CREATE_RESPONSE"

func runCreate(ctx context.Context, inv *registry.Invocation) (*render.Doc, error) {
	if inv.Jira == nil {
		return nil, errs.Runtime("NO_SESSION", "issue create has no connection to Jira")
	}
	project, err := inv.Jira.RequireProject()
	if err != nil {
		return nil, err
	}

	conn, info, err := inv.Jira.Connect(ctx)
	if err != nil {
		return nil, err
	}
	// BodyFormat, because CreateRequest reads it off the client to encode the
	// description and this is the only place it can be set. Without it the flag
	// was declared, documented, and dropped: `--body-format markdown` on Cloud
	// sent the markdown as plain text, and on Data Center a format that site
	// cannot store was accepted in silence rather than refused.
	client := &Client{
		Transport: conn, Site: info,
		BodyFormat: inv.Flags.String("body-format"),
		Warn:       warnFor(inv),
	}

	req, err := client.CreateRequest(CreateOptions{
		Project:     project,
		Type:        inv.Flags.String("type"),
		Summary:     inv.Flags.String("summary"),
		Description: inv.Flags.String("description"),
		Priority:    inv.Flags.String("priority"),
		Labels:      inv.Flags.StringSlice("label"),
		Assignee:    resolvedAssignee(inv, inv.Flags.String("assignee")),
		Parent:      inv.Flags.String("parent"),
		Fields:      fieldWrites(inv),
	})
	if err != nil {
		return nil, err
	}
	err = checkCreateScreen(ctx, inv, client, project, inv.Flags.String("type"), req)
	if err != nil {
		return nil, err
	}
	if inv.Flags.Bool("dry-run") {
		return registry.DryRunDoc("issue.create", req), nil
	}

	made, err := createWithLedger(ctx, inv, client, req)
	if err != nil {
		return nil, err
	}
	return CreateDoc(made), nil
}

// CreateDoc renders what a create produced.
func CreateDoc(made Created) *render.Doc {
	n := render.El("issue").
		Attr("key", made.Key).
		Attr("id", made.ID)
	if made.Replayed {
		// The replay is marked rather than being silently identical, because a
		// caller has to be able to tell "I made this" from "this already
		// existed" — the second is not a failure, but it is not the same event.
		n.Attr("replayed", "true")
	}
	return render.Record(KindCreate, VersionCreate, n)
}

// createWithLedger runs the create under the idempotency ledger.
//
// The order is the whole point: claim, then send, then record. Sending first
// and recording afterwards would leave a crash between them indistinguishable
// from a request that never happened, and the next attempt would make a second
// issue.
func createWithLedger(
	ctx context.Context, inv *registry.Invocation, client *Client, req transport.Request,
) (Created, error) {
	ledger := inv.Jira.Idempotency()
	key := inv.Flags.String("idempotency-key")
	siteURL := client.Site.BaseURL

	if key == "" {
		return createUnkeyed(ctx, inv, client, req)
	}

	out, err := ledger.Claim(siteURL, key, KindCreate)
	if err != nil {
		return Created{}, err
	}
	switch {
	case out.Replayed:
		made, err := decodeCreated(out.Entry.Result)
		if err != nil {
			return Created{}, err
		}
		if made.Key == "" {
			return Created{}, errs.Runtime("LEDGER_ENTRY_EMPTY",
				"the ledger recorded no issue for key %q", key).
				WithRemedy("check the project; the issue may exist")
		}
		made.Replayed = true
		return made, nil
	case out.InFlight:
		return Created{}, errs.New(exitcode.Conflict, "IDEMPOTENT_IN_FLIGHT",
			"another run holds idempotency key %q and has not finished", key).
			WithDetail("it may already have created the issue").
			WithRemedy("wait for it, or check the project before retrying")
	}
	if out.Reclaimed {
		// The claim was handed over from an attempt that never finished. Saying
		// so is the honest move: that attempt may have created an issue, and
		// this one is about to create another.
		warn(inv, "IDEMPOTENT_RECLAIMED",
			"an earlier run held key "+key+" and never finished; it may have "+
				"created an issue already")
	}

	// Not replayed after an upstream error, key or no key. The key guards a
	// second run of this command through the ledger; a retry inside this run
	// comes after the claim and never asks the ledger, so replaying a create
	// answered 503 is how one keyed create became two issues (2026-10-01).
	made, err := client.Create(ctx, req)
	if err != nil {
		// A failure that happened before the request left this process proves
		// it was not applied, so the key is freed. Anything else keeps the
		// claim: a 503 can arrive after Jira has already done the work, and a
		// retry then would duplicate. Holding a key for ten minutes because a
		// site URL had a typo buys nothing; holding it after an ambiguous
		// failure is the entire point.
		if transport.NeverSent(err) {
			_ = ledger.Release(siteURL, key)
		}
		return Created{}, err
	}
	if err := ledger.Complete(siteURL, key, encodeCreated(made)); err != nil {
		// The issue exists. Failing the command now would report a failure for
		// something that succeeded, so this is a warning: the only cost is that
		// a retry with this key would create a second one.
		warn(inv, "LEDGER_NOT_RECORDED",
			"created "+made.Key+" but could not record the idempotency key; "+
				"a retry with it would create another issue")
	}
	return made, nil
}

// createUnkeyed is a create with no idempotency key.
//
// No key means no protection, per §6.3, but an identical create that just
// succeeded is worth saying out loud. It is a warning and not a refusal: two
// deliberate identical issues are a legitimate thing to want, and a caller who
// did not ask for idempotency does not silently get it.
func createUnkeyed(
	ctx context.Context, inv *registry.Invocation, client *Client, req transport.Request,
) (Created, error) {
	ledger := inv.Jira.Idempotency()
	siteURL := client.Site.BaseURL
	derived := idem.DeriveKey(KindCreate, siteURL, string(req.Body))
	warnIfRecent(inv, ledger, siteURL, derived)

	made, err := client.Create(ctx, req)
	if err != nil {
		// An issue exists that nothing here can name. Noted all the same, so
		// the retry this error is most likely to provoke still hears that an
		// identical create landed moments ago.
		if e, ok := errors.AsType[*errs.Error](err); ok && e.Code == createUnread {
			_ = ledger.Note(siteURL, derived, encodeCreated(Created{}))
		}
		return Created{}, err
	}
	// Recorded, not claimed. Without this the warning above could never fire,
	// because nothing would ever have written the entry it looks for.
	_ = ledger.Note(siteURL, derived, encodeCreated(made))
	return made, nil
}

// warnIfRecent implements the unkeyed check from §6.3.
func warnIfRecent(inv *registry.Invocation, ledger *idem.Ledger, siteURL, derived string) {
	entry, found, err := ledger.Recent(siteURL, derived, idem.RecentWindow)
	if err != nil || !found {
		return
	}
	made, err := decodeCreated(entry.Result)
	if err != nil {
		return
	}
	if made.Key == "" {
		warn(inv, "POSSIBLE_DUPLICATE",
			"an identical create was accepted moments ago, and its answer did not "+
				"say which issue it made")
		return
	}
	warn(inv, "POSSIBLE_DUPLICATE",
		"an identical create produced "+made.Key+" moments ago")
}

func editCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"issue", "edit"},
		Summary: "Change fields on an issue",
		Description: strings.TrimSpace(`
Sets fields on an existing issue. Only what you name is sent, so a field you do
not mention is left alone.

--label replaces the whole set. --add-label and --remove-label modify it
instead, and combining the two forms is refused rather than resolved to
whichever the implementation happened to apply last.

--assignee unassigned clears the assignee, by sending an explicit null. Omitting
the flag leaves it as it was, which is a different thing.

--parent sets what this issue sits under, and the word none clears it. On Cloud
that is how an issue joins or leaves an epic: the parent field carries epic
membership on both company-managed and team-managed projects, where the agile
endpoint behind jr epic add serves company-managed ones only. It is also how a
subtask names the issue it belongs to, because Jira spells both with the one
field.

--if-unchanged refuses the write if somebody else edited the issue since you
read it. Pass the precondition attribute from issue get; a stale one exits 7
and sends nothing. Without it the last write wins and the earlier one is lost
silently, which is the ordinary outcome of two callers editing one issue.
--dry-run compares it too, so a preview of a stale write is refused as the
write would be, and so does --plan-out, before any plan is written.

Jira offers no conditional request on an issue, so the check is a read, a
comparison, and then the write, and the window between the read and the write
is one round trip wide. The result says method="read-compare" rather than
letting the word precondition imply an atomic one.

--precondition reads the issue back after the write and puts its precondition
on the result, for the next --if-unchanged, at the cost of one more request.
It is the issue as read after the write, so a change that lands in between,
an automation rule this edit fired among them, is inside it.

--dry-run prints the exact request, body included, and sends nothing.

--description and --body-format work exactly as on issue create.
--description-file replaces it with a file's exact bytes, or stdin's when the
path is -, so a round trip preserves what --description "$(cat f)" would eat,
the trailing newline above all.

--field sets anything the flags above do not name, by field id or by field
name: --field customfield_10140=5 or --field 'Story Points=5'. The value is
typed from the site's own catalogue, so a number field refuses a value that is
not a number, and an unknown field is refused with the near misses rather than
sent. Repeat one id to build an array; nothing is split on commas, because a
comma is a character a value may contain.

A paragraph (multi-line text) custom field and Environment are rich text. On
Cloud their value is read by --body-format exactly as --description is: sent as
text by default, converted from markdown, or taken as a document. Data Center
stores them as text and gets the characters as typed.

--field-json sets a field to a JSON value sent exactly as written, for a field
whose type this tool will not guess at. A schema type of "any" is the common
case, and Epic Link is one: --field-json customfield_11350='"ENG-42"'. A field
a typed flag already owns is refused by name, because two spellings of one
write is a silent last-one-wins.

On Data Center every field the edit sets, by any flag, is held to the issue's
edit screen before anything is sent, --dry-run included, at the cost of one
request. Data Center refuses a field the screen does not hold and drops the
rest of the edit with it; this refuses it as FIELD_NOT_ON_SCREEN instead,
listing what the screen holds. Cloud is not held to the screen, because it was
measured setting fields its edit screen does not list.`),
		Example: strings.Join([]string{
			buildinfo.App + " issue edit ENG-101 --summary 'A better summary'",
			buildinfo.App + " issue edit ENG-101 --add-label retry --remove-label wontfix",
			buildinfo.App + " issue edit ENG-101 --assignee unassigned --dry-run",
			buildinfo.App + " issue edit ENG-101 --parent ENG-42",
			buildinfo.App + " issue edit ENG-101 --parent none",
			buildinfo.App + " issue edit ENG-101 --priority High --if-unchanged eyJkIjo",
			buildinfo.App + " issue edit ENG-101 --summary Reopened --precondition",
			buildinfo.App + " issue edit ENG-101 --field 'Story Points=0.5'",
			buildinfo.App + " issue edit ENG-101 --field-json customfield_11350='\"ENG-42\"'",
		}, "\n"),
		Args: []registry.Arg{{
			Name: "key",
			Usage: "issue key, e.g. ENG-101; repeat for a plan, and pass none " +
				"with --apply",
			// Not Required, because --apply takes its keys from the plan file
			// and would otherwise have to be given one it ignores. Everything
			// this loosens is checked in validateEdit, which can name the flag
			// that made a given count right or wrong.
			Required: false, Variadic: true,
		}},
		Flags: []registry.Flag{
			{Name: "summary", Type: registry.TypeString, Usage: "replace the summary"},
			{
				Name: "description", Type: registry.TypeString,
				Usage: "replace the description, as plain text",
			},
			{
				Name: descriptionFileFlag, Type: registry.TypeString,
				Usage: "replace the description with a file's exact bytes, " +
					"or stdin's when the path is -; refuses beside --description",
			},
			{Name: "priority", Type: registry.TypeString, Usage: "set the priority by name"},
			{
				Name: "label", Type: registry.TypeString, Repeatable: true,
				Usage: "replace the whole label set; repeat for several",
			},
			{
				Name: "add-label", Type: registry.TypeString, Repeatable: true,
				Usage: "add a label, leaving the others; repeat for several",
			},
			{
				Name: "remove-label", Type: registry.TypeString, Repeatable: true,
				Usage: "remove a label, leaving the others; repeat for several",
			},
			{
				Name: "assignee", Short: "a", Type: registry.TypeString,
				Usage: "set the assignee, by display name, email, or id; " +
					"the word unassigned clears it",
			},
			{
				Name: "parent", Type: registry.TypeString,
				Usage: "set the parent issue, which on Cloud is the epic; " +
					"the word none clears it",
			},
			fieldSetFlagDecl(),
			fieldJSONFlagDecl(),
			bodyFormatFlag(),
			ifUnchangedFlagDecl(),
			readBackFlagDecl(),
			dryRunFlag(),
			planOutFlag(),
			applyFlag(),
		},
		Mutating:     true,
		NeedsJira:    true,
		RequiresTags: []string{"write"},
		Outputs: []registry.Output{
			{Kind: KindEdit, Version: VersionEdit, When: "one issue is edited"},
			{
				Kind: KindPlan, Version: VersionPlan,
				When: "--" + planOutFlagName + " is given",
			},
			{
				Kind: KindApply, Version: VersionApply,
				When: "--" + applyFlagName + " is given",
			},
			registry.DryRunOutput(),
		},
		ExitCodes: writeExits(),
		Validate:  validateEdit,
		Run:       runEdit,
	}
}

func validateEdit(ctx context.Context, inv *registry.Invocation) error {
	if err := validateReadBack(inv); err != nil {
		return err
	}
	if err := validateEditShape(inv); err != nil {
		return err
	}
	// An apply carries its change set in the plan, so every check below is
	// about flags it does not have. The plan's own validation is ParsePlan,
	// which runs when the file is read rather than here: a plan is a document
	// and reading it is the first thing the run does.
	if inv.Flags.String(applyFlagName) != "" {
		return nil
	}

	if err := validateDescriptionFile(inv); err != nil {
		return err
	}
	if err := validateAssignee(ctx, inv, inv.Flags.String("assignee")); err != nil {
		return err
	}
	for _, arg := range inv.Args {
		if _, ok := ParseKey(arg); !ok {
			return errs.Usage("INVALID_KEY", "%q is not an issue key", arg).
				WithDetail("an issue key looks like ENG-123").
				WithRemedy("pass a key, not an id or a summary")
		}
		if err := validateParent(arg, inv.Flags.String("parent")); err != nil {
			return err
		}
	}
	if err := validatePrecondition(inv, inv.Args); err != nil {
		return err
	}

	replace := len(inv.Flags.StringSlice("label")) > 0
	modify := len(inv.Flags.StringSlice("add-label")) > 0 ||
		len(inv.Flags.StringSlice("remove-label")) > 0
	if replace && modify {
		// Both at once has no single right answer, and picking one would make
		// the result depend on an implementation detail nobody can see.
		return errs.Usage("CONFLICTING_LABEL_FLAGS",
			"--label replaces the whole set, so it cannot be combined with "+
				"--add-label or --remove-label").
			WithRemedy("use --label alone to replace, or the add/remove pair to modify")
	}

	if !editTouchesAnything(inv) {
		// An edit that changes nothing is a request that cannot do what it
		// says. Sending it would be a round trip to achieve nothing.
		return errs.Usage("NOTHING_TO_EDIT", "issue edit was given nothing to change").
			WithRemedy("name at least one field, e.g. --summary")
	}
	// Last, because it is the only check here that can cost a request.
	return resolveFieldWrites(ctx, inv, "edit")
}

func editTouchesAnything(inv *registry.Invocation) bool {
	// parent belongs here for the same reason the others do, and it is the one
	// most easily left out: `issue edit ENG-1 --parent ENG-42` names exactly one
	// field, and omitting it from this list would refuse the only spelling of
	// "move this into that epic" with "nothing to change".
	for _, name := range []string{
		"summary", "description", descriptionFileFlag, "priority", "assignee", "parent",
	} {
		if inv.Flags.String(name) != "" {
			return true
		}
	}
	for _, name := range []string{
		"label", "add-label", "remove-label", fieldSetFlag, fieldJSONFlag,
	} {
		if len(inv.Flags.StringSlice(name)) > 0 {
			return true
		}
	}
	return false
}

// EditOptions is one `issue edit` request. A nil slice and an empty one mean
// different things here: nil leaves the labels alone, empty clears them.
type EditOptions struct {
	Key          string
	Summary      string
	Description  string
	Priority     string
	Labels       []string
	AddLabels    []string
	RemoveLabels []string
	Assignee     string
	// SetAssignee distinguishes "leave it alone" from "clear it", which an
	// empty string cannot.
	SetAssignee bool
	Parent      string
	// SetParent is SetAssignee's reason again: "" is what an omitted flag reads
	// as, and clearing the parent has to be sayable.
	SetParent bool
	// Fields is everything --field and --field-json resolved to, keyed by
	// field id and already encoded. It cannot collide with the typed options
	// above: a field one of them owns is refused during validation.
	Fields map[string]any
}

// EditRequest builds the request without sending it.
func (c *Client) EditRequest(opt EditOptions) (transport.Request, error) {
	parsed, ok := ParseKey(opt.Key)
	if !ok {
		return transport.Request{}, errs.Usage("INVALID_KEY",
			"%q is not an issue key", opt.Key)
	}

	fields, err := c.editFields(opt)
	if err != nil {
		return transport.Request{}, err
	}

	payload := map[string]any{}
	if len(fields) > 0 {
		payload["fields"] = fields
	}
	if update := editUpdate(opt); len(update) > 0 {
		payload["update"] = update
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return transport.Request{}, errs.Runtime("ENCODE_FAILED",
			"cannot encode the edit request").Wrap(err)
	}
	return transport.Request{
		Method: transport.MethodPut,
		Path:   c.Site.APIBase() + "/issue/" + url.PathEscape(parsed.String()),
		Header: jsonHeader(),
		Body:   body,
	}, nil
}

// editFields is the half of an edit that replaces a value outright.
//
// Every entry is conditional on the caller having named it, which is what "only
// what you name is sent" means: a field missing from this map is a field the
// issue keeps. The two Set* booleans are here because "" cannot say the
// difference between "leave it" and "clear it".
func (c *Client) editFields(opt EditOptions) (map[string]any, error) {
	fields := map[string]any{}

	if opt.Summary != "" {
		fields["summary"] = opt.Summary
	}
	if opt.Description != "" {
		value, findings, err := bodyValue(c.Site.Kind, opt.Description, c.BodyFormat)
		if err != nil {
			return nil, err
		}
		c.warnWiki(findings)
		fields["description"] = value
	}
	if opt.Priority != "" {
		fields["priority"] = map[string]any{"name": opt.Priority}
	}
	if opt.Labels != nil {
		fields["labels"] = opt.Labels
	}
	if opt.SetAssignee {
		fields["assignee"] = c.assigneeValue(opt.Assignee)
	}
	if opt.SetParent {
		value, err := parentValue(opt.Parent)
		if err != nil {
			return nil, err
		}
		fields["parent"] = value
	}
	mergeFieldWrites(fields, opt.Fields)
	return fields, nil
}

// editUpdate is the half Jira applies incrementally.
//
// add and remove cannot go through `fields`, because setting `fields.labels`
// replaces the whole set — which is what --label means and not what these do.
func editUpdate(opt EditOptions) map[string]any {
	var ops []any
	for _, l := range opt.AddLabels {
		ops = append(ops, map[string]any{"add": l})
	}
	for _, l := range opt.RemoveLabels {
		ops = append(ops, map[string]any{"remove": l})
	}
	if len(ops) == 0 {
		return nil
	}
	return map[string]any{"labels": ops}
}

func runEdit(ctx context.Context, inv *registry.Invocation) (*render.Doc, error) {
	if inv.Jira == nil {
		return nil, errs.Runtime("NO_SESSION", "issue edit has no connection to Jira")
	}
	conn, info, err := inv.Jira.Connect(ctx)
	if err != nil {
		return nil, err
	}
	client := &Client{
		Transport: conn, Site: info,
		BodyFormat: inv.Flags.String("body-format"),
		Warn:       warnFor(inv),
	}

	// An apply's change set comes out of the plan, so it is answered before the
	// flags are read at all: there are none to read.
	if path := inv.Flags.String(applyFlagName); path != "" {
		return runApply(ctx, inv, client, path, planVerbEdit)
	}

	opt := editOptionsFor(inv, inv.Args[0])

	if path := inv.Flags.String(planOutFlagName); path != "" {
		// The change set is the same one a single-issue edit would have built,
		// from the same flags through the same function. A plan that described
		// the change some other way would be a second implementation of it, and
		// the two would drift, which is the reason CreateRequest is separate
		// from Create for --dry-run.
		return runPlanOut(ctx, inv, client, info, opt, path)
	}

	req, err := client.EditRequest(opt)
	if err != nil {
		return nil, err
	}
	// Before the preview for the reason the precondition is: a dry run that
	// approves a request Jira will refuse whole is the preview lying.
	if err := checkEditScreen(ctx, inv, client, opt.Key, req); err != nil {
		return nil, err
	}
	// After the request is built, so a request this tool would have refused to
	// build never costs the extra read, and before the preview, so a dry run
	// of a stale write is refused the way the write would be. It printed
	// "would send" over a change until 2026-10-01.
	checked, err := checkUnchanged(ctx, inv, client, opt.Key)
	if err != nil {
		return nil, err
	}
	if inv.Flags.Bool("dry-run") {
		return registry.DryRunDoc("issue.edit", req), nil
	}
	if err := client.send(ctx, req); err != nil {
		return nil, err
	}
	return readBackPrecondition(ctx, inv, client, opt.Key, opt.Key+" was edited", stampPrecondition(
		EditedDoc(KindEdit, VersionEdit, opt.Key, "edited"), checked,
	))
}

// editOptionsFor reads the change set out of the flags.
//
// Shared by the single-issue path and by --plan-out so that one set of flags
// means one change however it is spelled, and a field added to one is a field
// the other gets. The key is a parameter because a plan's rows each supply
// their own and the change set itself carries none.
func editOptionsFor(inv *registry.Invocation, key string) EditOptions {
	opt := EditOptions{
		Key:          key,
		Summary:      inv.Flags.String("summary"),
		Description:  editDescription(inv),
		Priority:     inv.Flags.String("priority"),
		AddLabels:    inv.Flags.StringSlice("add-label"),
		RemoveLabels: inv.Flags.StringSlice("remove-label"),
		Fields:       fieldWrites(inv),
	}
	if labels := inv.Flags.StringSlice("label"); labels != nil {
		opt.Labels = labels
	}
	if assignee := inv.Flags.String("assignee"); assignee != "" {
		opt.Assignee, opt.SetAssignee = resolvedAssignee(inv, assignee), true
	}
	if parent := inv.Flags.String("parent"); parent != "" {
		opt.Parent, opt.SetParent = parent, true
	}
	return opt
}

// commentIsAccepted refuses a comment the transition will not take.
//
// A transition with no screen takes a comment and drops it. Jira answers 204,
// the transition applies, and every layer above reports success: measured on
// Data Center 10.4.0, where the comment count went 0 to 0 across two accepted
// POSTs while a control comment through `issue comment add` landed on the same
// issue, and on Cloud, 0 to 0 for a well-formed document. A caller who asked
// for a comment, got exit 0, and has no comment is §0 exactly inverted.
//
// A transition with a screen keeps one, and Data Center does not say so the way
// the first version of this check expected. It never sends hasScreen and never
// lists `comment` among a screen's fields, so the check refused `--comment` on
// every transition there: measured on 10.4.0, Resolve Issue, whose screen
// lists four fields and no comment, took one with 204 and the comment count
// went 0 to 1. A transition without a screen lists no fields at all, so where
// the server does not say, a field list is a screen. Cloud does say, and
// whether a Cloud screen keeps a comment it does not list has not been
// measured, because the sandbox has no screened transition; there the screen
// still has to list one.
//
// The check costs nothing, because `expand=transitions.fields` is already on the
// request that resolved the transition and `Transition.Fields` already holds the
// answer.
//
// A refusal rather than a warning. A warning on a write that did not do what was
// asked still exits 0, and the exit is what a script reads.
func commentIsAccepted(transition site.Transition, comment string) error {
	if comment == "" {
		return nil
	}
	for _, f := range transition.Fields {
		if strings.EqualFold(f.ID, "comment") || strings.EqualFold(f.Name, "comment") {
			return nil
		}
	}
	remedy := "make the transition without --comment, then add one with " +
		"`" + buildinfo.App + " issue comment add <key> <body>`"
	switch {
	case transition.HasScreen == nil && len(transition.Fields) > 0:
		// A server that does not say, with a field list: a screen.
		return nil
	case transition.HasScreen == nil || !*transition.HasScreen:
		return errs.Usage("TRANSITION_TAKES_NO_COMMENT",
			"the %s transition has no screen, so --comment cannot be applied",
			transition.Name).
			WithDetail("Jira takes a transition with no screen and discards a "+
				"comment sent with it").
			WithRemedy("%s", remedy)
	default:
		return errs.Usage("TRANSITION_TAKES_NO_COMMENT",
			"the %s transition's screen has no comment field, so --comment "+
				"cannot be applied", transition.Name).
			WithDetail("the screen lists %d field(s), and none of them is a comment",
				len(transition.Fields)).
			WithRemedy("%s", remedy)
	}
}

// resolveMove reads what one issue's transitions make of a move: the
// transition the name picks, refused if its screen cannot take the comment,
// and the resolution as that screen spells it, refused if the screen cannot
// take that either. The single move and every row of a move plan come through
// here, so the two cannot disagree about what a screen accepts.
func resolveMove(
	transitions *site.Transitions, change MoveChange,
) (site.Transition, site.Resolution, error) {
	transition, err := transitions.Resolve(change.Transition)
	if err != nil {
		return site.Transition{}, site.Resolution{}, err
	}
	if err := commentIsAccepted(transition, change.Comment); err != nil {
		return site.Transition{}, site.Resolution{}, err
	}
	resolution, err := transition.Resolution(change.Resolution)
	if err != nil {
		return site.Transition{}, site.Resolution{}, err
	}
	return transition, resolution, nil
}

// send performs a request whose success carries no body worth parsing. Jira
// answers an edit and a transition with 204.
func (c *Client) send(ctx context.Context, req transport.Request) error {
	resp, err := c.Transport.Do(ctx, req)
	if err != nil {
		return err
	}
	return transport.Err(resp)
}

// EditedDoc renders the acknowledgement of a change.
//
// Jira returns no body, so this reports what was asked for rather than
// re-reading the issue. Fetching it again would be a second request whose
// answer could differ for reasons unrelated to this command.
func EditedDoc(kind string, version int, key, action string) *render.Doc {
	return render.Record(kind, version, render.El("issue").
		Attr("key", key).
		Attr("action", action))
}

func moveCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"issue", "move"},
		Summary: "Transition an issue to another status",
		Description: strings.TrimSpace(`
Moves an issue through its workflow.

The transition is named the way a person names it — "Close Issue" — and resolved
against what the issue can actually do right now. A name that is not available
is refused with the whole available set, because a missing transition is far
more often blocked from the current status than misspelled. A name matching two
transitions is refused with both, since they lead to different statuses.

That list is fetched fresh every time and never cached: it depends on where the
issue is now, and acting on a stale copy sends an id the workflow no longer
offers.

--resolution is resolved against the transition's own screen the same way, by
id or by a name in any case, and what is sent is the site's spelling, because
Jira matches the name exactly. A value the screen does not offer is refused with
the ones it does, and a transition whose screen has no resolution field is
refused outright, as Jira would refuse it. Neither costs a request: the screen
arrives with the transitions.

--if-unchanged refuses the transition if the issue changed since you read it,
exactly as on issue edit. Resolving the transition already guards against a
status that moved underneath you; this guards against everything else, which
matters most when the transition sets a resolution or adds a comment.
--precondition reads the issue back after the move and reports its new
precondition, exactly as on issue edit.

--idempotency-key makes a retry safe. A transition is the one mutation here
that is not idempotent — applying "Start Progress" twice is not applying it
once — so without a key an ambiguous failure leaves nothing to do but look. A
second run with the same key returns the recorded result, marked replayed, and
sends nothing at all: it does not even re-read the transitions, because after a
transition that did apply the name is no longer on offer. The key must be used
for the same issue and the same transition; anything else is refused rather
than answered with another request's result.

--dry-run prints the exact request, body included, and sends nothing.`),
		Example: strings.Join([]string{
			buildinfo.App + " issue move ENG-101 'Start Progress'",
			buildinfo.App + " issue move ENG-101 'Close Issue' --resolution Done",
			buildinfo.App + " issue move ENG-101 11 --dry-run",
			buildinfo.App + " issue move ENG-101 Done --if-unchanged eyJkIjo",
			buildinfo.App + " issue move ENG-101 Open --if-unchanged eyJkIjo --precondition",
			buildinfo.App + " issue move ENG-101 Done --idempotency-key deploy-42",
		}, "\n"),
		Args: []registry.Arg{
			{
				Name: "key",
				Usage: "issue key, e.g. ENG-101; several keys before the " +
					"transition plan a bulk move, and --apply takes none",
			},
			{
				Name: "transition", Variadic: true,
				Usage: "transition name or id, always the last argument; " +
					"see `jr meta transitions <key>`",
				// Other Jira CLIs take the target as a flag, and
				// these are the spellings a caller arrives with.
				FlagGuesses: []string{"to", "status", "to-status"},
			},
		},
		Flags: []registry.Flag{
			{
				Name: "resolution", Type: registry.TypeString,
				Usage: "resolution to set, by name or id; the transition's screen must offer it",
			},
			{
				Name: "comment", Type: registry.TypeString,
				Usage: "comment to add with the transition",
			},
			{
				Name: "idempotency-key", Type: registry.TypeString,
				Usage: "make a retry safe: the same key returns the recorded move",
			},
			ifUnchangedFlagDecl(),
			readBackFlagDecl(),
			dryRunFlag(),
			planOutFlag(),
			applyFlag(),
		},
		Mutating:     true,
		NeedsJira:    true,
		RequiresTags: []string{"write"},
		Outputs: []registry.Output{
			{Kind: KindMove, Version: VersionMove, When: "one issue is moved"},
			{
				Kind: KindPlan, Version: VersionPlan,
				When: "--" + planOutFlagName + " is given",
			},
			{
				Kind: KindApply, Version: VersionApply,
				When: "--" + applyFlagName + " is given",
			},
			registry.DryRunOutput(),
		},
		ExitCodes: writeExits(),
		Validate:  validateMove,
		Run:       runMove,
	}
}

func validateMove(_ context.Context, inv *registry.Invocation) error {
	if err := validateReadBack(inv); err != nil {
		return err
	}
	if err := validateVerbShape(inv, "transition",
		[]string{"resolution", "comment", "idempotency-key"}); err != nil {
		return err
	}
	if inv.Flags.String(applyFlagName) != "" {
		// The plan validates itself when it is read.
		return nil
	}
	keys, _ := lastArgSplit(inv)
	for _, arg := range keys {
		if _, ok := ParseKey(arg); !ok {
			return errs.Usage("INVALID_KEY", "%q is not an issue key", arg).
				WithDetail("an issue key looks like ENG-123").
				WithRemedy("every argument before the last is a key; the " +
					"last is the transition")
		}
	}
	if inv.Flags.String(planOutFlagName) != "" &&
		inv.Flags.String("idempotency-key") != "" {
		return errs.Usage("CONFLICTING_PLAN_FLAGS",
			"--"+planOutFlagName+" derives one idempotency key per row, so "+
				"--idempotency-key cannot be given as well").
			WithRemedy("drop the flag; the plan's rows each carry their own")
	}
	if err := validatePrecondition(inv, keys); err != nil {
		return err
	}
	if key := inv.Flags.String("idempotency-key"); key != "" {
		if err := idem.ValidateKey(key); err != nil {
			return err
		}
	}
	// The transition itself is resolved in the command body rather than here,
	// because resolving it needs the issue's current status — and fetching that
	// during validation would make a dry run cost the same round trip twice.
	return nil
}

// MoveRequest builds the transition request without sending it.
func (c *Client) MoveRequest(key, transitionID, resolution, comment string) (transport.Request, error) {
	parsed, ok := ParseKey(key)
	if !ok {
		return transport.Request{}, errs.Usage("INVALID_KEY", "%q is not an issue key", key)
	}

	payload := map[string]any{
		"transition": map[string]any{"id": transitionID},
	}
	if resolution != "" {
		payload["fields"] = map[string]any{
			"resolution": map[string]any{"name": resolution},
		}
	}
	if comment != "" {
		// Through the same encoder every other body in this tool goes through.
		// It did not, and sent the string on both deployments: Cloud takes a
		// document on v3 and refused every transition comment this tool ever
		// built with "Operation value must be an Atlassian Document", so
		// --comment had never once worked there.
		//
		// FormatText rather than a --body-format flag on this command. A
		// transition comment is a line, the flag's other two values exist for
		// documents, and adding a flag is a wider change than the fix.
		body, findings, err := bodyValue(c.Site.Kind, comment, FormatText)
		if err != nil {
			return transport.Request{}, err
		}
		c.warnWiki(findings)
		payload["update"] = map[string]any{
			"comment": []any{map[string]any{"add": map[string]any{"body": body}}},
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return transport.Request{}, errs.Runtime("ENCODE_FAILED",
			"cannot encode the transition request").Wrap(err)
	}
	return transport.Request{
		Method: transport.MethodPost,
		Path: c.Site.APIBase() + "/issue/" +
			url.PathEscape(parsed.String()) + "/transitions",
		Header: jsonHeader(),
		Body:   body,
	}, nil
}

func runMove(ctx context.Context, inv *registry.Invocation) (*render.Doc, error) {
	if inv.Jira == nil {
		return nil, errs.Runtime("NO_SESSION", "issue move has no connection to Jira")
	}

	// Connect first, because the ledger is keyed by site and the replay has to
	// be answerable before anything else happens. It is the same connection
	// Metadata uses below and is built once.
	conn, info, err := inv.Jira.Connect(ctx)
	if err != nil {
		return nil, err
	}
	client := &Client{Transport: conn, Site: info}

	if path := inv.Flags.String(applyFlagName); path != "" {
		return runApply(ctx, inv, client, path, planVerbMove)
	}
	if path := inv.Flags.String(planOutFlagName); path != "" {
		return runMovePlanOut(ctx, inv, client, info, path)
	}

	// The claim comes before the transitions are read, which is the whole
	// difference between this and create. A retry after an ambiguous failure
	// runs the same command line, and if the transition did apply, the name is
	// no longer among what the issue can do — so resolving first would answer a
	// safe retry with UNKNOWN_TRANSITION and leave the caller exactly as
	// uncertain as before. A replay costs no requests at all.
	claim, err := claimMove(inv, client)
	if err != nil {
		return nil, err
	}
	if claim.replay != nil {
		// Read afresh: the ledger holds where the move went, and the token is
		// about the issue now.
		return readBackPrecondition(ctx, inv, client, inv.Args[0],
			inv.Args[0]+" was moved", claim.replay)
	}

	// Everything from here to the send is work this claim has to be released
	// for if it fails: none of it has reached Jira, so holding the key would
	// lock out a corrected retry for ten minutes.
	doc, err := sendMove(ctx, inv, client, claim)
	if err != nil {
		return nil, err
	}
	return doc, nil
}

// sendMove resolves the transition, sends it, and records the outcome. It is
// separate from runMove so that every failure between the claim and the send
// releases the key on one path rather than at six return statements.
func sendMove(
	ctx context.Context, inv *registry.Invocation, client *Client, claim moveClaim,
) (*render.Doc, error) {
	meta, err := inv.Jira.Metadata(ctx)
	if err != nil {
		return nil, claim.releaseUnsent(err)
	}
	transitions, err := meta.Transitions(ctx, inv.Args[0])
	if err != nil {
		return nil, claim.releaseUnsent(err)
	}
	// Resolved before anything is sent, so a name that is not available costs
	// one read and no write, and a dry run refuses what Jira would refuse
	// instead of printing it.
	transition, resolution, err := resolveMove(transitions, MoveChange{
		Transition: inv.Args[1],
		Resolution: inv.Flags.String("resolution"),
		Comment:    inv.Flags.String("comment"),
	})
	if err != nil {
		return nil, claim.releaseUnsent(err)
	}

	req, err := client.MoveRequest(inv.Args[0], transition.ID,
		resolution.Name, inv.Flags.String("comment"))
	if err != nil {
		return nil, claim.releaseUnsent(err)
	}
	// Before the preview as well as the send: a dry run of a stale move is
	// refused the way the move would be.
	checked, err := checkUnchanged(ctx, inv, client, inv.Args[0])
	if err != nil {
		return nil, claim.releaseUnsent(err)
	}
	if inv.Flags.Bool("dry-run") {
		// Unreachable with a claim held: claimMove does not claim for a dry
		// run, because a preview that consumed the key would make the real
		// invocation after it a replay of a request nobody sent.
		return registry.DryRunDoc("issue.move", req), nil
	}

	// Never replayed after an upstream error, key or no key: the key guards a
	// second run through the ledger, and the transport's retry inside this one
	// never asks it. A replayed transition that Jira had already applied is
	// refused from its new status, which reported a move that happened as a
	// failure.
	if err := client.send(ctx, req); err != nil {
		if transport.NeverSent(err) {
			claim.release()
		}
		return nil, err
	}

	moved := movedResult{
		Issue:      inv.Args[0],
		Transition: strings.TrimSpace(inv.Args[1]),
		ID:         transition.ID,
		To: movedTo{
			ID:       transition.To.ID,
			Category: transition.To.Category,
			Name:     transition.To.Name,
		},
	}
	claim.complete(inv, moved)
	return readBackPrecondition(ctx, inv, client, inv.Args[0], inv.Args[0]+" was moved",
		stampPrecondition(MovedDoc(moved, false), checked))
}

// movedResult is what the ledger stores about a transition that happened.
//
// A create records the issue it made, and a replay reproduces that record. A
// move makes nothing, so what it records is where the issue went — the resolved
// transition id and the destination status — which is what lets a replay echo
// the same <to> rather than an empty one.
//
// It also records the question. The issue key and the transition as the caller
// typed it are part of what the key was claimed for, so a second run naming a
// different issue is refused instead of being told that ENG-2 moved when what
// moved was ENG-1. That check does not exist on create because a create has
// nothing to name: its key identifies an attempt to bring something into
// existence, and there is no prior object for the ledger to compare against.
type movedResult struct {
	Issue      string  `json:"issue"`
	Transition string  `json:"transition"`
	ID         string  `json:"id"`
	To         movedTo `json:"to"`
}

type movedTo struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Name     string `json:"name"`
}

// MovedDoc renders the acknowledgement of a transition.
//
// Both the live path and the replay build the document here, so the two cannot
// drift: a replay must be identical to the original apart from the marker, or a
// consumer diffing two runs sees a difference that means nothing.
func MovedDoc(moved movedResult, replayed bool) *render.Doc {
	n := render.El("issue").
		Attr("key", moved.Issue).
		Attr("action", "moved").
		Attr("transition", moved.ID)
	if replayed {
		n.Attr("replayed", "true")
	}
	return render.Record(KindMove, VersionMove, n.Child(render.El("to").
		Attr("id", moved.To.ID).
		Attr("category", moved.To.Category).
		SetText(moved.To.Name)))
}

// moveClaim is the ledger state one invocation of `issue move` holds.
type moveClaim struct {
	ledger *idem.Ledger
	site   string
	key    string
	// held is true when this run claimed the key and owes the ledger an
	// outcome. It is false for an unkeyed move and for a dry run.
	held bool
	// derived is the key an unkeyed move is recorded under, so that the §6.3
	// warning has something to compare the next one against. Nothing is
	// claimed under it: a caller who did not ask for idempotency does not
	// silently get it.
	derived string
	// replay is the recorded document, when the key had already been used.
	replay *render.Doc
}

// movedKey derives the identity of an unkeyed move from what the caller typed.
//
// The create path derives from the request body, which is not available here
// until the transition has been resolved — a read this must happen before. The
// command line is the same fact one step earlier: the same words against the
// same site are the same request.
func movedKey(inv *registry.Invocation, siteURL string) string {
	return idem.DeriveKey(KindMove, siteURL, inv.Args[0],
		strings.TrimSpace(inv.Args[1]),
		inv.Flags.String("resolution"), inv.Flags.String("comment"))
}

// warnIfMovedRecently reports an identical transition inside idem.RecentWindow.
func warnIfMovedRecently(
	inv *registry.Invocation, ledger *idem.Ledger, siteURL, derived string,
) {
	entry, found, err := ledger.Recent(siteURL, derived, idem.RecentWindow)
	if err != nil || !found {
		return
	}
	moved, err := decodeMoved(entry.Result)
	if err != nil {
		return
	}
	warn(inv, "POSSIBLE_DUPLICATE",
		"an identical move put "+moved.Issue+" in "+moved.To.Name+" moments ago")
}

// claimMove reserves the idempotency key, or answers with what it already did.
func claimMove(inv *registry.Invocation, client *Client) (moveClaim, error) {
	if inv.Flags.Bool("dry-run") {
		return moveClaim{}, nil
	}
	ledger := inv.Jira.Idempotency()
	siteURL := client.Site.BaseURL

	key := inv.Flags.String("idempotency-key")
	if key == "" {
		// No key means no protection, per §6.3 — but an identical transition
		// that just succeeded is worth saying out loud, and here more than on
		// create: a workflow with a loop applies it a second time, and a
		// transition that posts a comment or sets a resolution does that work
		// again. It is a warning and not a refusal, because a deliberate
		// second pass around a loop is a legitimate thing to want.
		derived := movedKey(inv, siteURL)
		warnIfMovedRecently(inv, ledger, siteURL, derived)
		return moveClaim{ledger: ledger, site: siteURL, derived: derived}, nil
	}

	claim := moveClaim{
		ledger: ledger,
		site:   siteURL,
		key:    key,
	}
	out, err := claim.ledger.Claim(claim.site, claim.key, KindMove)
	if err != nil {
		return moveClaim{}, err
	}
	switch {
	case out.Replayed:
		moved, err := decodeMoved(out.Entry.Result)
		if err != nil {
			return moveClaim{}, err
		}
		if err := moved.answers(inv, key); err != nil {
			return moveClaim{}, err
		}
		// No precondition element: --if-unchanged describes a read this run did
		// not do, and stamping it would claim a check that never happened.
		claim.replay = MovedDoc(moved, true)
		return claim, nil
	case out.InFlight:
		return moveClaim{}, errs.New(exitcode.Conflict, "IDEMPOTENT_IN_FLIGHT",
			"another run holds idempotency key %q and has not finished", key).
			WithDetail("it may already have transitioned the issue").
			WithRemedy("wait for it, or read the issue before retrying")
	}
	if out.Reclaimed {
		// The claim was handed over from an attempt that never finished. That
		// attempt may have applied the transition, and this one is about to
		// apply it again.
		warn(inv, "IDEMPOTENT_RECLAIMED",
			"an earlier run held key "+key+" and never finished; it may have "+
				"moved the issue already")
	}
	claim.held = true
	return claim, nil
}

// answers refuses a recorded result that belongs to a different request.
//
// The ledger already refuses a key whose *operation* differs, with this code
// and this exit. This is the same rule one level finer: within `issue move`,
// the question is which issue and which transition, and answering ENG-102 with
// ENG-101's result would report a move that did not happen — complete, exit 0,
// and wrong.
func (m movedResult) answers(inv *registry.Invocation, key string) error {
	asked := strings.TrimSpace(inv.Args[1])
	if m.Issue == inv.Args[0] && m.Transition == asked {
		return nil
	}
	return errs.Conflict("IDEMPOTENCY_KEY_REUSED",
		"idempotency key %q was already used for a different move", key).
		WithDetail("it recorded %s %q and this run asks for %s %q",
			m.Issue, m.Transition, inv.Args[0], asked).
		WithRemedy("use a different key, one per logical request")
}

// release frees the key, for a failure that proves nothing was sent.
func (c moveClaim) release() {
	if c.held {
		_ = c.ledger.Release(c.site, c.key)
	}
}

// releaseUnsent frees the key and returns the error unchanged, so a failure
// before the request leaves does not lock the key out of a corrected retry.
func (c moveClaim) releaseUnsent(err error) error {
	c.release()
	return err
}

// complete records the outcome. A failure to record is a warning rather than an
// error: the transition happened, and reporting a failure for something that
// succeeded would be the worse lie. The cost is that a retry with this key
// would apply it again.
func (c moveClaim) complete(inv *registry.Invocation, moved movedResult) {
	if !c.held {
		if c.derived != "" {
			// Recorded, not claimed. Without this the warning above could never
			// fire, because nothing would ever have written the entry it looks
			// for.
			_ = c.ledger.Note(c.site, c.derived, encodeMoved(moved))
		}
		return
	}
	if err := c.ledger.Complete(c.site, c.key, encodeMoved(moved)); err != nil {
		warn(inv, "LEDGER_NOT_RECORDED",
			"moved "+moved.Issue+" but could not record the idempotency key; "+
				"a retry with it would transition the issue again")
	}
}

func encodeMoved(moved movedResult) string {
	// Errors are impossible for a struct of strings, and a ledger entry is not
	// worth a second error path on the success side of a move that has already
	// happened.
	data, _ := json.Marshal(moved)
	return string(data)
}

func decodeMoved(stored string) (movedResult, error) {
	var moved movedResult
	if err := json.Unmarshal([]byte(stored), &moved); err != nil || moved.Issue == "" {
		// Unlike a create, there is no older shape to fall back to: this entry
		// has only ever been written by encodeMoved. An unreadable one means
		// the ledger was edited or truncated, and guessing would report a
		// transition nobody can point at.
		return movedResult{}, errs.Runtime("LEDGER_ENTRY_UNREADABLE",
			"the ledger recorded no usable result for this key").
			WithRemedy("read the issue to see whether the transition applied")
	}
	return moved, nil
}

// encodeCreated and decodeCreated carry a create's result through the ledger.
//
// Both the key and the id go in, so a replay reproduces the original record
// exactly rather than a version of it missing a field. "The replay is marked in
// the output, not silently identical" cuts both ways: it must be identical
// apart from the marker, or a consumer diffing two runs sees a difference that
// means nothing.
func encodeCreated(made Created) string {
	// Errors are impossible for two strings, and a ledger entry is not worth a
	// second error path on the success side of a create that already happened.
	data, _ := json.Marshal(Created{ID: made.ID, Key: made.Key})
	return string(data)
}

// decodeCreated reads what encodeCreated wrote. An entry that is JSON naming
// no key is a create Jira accepted without saying what it made, and decodes to
// a Created with an empty Key. It is not a bare key: reading
// `{"id":"","key":""}` as one named an issue that does not exist.
func decodeCreated(stored string) (Created, error) {
	var made Created
	if err := json.Unmarshal([]byte(stored), &made); err == nil {
		return made, nil
	}
	// An entry written before this shape existed, or one edited by hand, holds
	// a bare key. Reading it as one is better than failing a replay over a
	// format detail — the key is the part a caller acts on.
	if stored == "" {
		return Created{}, errs.Runtime("LEDGER_ENTRY_EMPTY",
			"the ledger recorded no result for this key").
			WithRemedy("check the project; the issue may exist")
	}
	return Created{Key: stored}, nil
}
