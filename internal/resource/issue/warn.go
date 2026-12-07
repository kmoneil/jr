package issue

import (
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
)

// BodyKeptCode is the warning a command writes for each Cloud body it reports
// as the document Jira sent because markdown cannot hold it.
//
// The record says so too, with format="adf" on the body. The warning is for
// the caller who asked for markdown and did not expect to have to look, and it
// says why, which the record cannot.
const BodyKeptCode = "BODY_KEPT_AS_ADF"

// warn emits a structured diagnostic on stderr. stdout carries the result and
// nothing else, so this can never reach it.
//
// It is in an untagged file because the read verbs warn too. It sat in write.go
// while the only warning in this package was the one about a possible duplicate
// create, which is a mutation and compiled out of a reader build along with it.
func warn(inv *registry.Invocation, code, message string) {
	if inv.Stderr == nil {
		return
	}
	_ = render.WriteWarning(inv.Stderr, code, message, inv.Format)
}

// warnFor binds this invocation's stderr and format into a sink the request
// builders can call without being handed the invocation itself.
//
// Untagged for the reason warn is: the read verbs say when a body was kept as
// the document, and a reader build has those.
func warnFor(inv *registry.Invocation) func(code, message string) {
	return func(code, message string) { warn(inv, code, message) }
}

// sayKept warns that the body named by owner is reported as the document
// rather than as markdown, quoting the conversion's refusal. why is nil for a
// body that converted, which says nothing.
//
// It is called where a record is written rather than where it is decoded,
// because `issue activity` decodes bodies its filters then discard, and a
// warning about a body that is not in the answer would send somebody looking
// for it.
func sayKept(say func(code, message string), owner string, why *errs.Error) {
	if why == nil || say == nil {
		return
	}
	message := owner + ` is reported as the document Jira sent, format="adf": ` +
		why.Message
	if why.Detail != "" {
		message += ", " + why.Detail
	}
	say(BodyKeptCode, message)
}

// sayKeptIssue warns for every body an issue's record carries: the
// description, and each comment of a thread --with-comments inlined.
func sayKeptIssue(say func(code, message string), i Issue) {
	sayKept(say, "the description of "+i.Key, i.descriptionKept)
	for _, c := range i.Thread {
		sayKept(say, commentOwner(i.Key, c.ID), c.kept)
	}
}

// commentOwner names a comment in a warning. The issue is part of the name
// because a feed or a listing mixes comments from many.
func commentOwner(key, id string) string { return "comment " + id + " on " + key }

// worklogOwner names a worklog's note in a warning.
func worklogOwner(key, id string) string {
	return "the note on worklog " + id + " of " + key
}
