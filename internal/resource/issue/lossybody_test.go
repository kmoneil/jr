package issue_test

import (
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/resource/issue"
	"github.com/kmoneil/jr/internal/site"
)

// Issue 315. Since 305 a body markdown cannot hold comes back as the document,
// which keeps the record and hands the caller a JSON tree to walk. An issue
// template that colours its headings did that to every story it made: the
// one that raised this was sixty-eight kilobytes of document three coloured
// headings away from fifteen of markdown. --lossy-body trades a mark markdown
// cannot hold for a body that can be read, and says where it made the trade.
// Since issue 337 the colour itself is written, and only marks with no
// spelling at all are traded.
//
// The probe issue behind the *-kept-recorded cassettes holds both kinds: a
// coloured heading over a highlighted word, a word in a comment both coloured
// and highlighted, and an underlined worklog note. list-kept-recorded is the
// same issue through `issue list --field description --with-comments`.

func setLossy(f registry.Flags) { f.SetBool("lossy-body", true) }

// TestLossyBodyReadsAColouredHeadingAsMarkdown is the issue's own case: the
// templated description, and the comment beside it, as markdown with the
// highlight gone and the colour kept, each marked lossy and each named on
// stderr with what it lost, which is never the colour.
func TestLossyBodyReadsAColouredHeadingAsMarkdown(t *testing.T) {
	doc, stderr, err := runKeptGet(t, setLossy)
	if err != nil {
		t.Fatalf("get --lossy-body: %v", err)
	}

	description, ok := doc.Record.ChildNamed("description")
	if !ok {
		t.Fatal("the record carries no description")
	}
	assertLossyMarkdown(t, "description", description,
		"### {color:#0747a6}User Story{color}\n\nbody")

	comments, ok := doc.Record.ChildNamed("comments")
	if !ok || len(comments.Children) != 1 {
		t.Fatal("the record lost its comment")
	}
	body, _ := comments.Children[0].ChildNamed("body")
	assertLossyMarkdown(t, "comment", body, "plain then {color:#ff5630}red{color}")

	if strings.Contains(stderr, issue.BodyKeptCode) {
		t.Errorf("a body --lossy-body converted was also said to be kept:\n%s", stderr)
	}
	if n := strings.Count(stderr, issue.BodyMarksDroppedCode); n != 2 {
		t.Errorf("%d %s warnings, want one per lossy body (2):\n%s",
			n, issue.BodyMarksDroppedCode, stderr)
	}
	for _, want := range []string{
		"the description of " + keptKey,
		"comment " + keptComment + " on " + keptKey,
		"backgroundColor x1",
		"doc &gt; paragraph &gt; text",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the warnings do not say %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "textColor") {
		t.Errorf("a colour markdown can write was reported dropped:\n%s", stderr)
	}
}

func assertLossyMarkdown(t *testing.T, what string, n *render.Node, want string) {
	t.Helper()
	if n == nil {
		t.Fatalf("no %s", what)
	}
	if format, _ := n.AttrValue("format"); format != issue.BodyMarkdown {
		t.Errorf("%s format = %q, want %q", what, format, issue.BodyMarkdown)
	}
	if lossy, _ := n.AttrValue("lossy"); lossy != "true" {
		t.Errorf("%s lossy = %q, want true", what, lossy)
	}
	if n.Text != want {
		t.Errorf("%s = %q, want %q", what, n.Text, want)
	}
}

// TestABodyWithNothingToDropIsNotCalledLossy: the attribute is what tells a
// caller writing a body back that it is not a copy, so a body the flag took
// nothing from must not carry it, or every body would and it would say nothing.
func TestABodyWithNothingToDropIsNotCalledLossy(t *testing.T) {
	cmd, _ := registry.Lookup("issue.get")
	conn, _ := replayConn(t, "get.cloud.json")
	flags := registry.NewFlags()
	setLossy(flags)
	var stderr strings.Builder
	doc, err := cmd.Run(t.Context(), &registry.Invocation{
		Jira: &stubSession{conn: conn, kind: site.Cloud}, Args: []string{"ENG-101"},
		Flags: flags, Format: render.XML, Stderr: &stderr, Progress: registry.NoProgress,
	})
	if err != nil {
		t.Fatalf("get --lossy-body: %v", err)
	}
	description, ok := doc.Record.ChildNamed("description")
	if !ok {
		t.Fatal("the recorded issue has no description to read")
	}
	if lossy, ok := description.AttrValue("lossy"); ok {
		t.Errorf("a description with nothing dropped says lossy=%q", lossy)
	}
	if strings.Contains(stderr.String(), issue.BodyMarksDroppedCode) {
		t.Errorf("a warning about nothing dropped:\n%s", stderr.String())
	}
}

// TestLossyBodyReachesATSVColumn is where the flag matters most to a script.
// Without it a TSV collection refuses a body markdown cannot hold, because a
// column cannot say the text is a document. With it the body is markdown, so
// the column is honest, and stderr names what it lost.
func TestLossyBodyReachesATSVColumn(t *testing.T) {
	got := runKept(t, "issue.comment.list", "comments-kept-recorded.cloud.json",
		[]string{keptKey}, render.TSV, setLossy, nil)
	if got.err != nil {
		t.Fatalf("comment list --lossy-body under TSV: %v", got.err)
	}
	if !strings.Contains(got.stdout, "plain then {color:#ff5630}red{color}") {
		t.Errorf("the comment is not in its column:\n%s", got.stdout)
	}
	if !strings.Contains(got.stderr, "comment "+keptComment+" on "+keptKey) {
		t.Errorf("nothing said which comment lost a mark:\n%s", got.stderr)
	}

	got = runKept(t, "issue.worklog.list", "worklogs-kept-recorded.cloud.json",
		[]string{keptKey}, render.TSV, setLossy, nil)
	if got.err != nil {
		t.Fatalf("worklog list --lossy-body under TSV: %v", got.err)
	}
	for _, want := range []string{
		issue.BodyMarksDroppedCode, "the note on worklog " + keptWorklog, "underline x1",
	} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("the warning does not say %q:\n%s", want, got.stderr)
		}
	}
}

// TestLossyBodyOnAListRow is `issue list --field description`, whose TSV
// description column refuses a templated story without the flag. That refusal
// is the red: the same recording, the same request, and only the flag differs.
func TestLossyBodyOnAListRow(t *testing.T) {
	// The recording's own catalogue, which is what Validate read when it was
	// made, so the request it resolves to is the request that was recorded.
	const recordedDescription = `[{"id":"description","key":"description",` +
		`"name":"Description","custom":false,"clauseNames":["description"],` +
		`"schema":{"type":"string","system":"description"}}]`
	list := func(set func(registry.Flags)) keptStream {
		return runKeptCatalogue(t, recordedDescription, "issue.list",
			"list-kept-recorded.cloud.json", nil, render.TSV,
			func(f registry.Flags) {
				f.SetString("jql", "key = "+keptKey)
				// The default limit, which is what the recording was made with.
				f.SetInt("limit", 50)
				f.SetString("field", "description")
				f.SetBool("with-comments", true)
				if set != nil {
					set(f)
				}
			}, nil)
	}

	assertRefusedFor(t, list(nil), "--format xml, json or yaml")

	got := list(setLossy)
	if got.err != nil {
		t.Fatalf("list --lossy-body under TSV: %v", got.err)
	}
	if !strings.Contains(got.stdout, `### {color:#0747a6}User Story{color}\n\nbody`) {
		t.Errorf("the description is not in its column as markdown:\n%s", got.stdout)
	}
	// One warning, for the description. The comment's body is not in a TSV
	// row, which carries the thread as two numbers, so nothing is said about
	// it: this pinned two warnings when it shipped in 0.25.1.
	if n := strings.Count(got.stderr, issue.BodyMarksDroppedCode); n != 1 {
		t.Errorf("%d warnings, want one for the description:\n%s", n, got.stderr)
	}
	if strings.Contains(got.stderr, "comment ") {
		t.Errorf("a warning names a comment the TSV row does not print:\n%s", got.stderr)
	}
}

// TestLossyBodyInTheFeed covers both places the feed refuses a document today:
// its TSV body column, and --body-chars, which cannot cut one in any format.
// Lossy markdown is markdown, so it fits a column and it can be cut.
func TestLossyBodyInTheFeed(t *testing.T) {
	got := runKeptActivity(t, render.TSV, setLossy)
	if got.err != nil {
		t.Fatalf("activity --lossy-body under TSV: %v", got.err)
	}
	if n := strings.Count(got.stderr, issue.BodyMarksDroppedCode); n != 2 {
		t.Errorf("%d warnings for the comment and the note:\n%s", n, got.stderr)
	}

	got = runKeptActivity(t, render.XML, func(f registry.Flags) {
		setLossy(f)
		f.SetInt("body-chars", 5)
	})
	if got.err != nil {
		t.Fatalf("activity --lossy-body --body-chars 5: %v", got.err)
	}
	if !strings.Contains(got.stdout, `lossy="true" truncated="true"`) {
		t.Errorf("a cut lossy body does not say both:\n%s", got.stdout)
	}
}

// TestLossyBodyIsRefusedBesideRawBody: one asks for the document exactly and
// the other for markdown that is not, so either answer ignores a flag.
func TestLossyBodyIsRefusedBesideRawBody(t *testing.T) {
	for _, tc := range []struct {
		command string
		args    []string
		set     func(registry.Flags)
	}{
		{"issue.get", []string{"ENG-1"}, nil},
		{"issue.comment.list", []string{"ENG-1"}, nil},
		{"issue.worklog.list", []string{"ENG-1"}, nil},
		{"issue.activity", nil, func(f registry.Flags) { f.SetString("since", "-1d") }},
	} {
		t.Run(tc.command, func(t *testing.T) {
			cmd, ok := registry.Lookup(tc.command)
			if !ok {
				t.Fatalf("%s is not registered", tc.command)
			}
			flags := registry.NewFlags()
			setLossy(flags)
			flags.SetBool("raw-body", true)
			if tc.set != nil {
				tc.set(flags)
			}
			err := cmd.Validate(t.Context(), &registry.Invocation{Args: tc.args, Flags: flags})
			if code := errs.Coerce(err).Code; code != "LOSSY_BODY_AND_RAW_BODY" {
				t.Fatalf("code = %q (%v), want LOSSY_BODY_AND_RAW_BODY", code, err)
			}
			if errs.ExitOf(err) != exitcode.Usage {
				t.Errorf("exit %v, want 2", errs.ExitOf(err))
			}
		})
	}
}

// TestLossyBodyIsRefusedBesideRawField: --raw-field writes a field's stored
// bytes, so a flag about how a body is converted has nothing to act on, and
// the refusal names it with the others.
func TestLossyBodyIsRefusedBesideRawField(t *testing.T) {
	cmd, _ := registry.Lookup("issue.get")
	flags := registry.NewFlags()
	setLossy(flags)
	flags.SetString("raw-field", "description")
	err := cmd.Validate(t.Context(), &registry.Invocation{Args: []string{"ENG-1"}, Flags: flags})
	e := errs.Coerce(err)
	if e.Code != "RAW_FIELD_ALONE" {
		t.Fatalf("code = %q (%v), want RAW_FIELD_ALONE", e.Code, err)
	}
	if !strings.Contains(e.Detail, "--lossy-body") {
		t.Errorf("the refusal does not name --lossy-body: %q", e.Detail)
	}
}
