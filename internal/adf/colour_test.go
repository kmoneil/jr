package adf_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/adf"
	"github.com/kmoneil/jr/internal/errs"
)

// Issue 337: a Cloud template colours its headings, markdown had no spelling
// for a colour, and both obvious spellings reached Jira as the characters at
// exit 0. The spelling is wiki markup's, {color:#0747a6}text{color}, read by
// FromMarkdown and written by ToMarkdown, so a coloured body is a round trip.

// TestTheIssueTemplateHeadingIsBuilt is the issue's own probe: a level-3
// heading in the template's colour is a heading whose text carries the mark,
// not a heading whose text is the macro.
func TestTheIssueTemplateHeadingIsBuilt(t *testing.T) {
	doc, err := adf.FromMarkdown("### {color:#0747a6}User Story{color}")
	if err != nil {
		t.Fatalf("FromMarkdown: %v", err)
	}
	got, err := json.Marshal(doc.Content)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `[{"type":"heading","attrs":{"level":3},"content":[{"type":"text",` +
		`"text":"User Story","marks":[{"type":"textColor","attrs":{"color":"#0747a6"}}]}]}]`
	if string(got) != want {
		t.Errorf("built\n%s\nwant\n%s", got, want)
	}
}

// TestColouredMarkdownSurvivesTheRoundTrip holds the spelling to the property
// the write subset is defined by. Each case is markdown ToMarkdown writes, so
// it has to come back as itself.
func TestColouredMarkdownSurvivesTheRoundTrip(t *testing.T) {
	for _, md := range []string{
		"### {color:#0747a6}User Story{color}",
		// Jira keeps the case it was sent, so the writer does too.
		"{color:#FF5630}upper{color} and {color:#ff5630}lower{color}",
		// A colour is outermost, so emphasis inside it flanks a letter.
		"a{color:#0747a6}**bold**{color}b",
		"{color:#0747a6}*em* and ~~gone~~{color}",
		// A link inside a colour, which a link-shaped spelling could not hold.
		"{color:#0747a6}[the docs](https://example.invalid/x){color}",
		// Whitespace stays inside, because braces have no flanking rules and
		// the colour is on those characters in Jira.
		"x{color:#0747a6} spaced {color}y",
		// Two colours flush against each other are two spans.
		"{color:#0747a6}a{color}{color:#36b37e}b{color}",
		// A colour across a hard break is a span either side of it.
		"{color:#0747a6}one{color}\\\n{color:#0747a6}two{color}",
		"- {color:#0747a6}item{color}",
		"> {color:#0747a6}quoted{color}",
		"| {color:#0747a6}head{color} |\n| --- |\n| {color:#0747a6}cell{color} |",
		// The characters of a token, as text, beside a colour.
		"\\{color} and {color:#0747a6}\\{color:#123456}{color}",
	} {
		t.Run(md, func(t *testing.T) {
			// Literal text round-trips too, so the property alone would pass a
			// reader that read no colour at all. Each case holds one.
			doc, err := adf.FromMarkdown(md)
			if err != nil {
				t.Fatalf("FromMarkdown: %v", err)
			}
			if encoded, _ := json.Marshal(doc); !strings.Contains(string(encoded), `"textColor"`) {
				t.Fatalf("no colour was built:\n%s", encoded)
			}
			roundTrip(t, md)
		})
	}
}

// TestTheTokensAsTextAreEscaped: a Cloud body holding the characters of either
// token, as somebody quoting wiki markup in a description does, is written
// with the brace escaped and reads back as the same characters.
func TestTheTokensAsTextAreEscaped(t *testing.T) {
	cases := []struct{ text, want string }{
		{"use {color:red}x{color} on Data Center", `use \{color:red}x\{color} on Data Center`},
		// Every other brace is text and stays unescaped: a JSON sample is the
		// common case, and a backslash in it would be noise.
		{`{"a": {"b": 1}} and {colour} and {colors}`, `{"a": {"b": 1}} and {colour} and {colors}`},
		{"{color", "{color"},
	}
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			doc := para(`{"type":"text","text":` + quoteJSON(c.text) + `}`)
			got, err := convert(t, doc)
			if err != nil {
				t.Fatalf("ToMarkdown: %v", err)
			}
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			back, err := adf.FromMarkdown(got)
			if err != nil {
				t.Fatalf("FromMarkdown of its own output: %v", err)
			}
			if text := back.Content[0].Content[0].Text; text != c.text || len(back.Content[0].Content) != 1 {
				t.Errorf("read back %+v, want the text %q", back.Content[0].Content, c.text)
			}
		})
	}
}

// TestATokenInACodeSpanIsCode: a code span is verbatim on both sides, so the
// characters need no escape there and are not a colour.
func TestATokenInACodeSpanIsCode(t *testing.T) {
	roundTrip(t, "write `{color:#0747a6}x{color}` on Data Center")

	// The closer inside the code span is skipped, so the colour runs to the
	// last one and holds the code span, which is refused as code beside a
	// colour. Had the closer in the code span closed it, the last {color}
	// would be a closer alone, and the refusal would say so instead.
	_, err := adf.FromMarkdown("{color:#0747a6}a `}{color}` b{color}")
	if e := errs.Coerce(err); e == nil || !strings.Contains(e.Message, "textColor on inline code") {
		t.Fatalf("got %v, want the colour to run past the code span", err)
	}
}

// TestAColourOnInlineCodeIsRefused: Cloud refuses code beside a colour with a
// 400 that names nothing (measured 2026-12-15), so it is refused here naming
// the line.
func TestAColourOnInlineCodeIsRefused(t *testing.T) {
	_, err := adf.FromMarkdown("{color:#0747a6}`x()`{color}")
	if e := errs.Coerce(err); e == nil || e.Code != "MARKDOWN_UNSUPPORTED" ||
		!strings.Contains(e.Message, "textColor on inline code") {
		t.Fatalf("got %v, want MARKDOWN_UNSUPPORTED naming code beside a colour", err)
	}
}

// TestAColourJiraCannotStoreIsRefused: each is markdown that used to reach
// Jira as its characters, and each is now refused naming what is wrong, never
// guessed at and never kept as text.
func TestAColourJiraCannotStoreIsRefused(t *testing.T) {
	cases := []struct{ name, md, says string }{
		// Measured: Cloud refuses each of these values with a 400.
		{"a colour name", "{color:red}x{color}", `the colour "red"`},
		{"three hex digits", "{color:#fff}x{color}", `the colour "#fff"`},
		{"eight hex digits", "{color:#0747a6ff}x{color}", `the colour "#0747a6ff"`},
		{"an empty colour", "{color:}x{color}", `the colour ""`},
		{"a space in the colour", "{color: #0747a6}x{color}", `the colour " #0747a6"`},
		{"an opener with no brace", "{color:#0747a6 x", "no closing brace"},
		{"never closed", "### {color:#0747a6}User Story", "never closed"},
		{"a closer alone", "User Story{color}", "closes no colour"},
		// Measured: given two colours on one character Cloud keeps the first
		// and answers 204, so the second would be lost at exit 0.
		{"a colour inside a colour", "{color:#0747a6}a {color:#ff5630}b{color} c{color}", "inside coloured text"},
		{"around nothing", "a{color:#0747a6}{color}b", "around nothing"},
		{"around a mention", "{color:#0747a6}[@Ada](jira-user:1){color}", "a colour around a mention"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := adf.FromMarkdown(c.md)
			e := errs.Coerce(err)
			if e == nil || e.Code != "MARKDOWN_UNSUPPORTED" {
				t.Fatalf("got %v, want MARKDOWN_UNSUPPORTED", err)
			}
			if !strings.Contains(e.Message, c.says) {
				t.Errorf("message %q does not say %q", e.Message, c.says)
			}
			if e.Detail != "line 1" {
				t.Errorf("detail = %q, want the line", e.Detail)
			}
		})
	}
}

// TestAnEscapedTokenIsText: the way out the refusals name.
func TestAnEscapedTokenIsText(t *testing.T) {
	doc, err := adf.FromMarkdown(`\{color:red}x\{color}`)
	if err != nil {
		t.Fatalf("FromMarkdown: %v", err)
	}
	if got := doc.Content[0].Content; len(got) != 1 || got[0].Text != "{color:red}x{color}" || len(got[0].Marks) != 0 {
		t.Errorf("built %+v, want the characters as text", got)
	}
}

// TestAColourMarkdownCannotSpellIsKeptAsTheDocument: Jira Cloud stores no
// colour but a hex one today, so this is a document from a day it does. The
// writer refuses it rather than write markdown its own reader refuses, so the
// body comes back as the document, exact.
func TestAColourMarkdownCannotSpellIsKeptAsTheDocument(t *testing.T) {
	_, err := convert(t, para(`{"type":"text","text":"x","marks":[`+
		`{"type":"textColor","attrs":{"color":"red"}}]}`))
	if e := errs.Coerce(err); e == nil || e.Code != adf.UnrepresentableCode ||
		!strings.Contains(e.Message, `the colour "red"`) {
		t.Fatalf("got %v, want %s naming the colour", err, adf.UnrepresentableCode)
	}
}
