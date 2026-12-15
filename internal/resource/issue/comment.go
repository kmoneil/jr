package issue

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/transport"
)

// Kinds the comment commands emit.
const (
	KindCommentList = "issue.comment.list"
	// v3 adds `lossy` to a comment's body, written when --lossy-body dropped
	// a mark from it (issue 315).
	VersionCommentList = 3
)

func init() {
	registry.Register(commentListCommand())

	render.RegisterSchema(KindCommentList, CommentSchema())
}

// CommentSchema is the shape of one comment as a read reports it.
func CommentSchema() *render.Schema { return commentSchema(readBodySchema("body")) }

// commentSchema is a comment around the given body. A write's echo passes
// bodySchema, since it never converts lossily and its kind has no reason to
// move a version for a flag it does not declare.
func commentSchema(body *render.Schema) *render.Schema {
	return &render.Schema{
		Element: "comment",
		Attrs: []render.Field{
			{Name: "id", Type: render.TypeString},
			// Set only when the comment is restricted to a role or group,
			// which is exactly when a reader needs to know.
			{Name: "visibility", Type: render.TypeString, Optional: true},
		},
		Children: []render.Child{
			{Schema: authorSchema()},
			{Schema: render.Leaf("created", render.TypeTimestamp)},
			{Schema: render.Leaf("updated", render.TypeTimestamp)},
			{Schema: body, Optional: true},
		},
	}
}

// authorSchema is the shape shared by a comment's author and a worklog's.
func authorSchema() *render.Schema {
	return &render.Schema{
		Element: "author",
		Attrs: []render.Field{
			// Absent where the deployment does not disclose one; the display
			// name is always there.
			{Name: "id", Type: render.TypeString, Optional: true},
			{Name: "display", Type: render.TypeString},
		},
	}
}

// bodySchema is the shape of a block of Jira markup, named rather than guessed
// at and carried as mixed content so newlines and fenced code survive.
func bodySchema(element string) *render.Schema {
	return &render.Schema{
		Element: element,
		Attrs: []render.Field{{
			Name: "format", Type: render.TypeString,
			Enum: []string{BodyWiki, BodyADF, BodyMarkdown},
		}},
		Text: &render.Field{Type: render.TypeString},
	}
}

// readBodySchema is bodySchema for a read, which can say --lossy-body dropped
// a mark from the body.
func readBodySchema(element string) *render.Schema {
	s := bodySchema(element)
	s.Attrs = append(s.Attrs, lossyField())
	return s
}

// rawBodyFlag is declared by every read that can carry a Cloud body.
//
// It is one flag rather than one per command because the question is the same
// everywhere: a description, a comment, and a worklog note are all documents,
// and a caller who wants one unconverted wants all of them unconverted.
func rawBodyFlag() registry.Flag {
	return registry.Flag{
		Name: "raw-body", Type: registry.TypeBool,
		Usage: "emit a Cloud body as the Atlassian Document Format document " +
			"Jira sent it as, rather than converting it to markdown",
	}
}

// lossyBodyFlagName drops the marks markdown has no spelling for, so a body
// holding only those converts rather than coming back as the document.
const lossyBodyFlagName = "lossy-body"

// lossyBodyFlag is declared beside rawBodyFlag, by every read that can carry a
// Cloud body, issue list included, whose TSV body column refuses a document.
//
// It is a flag rather than a context or environment setting, as issue 315
// offered as a second choice, so that every invocation which drops something
// says so where it is written: a script read later shows the trade it made.
func lossyBodyFlag() registry.Flag {
	return registry.Flag{
		Name: lossyBodyFlagName, Type: registry.TypeBool,
		Usage: "convert a Cloud body to markdown with the marks markdown cannot " +
			`hold (highlight, underline, and the like) dropped, said with lossy="true" ` +
			"and a warning, rather than reporting the document",
	}
}

// validateLossyBody refuses --lossy-body beside --raw-body: one asks for the
// document exactly and the other for markdown that is not, and honouring both
// would mean ignoring one.
func validateLossyBody(inv *registry.Invocation) error {
	if inv.Flags.Bool(lossyBodyFlagName) && inv.Flags.Bool("raw-body") {
		return errs.Usage("LOSSY_BODY_AND_RAW_BODY",
			"--lossy-body and --raw-body ask for two different bodies").
			WithRemedy("pass --raw-body for the document Jira sent, or --lossy-body " +
				"for markdown without the marks it cannot hold")
	}
	return nil
}

// bodyMode reads --raw-body and --lossy-body for a command that writes one
// document. Without either a body converts, and one markdown cannot hold comes
// back as the document, because a document carries every body's format beside
// it. A command that declares neither flag reads false for both.
func bodyMode(inv *registry.Invocation) BodyMode {
	if inv.Flags.Bool("raw-body") {
		return ModeRaw
	}
	if inv.Flags.Bool(lossyBodyFlagName) {
		return ModeFallback | modeLossy
	}
	return ModeFallback
}

// collectionBodyMode is bodyMode for a command that streams a collection.
//
// Under TSV a body is a column, and nothing beside it says which format it is
// in: a caller reads markdown there because the flag was not given, and a
// document in that column would be read as markdown. So under TSV a body that
// cannot be markdown is still refused, and the refusal names the formats that
// would carry it.
//
// The format is the stream's, not the invocation's: with no --format the
// invocation reads XML and the rows go out as TSV.
func collectionBodyMode(inv *registry.Invocation, out *render.Stream) BodyMode {
	mode := bodyMode(inv)
	if mode.base() == ModeFallback && out.Format() == render.TSV {
		return mode.as(ModeMarkdown)
	}
	return mode
}

// Comment is one comment, in the shape this tool reports.
type Comment struct {
	ID     string
	Author User
	// Body is the comment's text and BodyFormat says what markup it is in:
	// wiki on Data Center, markdown converted from Cloud's document, or the
	// document itself when the caller asked for it with --raw-body.
	Body       string
	BodyFormat string
	Created    string
	Updated    string
	// Visibility names the role or group a restricted comment is limited to,
	// and is empty for one everybody can see. It matters more than it looks:
	// a caller reading a comment they think is public may be reading one that
	// is not.
	Visibility string
	// note is why Body is the document rather than markdown, or what
	// --lossy-body dropped from it, said on stderr when the comment is written.
	note bodyNote
}

// rawComment is the JSON both deployments return.
type rawComment struct {
	ID         string          `json:"id"`
	Author     *rawUser        `json:"author"`
	Body       json.RawMessage `json:"body"`
	Created    string          `json:"created"`
	Updated    string          `json:"updated"`
	Visibility *struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"visibility"`
}

func (r rawComment) convert(mode BodyMode) (Comment, error) {
	created, err := normalizeTime("created", r.Created)
	if err != nil {
		return Comment{}, err
	}
	updated, err := normalizeTime("updated", r.Updated)
	if err != nil {
		return Comment{}, err
	}

	body, format, note, err := decodeDescription(r.Body, mode)
	if err != nil {
		return Comment{}, err
	}
	out := Comment{
		ID: r.ID, Author: r.Author.convert(),
		Body: body, BodyFormat: format,
		Created: created, Updated: updated,
		note: note,
	}
	if r.Visibility != nil && r.Visibility.Value != "" {
		out.Visibility = r.Visibility.Type + ":" + r.Visibility.Value
	}
	return out, nil
}

// Node renders one comment.
func (c Comment) Node() *render.Node {
	n := render.El("comment").
		Attr("id", c.ID).
		AttrIf("visibility", c.Visibility)

	n.Child(render.El("author").
		AttrIf("id", c.Author.ID).
		Attr("display", c.Author.Display))
	n.Leaf("created", c.Created)
	n.Leaf("updated", c.Updated)

	if c.Body != "" {
		// The same treatment a description gets: mixed content in a child
		// element, with the markup named rather than guessed at.
		n.Child(render.El("body").
			Attr("format", c.BodyFormat).
			AttrIf(lossyAttr, c.note.lossy()).
			SetCDATA(c.Body))
	}
	return n
}

// CommentColumns is the default TSV column set for `issue comment list`.
//
// The body is last because it is the only unbounded field, so a truncated
// terminal still shows every other column.
func CommentColumns() []render.Column {
	return []render.Column{
		{Header: "id", Path: "@id"},
		{Header: "author", Path: "author@display"},
		{Header: "created", Path: "created"},
		{Header: "body", Path: "body"},
	}
}

func commentListCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"issue", "comment", "list"},
		Summary: "List an issue's comments",
		Description: strings.TrimSpace(`
Returns the comments on an issue, oldest first.

Data Center serves wiki markup, which is carried through unchanged. Cloud
serves an Atlassian Document Format document, which is converted to markdown
losslessly or not at all. Under --format xml, json or yaml a body markdown
cannot represent comes back as the document Jira sent, with format="adf" and a
BODY_KEPT_AS_ADF warning naming it. A TSV column has no room to say a body is
a document, so the default TSV refuses such a body by name. --raw-body emits
every body as the document. The format attribute says which you have.

--lossy-body converts a body whose only obstacle is a mark markdown cannot
hold (a highlight, underline, sub- and superscript, an inline comment's anchor)
by dropping those marks, in every format, TSV included. A body it dropped
something from says lossy="true" and gets a BODY_MARKS_DROPPED warning naming
the marks; one it still cannot convert is treated as it is without the flag.

A restricted comment carries the role or group it is limited to. That is worth
reading before quoting one: a comment that looks public in a list may not be.

Reading takes no write tag, so this is in every build.`),
		Example: strings.Join([]string{
			buildinfo.App + " issue comment list ENG-101",
			buildinfo.App + " issue comment list ENG-101 --format json --limit all",
			buildinfo.App + " issue comment list ENG-101 --raw-body",
			buildinfo.App + " issue comment list ENG-101 --lossy-body",
		}, "\n"),
		Args: []registry.Arg{{
			Name: "key", Usage: "issue key, e.g. ENG-101", Required: true,
		}},
		Flags: []registry.Flag{{
			Name: "page-size", Type: registry.TypeInt,
			Usage: "results per HTTP request, 1 to 100; transport tuning only",
		}, rawBodyFlag(), lossyBodyFlag()},
		Paginated:      true,
		NeedsJira:      true,
		CollectionName: "comments",
		Columns:        CommentColumns(),
		Outputs: []registry.Output{
			{Kind: KindCommentList, Version: VersionCommentList},
		},
		ExitCodes: []exitcode.Code{
			exitcode.Partial, exitcode.Usage, exitcode.Auth, exitcode.NotFound,
			exitcode.Permission, exitcode.RateLimit, exitcode.Remote,
		},
		Validate: func(_ context.Context, inv *registry.Invocation) error {
			if err := requireIssueKey(inv); err != nil {
				return err
			}
			if err := validateLossyBody(inv); err != nil {
				return err
			}
			return requirePageSize(inv)
		},
		Stream: runCommentList,
	}
}

// requireIssueKey is the local key check, shared by every comment verb.
//
// It is here rather than in the write file because `comment list` needs it too
// and that file is not compiled into a reader build.
func requireIssueKey(inv *registry.Invocation) error {
	if len(inv.Args) == 0 {
		return errs.Usage("INVALID_KEY", "an issue key is required").
			WithDetail("an issue key looks like ENG-123")
	}
	if _, ok := ParseKey(inv.Args[0]); !ok {
		return errs.Usage("INVALID_KEY", "%q is not an issue key", inv.Args[0]).
			WithDetail("an issue key looks like ENG-123").
			WithRemedy("pass a key, not an id or a summary")
	}
	return nil
}

// CommentPage is one page of comments plus what the server said about the rest.
type CommentPage struct {
	Comments []Comment
	StartAt  int
	// Total is the server's count of the whole thread, and nil when it did not
	// report one. A pointer rather than an int because absent and zero are
	// different facts and only one of them means "there is nothing more": see
	// exhausted in client.go for what reading them as the same one cost.
	Total *int
}

// ListComments reads one page.
//
// This endpoint pages by offset on both deployments — there is no cursor here,
// even on Cloud — so the caller loops on startAt. A comment inserted mid-run
// shifts the window, which is why the result says how many the server claimed
// rather than pretending the count is stable.
func (c *Client) ListComments(
	ctx context.Context, key string, startAt, pageSize int,
) (CommentPage, error) {
	parsed, ok := ParseKey(key)
	if !ok {
		return CommentPage{}, errs.Usage("INVALID_KEY", "%q is not an issue key", key)
	}

	query := url.Values{
		"startAt":    {strconv.Itoa(startAt)},
		"maxResults": {strconv.Itoa(pageSize)},
		// Oldest first, always. The server's default is undocumented, and a
		// conversation read in an unspecified order is not a conversation.
		"orderBy": {"created"},
	}

	resp, err := c.Transport.Do(ctx, transport.Request{
		Method: transport.MethodGet,
		Path:   c.Site.APIBase() + "/issue/" + url.PathEscape(parsed.String()) + "/comment",
		Query:  query,
	})
	if err != nil {
		return CommentPage{}, err
	}
	if err := transport.Err(resp); err != nil {
		return CommentPage{}, err
	}

	var page struct {
		StartAt    int          `json:"startAt"`
		MaxResults int          `json:"maxResults"`
		Total      *int         `json:"total"`
		Comments   []rawComment `json:"comments"`
	}
	if err := json.Unmarshal(resp.Body, &page); err != nil {
		return CommentPage{}, errs.Remote("MALFORMED_COMMENTS",
			"%s did not return usable comments", resp.URL).
			WithRequestID(resp.RequestID).
			Wrap(err)
	}

	out := CommentPage{StartAt: page.StartAt, Total: page.Total}
	for _, raw := range page.Comments {
		converted, err := raw.convert(c.Body)
		if err != nil {
			return CommentPage{}, err
		}
		out.Comments = append(out.Comments, converted)
	}
	return out, nil
}

func runCommentList(
	ctx context.Context, inv *registry.Invocation, out *render.Stream,
) (registry.StreamResult, error) {
	if inv.Jira == nil {
		return registry.StreamResult{},
			errs.Runtime("NO_SESSION", "issue comment list has no connection to Jira")
	}
	conn, info, err := inv.Jira.Connect(ctx)
	if err != nil {
		return registry.StreamResult{}, err
	}
	client := &Client{Transport: conn, Site: info, Body: collectionBodyMode(inv, out)}

	pageSize, err := resolvePageSize(inv.Flags.Int("page-size"))
	if err != nil {
		return registry.StreamResult{}, err
	}

	say := warnFor(inv)
	return streamOffsetPaged(inv, out, pageSize,
		func(startAt, want int) ([]Comment, *int, error) {
			page, err := client.ListComments(ctx, inv.Args[0], startAt, want)
			if err != nil {
				return nil, nil, err
			}
			return page.Comments, page.Total, nil
		},
		func(c Comment) *render.Node {
			sayBody(say, commentOwner(inv.Args[0], c.ID), c.note)
			return c.Node()
		})
}

// CommentListDoc renders comments as a document.
func CommentListDoc(comments []Comment, complete bool) *render.Doc {
	items := make([]*render.Node, 0, len(comments))
	for _, c := range comments {
		items = append(items, c.Node())
	}
	return render.List(KindCommentList, VersionCommentList, &render.Collection{
		Name:     "comments",
		Items:    items,
		Complete: complete,
		Columns:  CommentColumns(),
	})
}
