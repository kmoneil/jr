package adf_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/adf"
	"github.com/kmoneil/jr/internal/errs"
)

// lossy parses a document and converts it with the marks markdown cannot hold
// dropped, the path a body takes under --lossy-body.
func lossy(t *testing.T, doc string) (string, adf.Dropped, error) {
	t.Helper()
	parsed, err := adf.Parse([]byte(doc))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return adf.ToLossyMarkdown(parsed)
}

// paraNode is a paragraph node for a test that builds a document of several
// blocks; para wraps its paragraph in a document of its own.
func paraNode(content string) string {
	return `{"type":"paragraph","content":[` + content + `]}`
}

// markdownlessMarks is every mark the lossy conversion drops, each as the mark
// object a text node carries. It is the list leaf refuses by name, and the test
// below holds the two together: a mark added to one and not the other fails.
var markdownlessMarks = map[string]string{
	"underline":       `{"type":"underline"}`,
	"subsup":          `{"type":"subsup","attrs":{"type":"sup"}}`,
	"backgroundColor": `{"type":"backgroundColor","attrs":{"color":"#fedec8"}}`,
	"alignment":       `{"type":"alignment","attrs":{"align":"center"}}`,
	"indentation":     `{"type":"indentation","attrs":{"level":1}}`,
	"annotation":      `{"type":"annotation","attrs":{"id":"a1","annotationType":"inlineComment"}}`,
	"border":          `{"type":"border","attrs":{"size":1,"color":"#091e4224"}}`,
}

// TestEveryMarkMarkdownCannotHoldIsDroppedAndCounted is issue 315's flag at the
// converter: each mark ToMarkdown refuses by name converts here, keeps the
// text it sat on, and is counted under its own type.
func TestEveryMarkMarkdownCannotHoldIsDroppedAndCounted(t *testing.T) {
	for name, mark := range markdownlessMarks {
		t.Run(name, func(t *testing.T) {
			doc := para(`{"type":"text","text":"kept","marks":[` + mark + `]}`)
			if _, err := convert(t, doc); errs.Coerce(err).Code != adf.UnrepresentableCode {
				t.Fatalf("ToMarkdown did not refuse %s, so dropping it is not the "+
					"exception this conversion exists for: %v", name, err)
			}
			got, dropped, err := lossy(t, doc)
			if err != nil {
				t.Fatalf("ToLossyMarkdown refused: %v", err)
			}
			if got != "kept" {
				t.Errorf("got %q, want the text the mark sat on", got)
			}
			if dropped.Marks[name] != 1 || len(dropped.Marks) != 1 {
				t.Errorf("dropped = %v, want %s x1", dropped.Marks, name)
			}
			if dropped.First != "doc > paragraph > text" {
				t.Errorf("first = %q", dropped.First)
			}
		})
	}
}

// textColor is the mark a template's headings carry. It is not dropped: since
// issue 337 markdown spells it, and a mark that can be written is kept.
const textColor = `{"type":"textColor","attrs":{"color":"#0747a6"}}`

// TestTheMarksMarkdownCanHoldSurviveTheDrop: bold and a colour, a link and a
// code span, on the same text as a mark that is dropped, are written as
// ToMarkdown writes them.
func TestTheMarksMarkdownCanHoldSurviveTheDrop(t *testing.T) {
	doc := para(`{"type":"text","text":"bold","marks":[{"type":"strong"},` +
		textColor + `,` + markdownlessMarks["subsup"] + `]},{"type":"text","text":" "},` +
		`{"type":"text","text":"link","marks":[{"type":"link","attrs":` +
		`{"href":"https://example.invalid/x"}},` + markdownlessMarks["underline"] + `]},` +
		`{"type":"text","text":" "},{"type":"text","text":"x()","marks":[{"type":"code"},` +
		markdownlessMarks["backgroundColor"] + `]}`)
	got, dropped, err := lossy(t, doc)
	if err != nil {
		t.Fatalf("ToLossyMarkdown: %v", err)
	}
	if want := "{color:#0747a6}**bold**{color} [link](https://example.invalid/x) `x()`"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if want := "backgroundColor x1, subsup x1, underline x1"; dropped.Summary() != want {
		t.Errorf("summary = %q, want %q", dropped.Summary(), want)
	}
}

// TestAColourIsWrittenNotDropped: issue 315's motivating story, a heading in a
// template's colour, converts with the flag exactly as it does without it, and
// the flag reports dropping nothing, so the body is not labelled lossy.
func TestAColourIsWrittenNotDropped(t *testing.T) {
	doc := wrap(`{"type":"heading","attrs":{"level":3},"content":[{"type":"text",` +
		`"text":"User Story","marks":[` + textColor + `]}]}`)
	want, err := convert(t, doc)
	if err != nil {
		t.Fatalf("ToMarkdown: %v", err)
	}
	got, dropped, err := lossy(t, doc)
	if err != nil {
		t.Fatalf("ToLossyMarkdown: %v", err)
	}
	if got != want || got != "### {color:#0747a6}User Story{color}" || dropped.Any() {
		t.Errorf("got %q dropping %v, want %q dropping nothing", got, dropped.Marks, want)
	}
}

// TestADocumentWithNothingToDropConvertsExactly: the flag costs a document
// that markdown holds nothing, and says it dropped nothing.
func TestADocumentWithNothingToDropConvertsExactly(t *testing.T) {
	doc := wrap(`{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Title"}]},` +
		paraNode(`{"type":"text","text":"plain","marks":[{"type":"em"}]}`))
	want, err := convert(t, doc)
	if err != nil {
		t.Fatalf("ToMarkdown: %v", err)
	}
	got, dropped, err := lossy(t, doc)
	if err != nil {
		t.Fatalf("ToLossyMarkdown: %v", err)
	}
	if got != want || dropped.Any() {
		t.Errorf("got %q dropping %v, want %q dropping nothing", got, dropped.Marks, want)
	}
}

// TestOnlyMarksAreDropped holds the line the flag draws. A mark this converter
// has never heard of may carry an address the way a link does, and a merged
// cell or a layout is content rather than how it looked, so each is refused
// with the caller's leave as it is without it, and names itself rather than
// the highlight beside it.
func TestOnlyMarksAreDropped(t *testing.T) {
	coloured := `{"type":"text","text":"c","marks":[` + markdownlessMarks["backgroundColor"] + `]}`
	cases := []struct {
		name, adf, says string
	}{{
		name: "a mark this converter has never heard of",
		adf:  para(coloured + `,{"type":"text","text":"x","marks":[{"type":"sparkle"}]}`),
		says: `"sparkle" mark`,
	}, {
		name: "a merged table cell",
		adf: wrap(paraNode(coloured) + `,{"type":"table","content":[
			{"type":"tableRow","content":[
				{"type":"tableHeader","attrs":{"colspan":2},"content":[
					{"type":"paragraph","content":[{"type":"text","text":"wide"}]}]}]}]}`),
		says: "spanning",
	}, {
		name: "a two-column layout",
		adf: wrap(paraNode(coloured) + `,{"type":"layoutSection","content":[` +
			`{"type":"layoutColumn","attrs":{"width":50},"content":[]}]}`),
		says: "multi-column",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, dropped, err := lossy(t, tc.adf)
			e := errs.Coerce(err)
			if e == nil || e.Code != adf.UnrepresentableCode {
				t.Fatalf("got %v, want %s", err, adf.UnrepresentableCode)
			}
			if !strings.Contains(e.Message, tc.says) {
				t.Errorf("the refusal does not name %q: %s", tc.says, e.Message)
			}
			if dropped.Any() {
				t.Errorf("a refusal reported drops: %v", dropped.Marks)
			}
		})
	}
}

// TestTheDocumentPassedInIsNotChanged: a body converted lossily may still be
// reported as the document when the conversion refuses, and that document
// has to be the one Jira sent, underline and all.
func TestTheDocumentPassedInIsNotChanged(t *testing.T) {
	raw := wrap(`{"type":"heading","attrs":{"level":3},"content":[{"type":"text",` +
		`"text":"User Story","marks":[` + markdownlessMarks["underline"] + `]}]}`)
	parsed, err := adf.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	before, _ := json.Marshal(parsed)
	if _, _, err := adf.ToLossyMarkdown(parsed); err != nil {
		t.Fatalf("ToLossyMarkdown: %v", err)
	}
	after, _ := json.Marshal(parsed)
	if string(before) != string(after) {
		t.Errorf("the document changed:\nbefore %s\nafter  %s", before, after)
	}
}

// TestFirstIsTheFirstMarkDroppedInDocumentOrder names the place a reader goes
// looking, so it is the earliest in the document, not the deepest or the last.
func TestFirstIsTheFirstMarkDroppedInDocumentOrder(t *testing.T) {
	doc := wrap(`{"type":"heading","attrs":{"level":3},"content":[{"type":"text",` +
		`"text":"Story","marks":[` + markdownlessMarks["backgroundColor"] + `]}]},` +
		`{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableHeader",` +
		`"content":[{"type":"paragraph","content":[{"type":"text","text":"h","marks":[` +
		markdownlessMarks["underline"] + `]}]}]}]}]}`)
	got, dropped, err := lossy(t, doc)
	if err != nil {
		t.Fatalf("ToLossyMarkdown: %v", err)
	}
	if dropped.First != "doc > heading > text" {
		t.Errorf("first = %q, want the heading", dropped.First)
	}
	if want := "### Story\n\n| h |\n| --- |"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
