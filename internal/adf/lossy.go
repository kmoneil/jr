package adf

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// markdownless is every mark markdown has no spelling for that this package
// knows by name: the marks leaf refuses with a phrase of its own.
//
// It is the whole of what ToLossyMarkdown drops. A mark this package does not
// know is not in it, because a mark nobody here has read cannot be called
// presentation: it may carry an address the way a link does, so it is refused
// with or without the caller's leave, and the body comes back as the document.
//
// textColor left it when markdown gained a spelling for it (issue 337): a mark
// that can be written is never dropped, even by the caller's leave.
var markdownless = map[string]bool{
	"underline":       true,
	"subsup":          true,
	"backgroundColor": true,
	"alignment":       true,
	"indentation":     true,
	"annotation":      true,
	"border":          true,
}

// Dropped is what ToLossyMarkdown left out of a document.
type Dropped struct {
	// Marks counts the dropped marks by their ADF type: underline,
	// backgroundColor, and the rest of markdownless.
	Marks map[string]int
	// First is where the first dropped mark sat, written the way a refusal's
	// detail writes a place: doc > heading > text.
	First string
}

// Any reports whether anything was dropped. A document that held none of the
// marks converts exactly, and ToLossyMarkdown returns the text ToMarkdown
// would have.
func (d Dropped) Any() bool { return len(d.Marks) > 0 }

// Summary names the dropped marks with how many of each, in name order, so
// two runs over one document say it in the same words: "backgroundColor x3,
// underline x1".
func (d Dropped) Summary() string {
	parts := make([]string, 0, len(d.Marks))
	for _, name := range slices.Sorted(maps.Keys(d.Marks)) {
		parts = append(parts, name+" x"+strconv.Itoa(d.Marks[name]))
	}
	return strings.Join(parts, ", ")
}

// ToLossyMarkdown converts a document to markdown after dropping every mark on
// a text node that markdown has no spelling for, and returns what it dropped.
//
// It is the one exception to ToMarkdown's rule that a conversion is lossless or
// refused, and it exists only because a caller asked for it (issue 315). An
// issue template that colours its headings made every story it produced a
// document markdown could not hold, so each came back as the document, and the
// person who wanted to read one walked the ADF by hand. Measured on the story
// that raised it, sixty-eight kilobytes of document were three coloured
// headings away from fifteen kilobytes of markdown. Colour has a spelling of
// its own since issue 337, so that story now converts without this; an
// underline or a highlight still needs it.
//
// Only marks are dropped, and only from text, which is where leaf refuses them.
// The characters they sat on are all still there. Everything else markdown
// cannot hold, a merged table cell, a layout, a macro, an unknown mark, is
// refused exactly as ToMarkdown refuses it, because dropping one of those loses
// content rather than how it looked.
//
// The document passed in is not changed.
func ToLossyMarkdown(doc Node) (string, Dropped, error) {
	var dropped Dropped
	md, err := ToMarkdown(dropMarks(doc, "doc", &dropped))
	if err != nil {
		return "", Dropped{}, err
	}
	return md, dropped, nil
}

// dropMarks returns a copy of n with every markdownless mark taken off its text
// nodes, counting each in dropped. where is n's place, in the form blockList
// builds for its refusals.
func dropMarks(n Node, where string, dropped *Dropped) Node {
	if n.Type == "text" && len(n.Marks) > 0 {
		var kept []Mark
		for _, m := range n.Marks {
			if !markdownless[m.Type] {
				kept = append(kept, m)
				continue
			}
			if dropped.Marks == nil {
				dropped.Marks = map[string]int{}
				dropped.First = where
			}
			dropped.Marks[m.Type]++
		}
		n.Marks = kept
	}
	if len(n.Content) > 0 {
		content := make([]Node, len(n.Content))
		for i, child := range n.Content {
			content[i] = dropMarks(child, where+" > "+child.Type, dropped)
		}
		n.Content = content
	}
	return n
}
