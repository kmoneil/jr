# Workflows

Multi-step procedures. Each one is written as the sequence to run, with the
failure that makes the sequence necessary.

## Contents

- [Getting a complete result set](#getting-a-complete-result-set)
- [Resuming an interrupted run](#resuming-an-interrupted-run)
- [Bulk changes across a query](#bulk-changes-across-a-query)
- [Transitioning an issue](#transitioning-an-issue)
- [Several changes to one issue](#several-changes-to-one-issue)
- [Running a sprint](#running-a-sprint)
- [Filing an issue safely](#filing-an-issue-safely)
- [Editing something you read first](#editing-something-you-read-first)
- [Working from a script or CI](#working-from-a-script-or-ci)
- [Charting a result](#charting-a-result)

## Getting a complete result set

`--limit` defaults to 50. A query with more matches than that returns 50 rows,
warns on stderr, and **exits 3**. The rows look like a complete answer.

```console
jr issue list --project ENG --status 'In Progress' --limit all --max-requests 50
```

`--limit all` exhausts the set. `--max-requests` bounds how long that can take;
exceeding it truncates and exits 3 with a resume token rather than running for an
hour against a 40,000-issue project.

`--limit all` with no filter at all is refused with `UNCONSTRAINED_QUERY`. Scope
it, or pass `--all-projects` if a whole-instance sweep is what you mean.

Before reporting a count, confirm one of the three truncation signals says you
have everything: exit 0, `complete="true"` in the envelope, or no
`RESULT_TRUNCATED` warning on stderr.

## Resuming an interrupted run

Exit 3 always carries an opaque `next-page-token` in the stderr warning.

```console
jr issue list --project ENG --limit 50
# exit 3; stderr carries RESULT_TRUNCATED and a token

jr issue list --project ENG --limit 50 --page-token <token>
```

The token encodes the deployment it was minted against, so a Cloud token is
refused against Data Center rather than silently read as offset zero. Do not
construct one, and do not try to convert it to an offset: there is no offset
flag, by design, because an offset shifts when a row is inserted above it and a
long run then skips or repeats while reporting itself complete.

## Bulk changes across a set

`issue edit`, `issue move` and `issue assign` take several keys only through
a plan, and that is the only path to a bulk write. `--plan-out <file>` sends
nothing and writes a document: one row per issue, each carrying its own
baseline and an idempotency key, with the change written once because a plan
applies one change to many issues. On move and assign, every argument before
the last is a key and the last is the transition or the assignee. Read the
document, then `--apply <file>` with the same verb. The document is the
preview: `--dry-run` beside `--apply` is refused rather than read.

```console
jr issue edit ENG-101 ENG-102 ENG-103 --add-label triaged --plan-out plan.xml
jr issue move ENG-104 ENG-105 ENG-106 Done --plan-out close.xml
jr issue assign ENG-104 ENG-105 'Ada Lovelace' --plan-out hand-off.xml
jr issue edit --apply plan.xml
```

A move plan resolves the transition against each row's own workflow and
records the id, or the reason there is none: a blocked row is reported
`TRANSITION_UNAVAILABLE` at apply with nothing sent for it. The assignee is
resolved once, when the plan is built, so the plan means the same person
whenever it runs.

Every row is attempted. Each is reported `applied`, `skipped` or `failed` with
its own error code, and a row somebody changed since the plan was built is
refused with nothing sent while the rest still go through. The exit is whatever
stopped the rows that failed, so exit 7 means somebody moved a ticket and exit 8
means you are being throttled.

Running the same apply again is the resume, and there is no flag for it: a row
that already landed is skipped, because that is what its idempotency key means.
An interrupted run is finished by running it again.

The cap is fifty rows, which is about how much a person reads rather than what
the API can carry, and a plan applies one change to every row. A different
change per row is a second plan.

## Bulk changes a plan cannot express

For a set a plan does not fit, loop, and let the exit codes stop you.

Rehearse first. Read the set before changing it:

```console
jr issue list --jql 'status = "In Review" AND updated < -30d' --limit all
```

Then run the loop, stopping on the first failure:

```bash
set -euo pipefail
jr issue list --label needs-triage --limit all | tail -n +2 | cut -f1 |
  while read -r key; do
      echo "labelling $key" >&2
      jr issue edit "$key" --add-label triaged
  done
```

`--limit all` is load-bearing. Without it the loop processes the first 50 and the
exit 3 arrives from a command whose output already flowed into the pipe.

For anything irreversible, swap the mutating command for its `--dry-run` and read
what it would send before running it for real.

## Transitioning an issue

Transition names are per-issue and per-status. What an issue offers depends on
where it is right now, which is why transitions are never cached.

```console
jr meta transitions ENG-101          # what this issue can do, right now
jr issue move ENG-101 'Close Issue' --resolution 'Done' --dry-run
jr issue move ENG-101 'Close Issue' --resolution 'Done'
```

`UNKNOWN_TRANSITION` lists every transition the issue actually offers, with ids
and destinations. A move missing from that list is far more often blocked from
the current status than misspelled, so read the list before assuming a typo.

`--resolution` is resolved against that transition's own screen, by name in any
case or by id, and the site's spelling is what is sent. `UNKNOWN_RESOLUTION`
lists what the screen offers. `TRANSITION_TAKES_NO_RESOLUTION` means the
transition has no resolution field, which on a default workflow is true of
every transition: move it without one.

## Several changes to one issue

A comment, a field and a transition are three commands, and a failure at the
second leaves the issue half done with nothing saying so. Plan them as one
sequence instead: each step is the command line it would have been, as JSON.

```console
jr issue sequence ENG-101 --plan-out close.xml --steps \
  '[["issue","comment","add","ENG-101","Shipped."],["issue","edit","ENG-101","--field","Story Points=1"],["issue","move","ENG-101","Done"]]'
jr issue sequence --apply close.xml --dry-run   # what will be sent; sends nothing
jr issue sequence --apply close.xml
```

- **Read the plan before applying it.** Planning dry-runs every step and checks
  permissions, the edit screen (Data Center), the assignee and the sprint; a
  plan that could not run is refused naming every bad step, and no file is
  written.
- **A partial apply exits with the failing step's code** and its document, on
  stdout, says which steps were `applied`, which `failed`, and which were
  `not-attempted`. Report that, not "it failed". Re-running the same
  `--apply` resumes: steps already done are `skipped`.
- `STALE_WRITE` or `PLAN_DRIFTED` from `--apply` means the issue or the site
  moved since planning. Plan again; never edit the plan file.
- One `issue move` at most, first or last. Last closes (fields, then the move);
  first reopens (the move, then the fields, which a closed status may refuse).
  After a first move, each later step's checks read `after step 1: ...`: they
  run once the move lands, and one that fails stops the run with the issue
  moved and nothing else sent. Re-apply the same file once fixed.
- No global flags, `--dry-run` or
  `--if-unchanged` inside a step: the sequence decides those. Steps change only
  the sequence's issue. Over MCP there is no stdin, so give `--steps` inline or
  `--steps-file` a path, never `--steps-file -`.

## Running a sprint

The id you need at every step is the one `sprint create` reports.

```console
jr sprint create "Sprint 14" --board 42 \
    --start 2026-08-17T09:00:00Z --end 2026-08-31T09:00:00Z \
    --goal "Ship the importer"
jr sprint add 1002 ENG-101 ENG-102
jr sprint start 1002
jr sprint close 1002 --yes
```

Dates are RFC 3339. A bare `2026-08-17` is refused: it names no time and no zone,
and `jr` will not choose one.

Scripting it, where the id is the only thing you need out of the create. A single
record in TSV is a field/value table rather than a row, so the id is a lookup by
name and not a column:

```bash
id=$(jr sprint create "Sprint 14" --board 42 --format tsv |
     awk -F'\t' '$1 == "@id" { print $2 }')
```

`sprint close` returns every unfinished issue to the backlog and no API reopens a
closed sprint. It needs `--yes` and a build carrying the `admin` tag.

**`sprint = <id>` is not a test of current membership.** Jira's Sprint field
records every sprint an issue has ever been in, so a finished sprint answers with
everything that was ever in it, including what was carried out at close.

## Filing an issue safely

```console
jr issue create --type Bug --summary "..." --dry-run
jr issue create --type Bug --summary "..." --idempotency-key "$(uuidgen)"
```

`--dry-run` prints the exact request, body included, and sends nothing.

`--idempotency-key` is what makes a retry safe. Without one, a create that timed
out after Jira processed it becomes two issues when you retry. With one, a
repeat after a run that finished returns the original result marked
`replayed="true"` and exit 0, and a repeat after `OUTCOME_UNKNOWN`, when nobody
knows whether the first attempt landed, is refused as `IDEMPOTENT_IN_FLIGHT`
until the claim goes stale: check first. Generate the key before the first
attempt and reuse it on every retry of that same logical create.

## Editing something you read first

If your edit is computed from a read, the issue may have moved between the two.

The precondition token comes from the `precondition` attribute of `jr issue get`
or of a row of `jr issue list --precondition`, or from the `next-precondition`
a write reports under `--precondition`. It is opaque, so there is nothing to
assemble by hand.

```console
jr issue get ENG-101 --format json | jq -r '.issue.precondition'
jr issue edit ENG-101 --priority High --if-unchanged eyJkIjoiY2xvdWQi...
```

`--if-unchanged` reads the issue, compares, and refuses a changed one with
`STALE_WRITE` at exit 7 having sent nothing. It is a read-compare with a window
one round trip wide, not an atomic compare-and-swap, and its output says
`method="read-compare"` rather than implying the stronger promise.

On exit 7 the remedy is a loop, not a retry. Read the issue **again**, get a
fresh precondition, decide again against what it says now (the change you were
about to make may no longer be the one you want), and write with the second
token. Retrying with the same precondition fails identically every time, because
it describes a version of the issue that no longer exists.

`updated` moves for any change, including a comment somebody added, so this can
refuse a write that would not actually have collided. That is deliberate: the
alternative is deciding which changes count, and getting that wrong loses an edit
silently. On Cloud a watch moves it too. Comments and watches are not in the
changelog, so `issue history` cannot show that a change was yours.

Do not drop the flag to force the write through.

### Two guarded writes to one issue

A write moves `updated`, so the token it was guarded by is stale once it lands.
Ask the first write for the next one with `--precondition`, and pass that on:

```console
p=$(jr issue get ENG-101 --format json | jq -r '.issue.precondition')
p=$(jr issue move ENG-101 Open --if-unchanged "$p" --precondition \
      --format json | jq -r '.issue["next-precondition"]')
jr issue edit ENG-101 --summary 'Reopened: ...' --if-unchanged "$p"
```

It costs one read after the write, the same read an `issue get` would make,
and it has the same window: a change landing between the write and that read,
such as an automation rule the move fired, is inside the token. Where the
writes are all changes to one issue that can be planned together,
`issue sequence` is the better shape: one reviewed plan, one baseline.

Your own attachment, comment or worklog is a change too, and each of those
writes takes `--if-unchanged` and `--precondition`. The token is on the element
the write reports, so read it from `.attachment`, `.comment` or `.worklog`:

```console
p=$(jr issue get ENG-101 --format json | jq -r '.issue.precondition')
p=$(jr issue attachment upload ENG-101 ./repro.py --if-unchanged "$p" \
      --precondition --format json | jq -r '.attachment["next-precondition"]')
jr issue edit ENG-101 --description-file desc.txt --if-unchanged "$p"
```

Guard the first write as well as asking it for the token. A token read after
an unguarded write includes whatever changed between your read and that write,
which is the change the guard on the next one was there to catch.

**A description edit has an exact round trip.** `issue get --raw-field
description` writes the stored bytes alone (no envelope, no added newline),
and `issue edit --description-file <path>` sends a file's exact bytes back,
`-` meaning stdin, so nothing passes through `"$(cat f)"`, which eats the
trailing newline. The precondition still comes from a plain `issue get`: a
raw read emits no document to carry one.

The same pair seeds a ticket from a template issue: `--raw-field` the
template's description to a file, then `issue create --description
"$(cat template.wiki)"`. A scaffold does not miss the trailing newline the
substitution eats; where bytes must survive exactly, create and then
`issue edit --description-file`. On Cloud `--raw-field description` refuses
(`FIELD_NOT_TEXT`, a document is not text): read the template with
`--format json`, take `.issue.description.text`, and create with
`--body-format markdown`, which turns its `{color:#0747a6}...{color}` headings
back into the template's colours. If `.issue.description.format` is `adf`, the
template holds something markdown cannot, and the text goes back in with
`--body-format adf`.

## Working from a script or CI

Everything comes from the environment. No login step, no config file:

```bash
export JIRA_SITE=your-company.atlassian.net
export JIRA_EMAIL=ci@company.com          # Cloud only
export JIRA_API_TOKEN="$JIRA_TOKEN"
export JIRA_FORMAT=json
export JIRA_READONLY=1                    # if the job only reads
```

On Data Center, **leave `JIRA_EMAIL` unset**. A token with a user beside it is
sent as HTTP Basic; a token alone is sent as a bearer token. A default Jira 11
refuses Basic outright with `AUTH_SCHEME_REFUSED` at exit 4 on the first request.
The variable that makes it work is the one you leave out.

Branch on the exit code, not on the output:

```bash
if ! out=$(jr issue list --jql 'labels = release-blocker' --limit all); then
    status=$?
    case $status in
        3) echo "truncated; widen --limit" >&2 ;;
        4) echo "credentials rejected" >&2 ;;
        *) echo "jr failed with $status" >&2 ;;
    esac
    exit $status
fi
```

`set -e` alone is not enough: exit 3 means *success, truncated*, and whether that
is acceptable is a decision for the job rather than a generic failure to inherit.

## Charting a result

Do not write a script to count, group, or bucket jr's output for a chart. Hand
the table to whatever draws it: a chart tool that reads a delimited file, a
spreadsheet, or SQL groups by a column and buckets dates by week or month
itself, and the same command answers the next question too.

1. Ask for the columns the chart needs with `--field`: `created`,
   `resolutiondate`, `issuetype`, `statusCategory`, a custom field by name. Read
   the header row before naming a column, because jr names some differently
   from their id: `--field issuetype` is the column `type`.
2. Keep the default `--format tsv`. JSON nests status, assignee, and labels as
   objects, which a tool that reads tables takes as one opaque value per row.
3. Write `--limit all` to a file and draw only on exit 0. Exit 3 is part of the
   set, and a chart of it is wrong without looking wrong.
4. Let the tool count:

```console
$ jr issue list --created-after -180d --field created --field issuetype \
      --limit all > created.tsv
$ chartshot csv created.tsv -x created --count --every month --by type -o created.png
```

`chartshot csv` needs 0.4.4 or later: earlier versions refuse a TSV with an
empty cell and leave out a month nothing fell in. Whatever tool draws it, a count
over time needs a period with nothing in it as a zero, and a SQL `GROUP BY`
leaves that period out, so a line drawn from it bridges the gap.

Time in a status, cycle time, and cumulative flow need transitions paired into
intervals, which jr does not do. Read them with
`jr issue activity --since <date> --kind transition`, and say in the answer that
the intervals were computed outside jr, from the transitions inside `--since`.
