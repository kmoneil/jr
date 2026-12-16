package issue

import (
	"context"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// countList answers --count for issue list: how many issues the query
// matches, exactly, on either deployment.
//
// Data Center's search reports a total, so the count is the zero-row search
// site.CountIssues already sends: one request, whatever the size. Cloud's only
// count is the approximate-count endpoint, documented as an estimate, and an
// estimate is the one answer this flag may not give. So on Cloud the count is
// the walk: every match read, a page of a hundred at a time, and counted here.
// It costs what `--limit all` costs in requests and a small part of it in
// bytes, because the search is sent naming no fields, and Cloud's search
// answers that with nothing but each issue's id (measured on the sandbox,
// 2026-12-16; naming `key` instead adds `self` and `expand` to every row).
//
// A walk the budget cuts short is refused rather than answered. A count of
// the rows read so far is a smaller number that looks exactly like the right
// one, and the flag exists because a count from this tool can be trusted.
func countList(ctx context.Context, inv *registry.Invocation) (registry.Count, error) {
	if inv.Jira == nil {
		return registry.Count{},
			errs.Runtime("NO_SESSION", "issue list has no connection to Jira")
	}
	conn, info, err := inv.Jira.Connect(ctx)
	if err != nil {
		return registry.Count{}, err
	}
	query := listQuery(inv)

	if info.Kind != site.Cloud {
		text, err := BuildQuery(query)
		if err != nil {
			return registry.Count{}, err
		}
		meta, err := inv.Jira.Metadata(ctx)
		if err != nil {
			return registry.Count{}, err
		}
		counted, err := meta.CountIssues(ctx, text)
		if err != nil {
			return registry.Count{}, err
		}
		if counted.Approximate {
			return registry.Count{}, errs.Runtime("APPROXIMATE_COUNT",
				"the count for this query is an estimate, which --count does not report")
		}
		return registry.Count{Matches: counted.Issues, Method: registry.CountMethodTotal}, nil
	}

	client := &Client{Transport: conn, Site: info}
	walked, err := client.ListStream(ctx, ListOptions{
		Query:    query,
		Limit:    registry.Limit{All: true},
		PageSize: inv.Flags.Int("page-size"),
	}, func([]Issue, int) error {
		// Nothing is kept: the count is the walk's own tally, and a
		// hundred-thousand-issue project should not be held in memory to
		// produce one number.
		return nil
	})
	if err != nil {
		return registry.Count{}, err
	}
	if !walked.Complete {
		return registry.Count{}, errs.New(exitcode.Partial, transport.BudgetExceededCode,
			"--max-requests ran out after %d of the walk's requests, with %d issues counted "+
				"and more to come", walked.Requests, walked.Fetched).
			WithDetail("Cloud has no exact count, so --count reads every match; a count " +
				"of part of them is not reported").
			WithRemedy("raise --max-requests, or narrow the query; `issue list --limit all " +
				"--explain-cost` sizes the walk")
	}
	if err := refuseNoRowsOverUnknownProject(ctx, inv, info, query.scope(), walked); err != nil {
		return registry.Count{}, err
	}
	return registry.Count{Matches: walked.Fetched, Method: registry.CountMethodWalk}, nil
}

// rowShapingFlags are issue list's flags that decide which rows come back, in
// what order, or what is in each. --count writes no row, so each of them
// beside it would be a flag accepted and then ignored, which is the silent
// no-op every other refusal in this command exists to prevent. --limit is the
// one that matters most: `--limit 10 --count` reads as "count, but stop at
// ten", and a count that stopped would be the wrong number.
//
// --page-size is not here. It tunes the transport, and a walk on Cloud has
// pages.
var rowShapingFlags = []string{
	"limit", "page-token", "sort", "order", "field", noContextFieldsFlag,
	urlFlagName, ageFlagName, preconditionFlagName, lossyBodyFlagName, withCommentsFlag,
}

// refuseRowFlagsBesideCount refuses a row-shaping flag given beside --count.
//
// A bool counts only when it is true. A tool call that fills every argument
// it was shown sends `url: false` meaning nothing, and that is not a request
// to shape anything.
func refuseRowFlagsBesideCount(inv *registry.Invocation) error {
	if !inv.Flags.Bool(registry.CountFlagName) {
		return nil
	}
	bools := map[string]bool{
		noContextFieldsFlag: true, urlFlagName: true, ageFlagName: true,
		preconditionFlagName: true, lossyBodyFlagName: true, withCommentsFlag: true,
	}
	for _, name := range rowShapingFlags {
		given := inv.Flags.WasSet(name)
		if bools[name] {
			given = inv.Flags.Bool(name)
		}
		if !given {
			continue
		}
		return errs.Usage("INVALID_USAGE",
			"--count answers with a number, and --%s shapes the rows it replaces", name).
			WithRemedy("drop --%s to count every match, or drop --count to get the rows", name)
	}
	return nil
}
