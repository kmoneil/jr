//go:build write

package issue

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/kmoneil/jr/internal/adf"
	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// Kinds the comment write verbs emit.
const (
	KindCommentAdd       = "issue.comment.add"
	VersionCommentAdd    = 3
	KindCommentEdit      = "issue.comment.edit"
	VersionCommentEdit   = 2
	KindCommentDelete    = "issue.comment.delete"
	VersionCommentDelete = 2
)

func init() {
	registry.Register(commentAddCommand())
	registry.Register(commentEditCommand())
	registry.Register(commentDeleteCommand())
}

// Body formats a caller can send a description or a comment in.
const (
	// FormatText contains the text without interpreting it: `**bold**` reaches
	// Jira as six characters. It is the default because containing text is
	// exact and interpreting it is a judgement.
	FormatText = "text"
	// FormatMarkdown parses the text as markdown and builds the document it
	// describes, refusing anything the subset cannot hold.
	FormatMarkdown = "markdown"
	// FormatADF takes an Atlassian Document Format document as JSON and sends
	// it untouched.
	FormatADF = "adf"
)

// bodyFormatFlag is declared by every write that takes a body.
func bodyFormatFlag() registry.Flag {
	return registry.Flag{
		Name: "body-format", Type: registry.TypeEnum,
		Enum:    []string{FormatText, FormatMarkdown, FormatADF},
		Default: FormatText,
		Usage: "how to read the body: text sends it uninterpreted, markdown " +
			"converts it, adf takes a document as JSON; the last two are Cloud only",
	}
}

// bodyValue encodes comment or description text the way this deployment takes
// it.
//
// Data Center takes a string of wiki markup and gets the text as typed, which
// is why it has only one format: there is no markdown-to-wiki converter here,
// and it will not accept a document at all. Refusing is the honest answer —
// sending markdown as wiki would put asterisks in the issue.
//
// Cloud will not accept a string where a document belongs, so every format
// produces one. `text` contains the text, which is exact. `markdown` converts
// it, or fails naming the construct that stopped it. `adf` is the caller's own
// document, passed through.
func bodyValue(kind site.Kind, text, format string) (any, []string, error) {
	if format == "" {
		format = FormatText
	}
	if kind != site.Cloud {
		if format != FormatText {
			return nil, nil, errs.Usage("BODY_FORMAT_UNSUPPORTED",
				"this site stores wiki markup, which --body-format %s cannot produce",
				format).
				WithDetail("the site is Data Center or Server, not Cloud").
				WithRemedy("send the body with --body-format text and write it " +
					"in the markup the site uses")
		}
		// The one branch that stores wiki markup, which is the only markup
		// these findings are about. A Cloud body becomes an ADF document where
		// a brace is a brace.
		return text, wikiFindings(text), nil
	}

	switch format {
	case FormatMarkdown:
		doc, err := adf.FromMarkdown(text)
		if err != nil {
			return nil, nil, err
		}
		return doc, nil, nil
	case FormatADF:
		doc, err := adf.Parse([]byte(text))
		if err != nil {
			return nil, nil, err
		}
		// Re-encoded from the parsed tree rather than forwarded as the bytes
		// that arrived: a document that parsed is one this tool understands,
		// and forwarding the original would let a field it refuses on the way
		// out reach Jira on the way in.
		return doc, nil, nil
	}
	doc, err := adf.FromText(text)
	if err != nil {
		return nil, nil, err
	}
	return doc, nil, nil
}

// warnWiki reports ambiguous wiki markup, once per finding.
//
// Exit stays 0. Nothing here is known to be wrong: the text may render exactly
// as intended, and refusing it would make jr the arbiter of a renderer it does
// not model. What the caller gets is the thing they could not get by reading,
// which is that the construct has more than one reading.
func (c *Client) warnWiki(findings []string) {
	if c.Warn == nil {
		return
	}
	for _, f := range findings {
		c.Warn("AMBIGUOUS_WIKI_MARKUP", f)
	}
}

func commentAddCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"issue", "comment", "add"},
		Summary: "Add a comment to an issue",
		Description: strings.TrimSpace(`
Adds one comment.

The text is sent as plain text by default. No markup is interpreted: **bold**
reaches Jira as six characters and Jira decides what to do with them, which is
also what happens on Data Center. On Cloud the text is wrapped in the document
structure the API requires — a blank line starts a paragraph and a single
newline is a line break — because containing text is exact where interpreting
it is not.

--body-format markdown parses it instead. A construct the subset cannot hold is
refused by name rather than approximated, and a single newline joins its lines,
which is what markdown means by one. Coloured text is
{color:#0747a6}text{color}, as Jira's wiki markup writes it. --body-format adf
takes a document as JSON. Both are Cloud only, because Data Center stores wiki
markup.

--if-unchanged refuses the comment if the issue changed since you read it,
exactly as on issue edit. A comment moves the issue's updated as an edit does,
so the token it was guarded by is stale once it lands: --precondition reads the
issue back after it and reports the precondition the next --if-unchanged takes,
at the cost of one more request.

--dry-run prints the exact request, body included, and sends nothing.`),
		Example: strings.Join([]string{
			buildinfo.App + " issue comment add ENG-101 'Reproduced on 9.12.7'",
			buildinfo.App + " issue comment add ENG-101 \"$(cat notes.txt)\"",
			buildinfo.App + " issue comment add ENG-101 \"$(cat notes.md)\" --body-format markdown",
			buildinfo.App + " issue comment add ENG-101 'Repro attached' --if-unchanged eyJkIjo --precondition",
		}, "\n"),
		Args: []registry.Arg{
			{Name: "key", Usage: "issue key, e.g. ENG-101", Required: true},
			{Name: "body", Usage: "the comment text", Required: true},
		},
		Flags: []registry.Flag{
			{
				Name: "visibility", Type: registry.TypeString,
				Usage: "restrict to a role, e.g. 'role:Administrators'",
			},
			bodyFormatFlag(),
			ifUnchangedFlagDecl(), readBackFlagDecl(),
			dryRunFlag(),
		},
		Mutating:     true,
		NeedsJira:    true,
		RequiresTags: []string{"write"},
		Outputs: []registry.Output{
			{Kind: KindCommentAdd, Version: VersionCommentAdd},
			registry.DryRunOutput(),
		},
		ExitCodes: writeExits(),
		Validate:  validateCommentBody,
		Run:       runCommentAdd,
	}
}

func validateCommentBody(_ context.Context, inv *registry.Invocation) error {
	if err := validateGuard(inv); err != nil {
		return err
	}
	if err := requireIssueKey(inv); err != nil {
		return err
	}
	body := inv.Args[len(inv.Args)-1]
	if strings.TrimSpace(body) == "" {
		return errs.Usage("EMPTY_COMMENT", "a comment cannot be blank").
			WithRemedy("pass the text as the last argument")
	}
	if v := inv.Flags.String("visibility"); v != "" && !strings.Contains(v, ":") {
		return errs.Usage("INVALID_VISIBILITY",
			"%q does not name a visibility restriction", v).
			WithDetail("the form is <type>:<value>, e.g. role:Administrators").
			WithRemedy("pass role:<name> or group:<name>")
	}
	return nil
}

// commentBody builds the request body shared by add and edit.
func (c *Client) commentBody(text, visibility string) ([]byte, error) {
	value, findings, err := bodyValue(c.Site.Kind, text, c.BodyFormat)
	if err != nil {
		return nil, err
	}
	c.warnWiki(findings)

	payload := map[string]any{"body": value}
	if visibility != "" {
		kind, name, _ := strings.Cut(visibility, ":")
		payload["visibility"] = map[string]any{"type": kind, "value": name}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, errs.Runtime("ENCODE_FAILED", "cannot encode the comment").Wrap(err)
	}
	return body, nil
}

// CommentAddRequest builds the request without sending it.
func (c *Client) CommentAddRequest(key, text, visibility string) (transport.Request, error) {
	parsed, ok := ParseKey(key)
	if !ok {
		return transport.Request{}, errs.Usage("INVALID_KEY", "%q is not an issue key", key)
	}
	body, err := c.commentBody(text, visibility)
	if err != nil {
		return transport.Request{}, err
	}
	return transport.Request{
		Method: transport.MethodPost,
		Path:   c.Site.APIBase() + "/issue/" + url.PathEscape(parsed.String()) + "/comment",
		Header: jsonHeader(),
		Body:   body,
	}, nil
}

func runCommentAdd(ctx context.Context, inv *registry.Invocation) (*render.Doc, error) {
	client, err := writeClientFor(ctx, inv, "issue comment add")
	if err != nil {
		return nil, err
	}

	req, err := client.CommentAddRequest(
		inv.Args[0], inv.Args[1], inv.Flags.String("visibility"),
	)
	if err != nil {
		return nil, err
	}
	// After the request is built and before the preview, as on issue edit: a
	// request this tool would refuse to build costs no read, and a dry run of a
	// stale comment is refused the way the comment would be.
	checked, err := checkUnchanged(ctx, inv, client, inv.Args[0])
	if err != nil {
		return nil, err
	}
	if inv.Flags.Bool("dry-run") {
		return registry.DryRunDoc("issue.comment.add", req), nil
	}

	resp, err := client.Transport.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := transport.Err(resp); err != nil {
		return nil, err
	}

	// The created comment comes back in full, so its id is reported rather than
	// left for the caller to find by listing again.
	done := "the comment was added to " + inv.Args[0]
	remedy := "do not send it again; `" + buildinfo.App + " issue comment list " +
		inv.Args[0] + "` reports it"
	var raw rawComment
	if err := json.Unmarshal(resp.Body, &raw); err != nil || raw.ID == "" {
		return nil, errs.Landed(errs.Remote("MALFORMED_COMMENT_RESPONSE",
			"%s did not report the comment it created", req.Path).
			WithRequestID(resp.RequestID).Wrap(err), done, remedy)
	}
	comment, err := raw.convert(echoMode(client.Body))
	if err != nil {
		return nil, errs.Landed(err, done, remedy)
	}
	sayBody(client.Warn, commentOwner(inv.Args[0], comment.ID), comment.note)

	return readBackPrecondition(ctx, inv, client, inv.Args[0],
		"comment "+comment.ID+" was added to "+inv.Args[0],
		stampPrecondition(render.Record(KindCommentAdd, VersionCommentAdd,
			comment.Node().Attr("issue", inv.Args[0])), checked))
}

func commentEditCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"issue", "comment", "edit"},
		Summary: "Replace the text of a comment",
		Description: strings.TrimSpace(`
Replaces a comment's body. The comment is named by its id, which
` + "`" + buildinfo.App + ` issue comment list` + "`" + ` reports — not by its position, which changes as
comments are added.

The text and --body-format are handled exactly as on add: sent uninterpreted by
default, parsed as markdown or taken as a document when asked for. So are
--if-unchanged and --precondition: an edited comment moves the issue's updated.`),
		Example: buildinfo.App + " issue comment edit ENG-101 10042 'Corrected: it was 9.12.7'",
		Args: []registry.Arg{
			{Name: "key", Usage: "issue key, e.g. ENG-101", Required: true},
			{Name: "id", Usage: "comment id, from `comment list`", Required: true},
			{Name: "body", Usage: "the replacement text", Required: true},
		},
		Flags: []registry.Flag{
			{
				Name: "visibility", Type: registry.TypeString,
				Usage: "restrict to a role, e.g. 'role:Administrators'",
			},
			bodyFormatFlag(),
			ifUnchangedFlagDecl(), readBackFlagDecl(),
			dryRunFlag(),
		},
		Mutating:     true,
		NeedsJira:    true,
		RequiresTags: []string{"write"},
		Outputs: []registry.Output{
			{Kind: KindCommentEdit, Version: VersionCommentEdit},
			registry.DryRunOutput(),
		},
		ExitCodes: writeExits(),
		Validate:  validateCommentBody,
		Run:       runCommentEdit,
	}
}

// CommentEditRequest builds the replacement without sending it.
func (c *Client) CommentEditRequest(
	key, id, text, visibility string,
) (transport.Request, error) {
	parsed, ok := ParseKey(key)
	if !ok {
		return transport.Request{}, errs.Usage("INVALID_KEY", "%q is not an issue key", key)
	}
	if err := validCommentID(id); err != nil {
		return transport.Request{}, err
	}
	body, err := c.commentBody(text, visibility)
	if err != nil {
		return transport.Request{}, err
	}
	return transport.Request{
		Method: transport.MethodPut,
		Path: c.Site.APIBase() + "/issue/" + url.PathEscape(parsed.String()) +
			"/comment/" + url.PathEscape(id),
		Header: jsonHeader(),
		Body:   body,
	}, nil
}

func runCommentEdit(ctx context.Context, inv *registry.Invocation) (*render.Doc, error) {
	client, err := writeClientFor(ctx, inv, "issue comment edit")
	if err != nil {
		return nil, err
	}

	req, err := client.CommentEditRequest(
		inv.Args[0], inv.Args[1], inv.Args[2], inv.Flags.String("visibility"),
	)
	if err != nil {
		return nil, err
	}
	checked, err := checkUnchanged(ctx, inv, client, inv.Args[0])
	if err != nil {
		return nil, err
	}
	if inv.Flags.Bool("dry-run") {
		return registry.DryRunDoc("issue.comment.edit", req), nil
	}
	if err := client.send(ctx, req); err != nil {
		return nil, err
	}

	return readBackPrecondition(ctx, inv, client, inv.Args[0],
		"comment "+inv.Args[1]+" on "+inv.Args[0]+" was edited",
		stampPrecondition(render.Record(KindCommentEdit, VersionCommentEdit, render.El("comment").
			Attr("id", inv.Args[1]).
			Attr("issue", inv.Args[0]).
			Attr("action", "edited")), checked))
}

func commentDeleteCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"issue", "comment", "delete"},
		Summary: "Delete a comment",
		Description: strings.TrimSpace(`
Deletes one comment permanently. Jira has no undo for this, which is why --yes
is required: a confirmation this tool cannot ask for is a refusal rather than a
question nobody can answer.

--dry-run shows the request without needing --yes, because you look at what
would happen in order to decide whether to allow it.

--if-unchanged and --precondition work as on issue comment add: a deleted
comment moves the issue's updated, and --yes does not stand in for the check.`),
		Example: buildinfo.App + " issue comment delete ENG-101 10042 --yes",
		Args: []registry.Arg{
			{Name: "key", Usage: "issue key, e.g. ENG-101", Required: true},
			{Name: "id", Usage: "comment id, from `comment list`", Required: true},
		},
		Flags: []registry.Flag{
			{Name: "yes", Type: registry.TypeBool, Usage: "confirm the deletion"},
			ifUnchangedFlagDecl(), readBackFlagDecl(),
			dryRunFlag(),
		},
		Mutating:     true,
		Destructive:  true,
		NeedsJira:    true,
		RequiresTags: []string{"write"},
		Outputs: []registry.Output{
			{Kind: KindCommentDelete, Version: VersionCommentDelete},
			registry.DryRunOutput(),
		},
		ExitCodes: writeExits(),
		Validate: func(_ context.Context, inv *registry.Invocation) error {
			if err := validateGuard(inv); err != nil {
				return err
			}
			if err := requireIssueKey(inv); err != nil {
				return err
			}
			if len(inv.Args) < 2 {
				return errs.Usage("MISSING_COMMENT_ID", "a comment id is required")
			}
			return validCommentID(inv.Args[1])
		},
		Run: runCommentDelete,
	}
}

// CommentDeleteRequest builds the deletion without sending it.
func (c *Client) CommentDeleteRequest(key, id string) (transport.Request, error) {
	parsed, ok := ParseKey(key)
	if !ok {
		return transport.Request{}, errs.Usage("INVALID_KEY", "%q is not an issue key", key)
	}
	if err := validCommentID(id); err != nil {
		return transport.Request{}, err
	}
	return transport.Request{
		Method: transport.MethodDelete,
		Path: c.Site.APIBase() + "/issue/" + url.PathEscape(parsed.String()) +
			"/comment/" + url.PathEscape(id),
	}, nil
}

func runCommentDelete(ctx context.Context, inv *registry.Invocation) (*render.Doc, error) {
	client, err := writeClientFor(ctx, inv, "issue comment delete")
	if err != nil {
		return nil, err
	}

	req, err := client.CommentDeleteRequest(inv.Args[0], inv.Args[1])
	if err != nil {
		return nil, err
	}
	checked, err := checkUnchanged(ctx, inv, client, inv.Args[0])
	if err != nil {
		return nil, err
	}
	if inv.Flags.Bool("dry-run") {
		return registry.DryRunDoc("issue.comment.delete", req), nil
	}
	if err := client.send(ctx, req); err != nil {
		return nil, err
	}

	return readBackPrecondition(ctx, inv, client, inv.Args[0],
		"comment "+inv.Args[1]+" was deleted from "+inv.Args[0],
		stampPrecondition(render.Record(KindCommentDelete, VersionCommentDelete, render.El("comment").
			Attr("id", inv.Args[1]).
			Attr("issue", inv.Args[0]).
			Attr("action", "deleted")), checked))
}

// validCommentID rejects an id this tool cannot address.
//
// Jira comment ids are numeric strings. Checking locally means a typo costs no
// round trip, and it keeps a caller's argument from reaching a URL path as
// anything but digits.
func validCommentID(id string) error {
	if id == "" {
		return errs.Usage("INVALID_COMMENT_ID", "a comment id is required")
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return errs.Usage("INVALID_COMMENT_ID", "%q is not a comment id", id).
				WithDetail("a comment id is digits, e.g. 10042").
				WithRemedy("take it from `" + buildinfo.App + " issue comment list`")
		}
	}
	return nil
}
