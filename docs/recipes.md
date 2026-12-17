# Recipes

Worked examples for the things people actually do. Every one is copy-pasteable
once you have finished [getting-started.md](getting-started.md).

Commands are shown without `--project`, on the assumption your context has one.
Add `--project ENG` to any of them to override it for a single run.

- [Finding issues](#finding-issues)
- [Finding your own work](#finding-your-own-work)
- [Reading an issue](#reading-an-issue)
- [Creating and editing](#creating-and-editing)
- [Moving issues through a workflow](#moving-issues-through-a-workflow)
- [Comments, worklogs, and links](#comments-worklogs-and-links)
- [Sprints, epics, and boards](#sprints-epics-and-boards)
- [Custom fields](#custom-fields)
- [Exporting and piping](#exporting-and-piping)
- [Charts and metrics](#charts-and-metrics)
- [Bulk operations](#bulk-operations)
- [Working safely](#working-safely)
- [Scripting and CI](#scripting-and-ci)
- [Agents and MCP](#agents-and-mcp)
  - [Installing the skill](#installing-the-skill)

## Finding issues

```console
# Everything open in your default project
$ jr issue list --status 'To Do' --status 'In Progress'

# By type, by label
$ jr issue list --type Bug --label regression

# Excluding a label
$ jr issue list --type Bug --not-label wontfix

# Excluding statuses: everything still live
$ jr issue list --not-status Done --not-status Closed

# Excluding types: no sub-tasks in the listing
$ jr issue list --not-type Sub-task

# Created or updated in a window; offsets are relative to now
$ jr issue list --created-after -30d
$ jr issue list --updated-after 2026-01-01 --updated-before 2026-02-01

# Sorted, with the issue key as a stable tiebreaker you get for free
$ jr issue list --sort updated --order desc

# What moved today, newest first: the date filter narrows, --sort orders
$ jr issue list --updated-after -1d --sort updated --order desc
```

Repeatable flags OR together, so `--status 'To Do' --status 'In Progress'` means
either. Different flags AND together. Every list filter has a negative twin —
`--not-status`, `--not-type`, `--not-label` — which is a `NOT IN` and ANDs with
the rest. A repeated flag is also the only way to name several values: nothing
splits on commas, so `--status 'To Do,In Progress'` asks for one status with a
comma in its name.

A mistyped value fails differently by field, and it is worth knowing which one
is quiet. Jira validates a status and an issue type, so `--status Dnoe` comes
back as an error naming the value. It does not validate a label, so
`--label regresion` is a legal query with a truthful, empty answer, the same
answer a correct label gets on a day nothing carries it. `jr` checks the label
itself and says so on stderr, without refusing the query:

```console
$ jr issue list --label regresion
<warning v="1">
  <code>UNKNOWN_LABEL</code>
  <message>no issue on this site carries the label "regresion"</message>
</warning>
key	status	assignee	updated	summary
```

The rows still go to stdout, the exit is still 0, and a script that reads only
stdout is unaffected. The check is site-wide: it catches a label nothing
anywhere carries, and stays quiet about one that exists in a project this query
is not looking at.

**A filter never orders anything.** Without `--sort`, results come back by issue
key descending — near enough to creation order to be mistaken for "most recent",
which is why `--updated-after` above is paired with a `--sort`. `--order` on its
own turns that key ordering around rather than doing nothing.

**Dates are evaluated in the Jira account's timezone, not yours.** An offset
like `-30d` is relative to now and unaffected, but anything with a day boundary
in it — `startOfDay()`, `2026-01-01`, `startOfWeek()` — means that boundary
_there_. `jr user me` reports the zone:

```console
$ jr user me | grep timezone
```

If it is not your zone, `--created-after startOfDay()` is not your midnight. For
an account on `America/Chicago`, it is 05:00Z, so "created today" starts five
hours late and still reports itself complete. To mean your own day, send your
midnight as an RFC 3339 instant with your own offset, and `jr` converts it into
the account's zone:

```console
$ jr issue list --created-after "$(TZ=Pacific/Auckland date -d 'today 00:00' -Iseconds)"
```

Timestamps coming _back_ are RFC 3339 and in UTC, whichever way the query went
in, unless you ask for a zone with `--tz`. Either way any of them can go
straight back into a date flag, offset and all. That is how to ask what else
happened around a moment you found:

```console
$ jr issue activity --since 2026-05-12T08:30:00Z --until 2026-05-12T09:30:00Z
```

JQL reads a date to the minute, so on `jr issue list` an instant with seconds
is widened to the minute, outward, and `DATE_ROUNDED` on stderr names the bound
that was sent. `jr issue activity` compares each event to the instant itself.

### When the flags do not cover it

Pass JQL whole. It is combined with the other filters and always parenthesized,
so an `OR` inside it cannot widen the scope you set:

```console
$ jr issue list --jql 'priority = Highest AND resolution IS EMPTY'

# Free-text search across summary and description
$ jr issue list --jql 'text ~ "connection reset"'

# Combine: the JQL narrows, your flags still apply
$ jr issue list --type Bug --jql 'summary ~ "timeout" OR summary ~ "deadline"'
```

### What `text ~` actually does

Measured against Jira 10.4.0 Data Center. Worth reading before you conclude a
search is broken, because three of these surprise people:

| You write | What happens |
| --- | --- |
| `text ~ "truncate"` | matches a stored "truncated". The index stems. |
| `text ~ "a" AND text ~ "b"` | the intersection, as you would hope, and it works across fields: one word in the summary and the other in the description still matches |
| `text ~ "the"` | **nothing, with exit 0.** A search index discards common words, and the empty answer is identical to the one for a word that appears nowhere |

**There is no relevance ranking.** `jr` puts `ORDER BY issuekey DESC` on every
query, so the "top" of a text search is the highest issue key among the matches
and nothing more. The order is deliberate, because a result with no `ORDER BY`
is in whatever order the server felt like and two pages of one walk can
interleave two different orderings. But it does mean a text search is not
sorted by how well anything matched, and never was:

```console
# Not "the five best matches". The five highest keys that matched.
$ jr issue list --jql 'text ~ "connection reset"' --limit 5
```

Use `--sort` to order by a field you care about. A relevance order is not
available: `--jql` carrying its own `ORDER BY` is refused, because the fragment
is wrapped in parentheses and JQL does not allow one there.

So when a text search disappoints, the order to check things in is: is one of
your words a stop word (try each alone), is the word stemmed to something you
did not expect, and are you reading the top of a key-ordered list as though it
were ranked.

Check a query without running it:

```console
$ jr jql validate --jql 'project = ENG AND status = Open'
$ jr jql explain --jql 'assignee = currentUser() AND sprint IN openSprints()'
$ jr issue list --changed-by currentUser --changed-after -30d --explain
```

`--explain` works on any command that composes a query from its flags: it
prints the JQL those flags become, makes no request, and exits without
running the command.

A date that does not parse is refused with the reason, rather than silently
matching nothing:

```console
$ jr issue list --created-after 2020-13-45
# exit 2: month 13 is out of range
```

## Finding your own work

There is a real difference between issues that _belong_ to you and issues you
_touched_, and mixing them up is how you get a plausible, wrong answer.

```console
# Assigned to me right now
$ jr issue list --assignee currentUser

# I filed it (cannot be changed afterwards)
$ jr issue list --creator currentUser

# It is on me and somebody updated it this week — note: not "I worked on it"
$ jr issue list --assignee currentUser --updated-after -7d
```

That last one reads like "what I did this week" and is not. `updated` means
somebody updated the issue: a bot relabelling your ticket on Tuesday puts it in
the result, and everything you did to somebody else's ticket stays out.

For the second question:

```console
# One person across assignee, reporter, creator, and worklogAuthor
$ jr issue list --involving currentUser --updated-after -7d

# I changed the status of it
$ jr issue list --changed-by currentUser --changed-after -1w

# I changed some other field
$ jr issue list --changed-by currentUser --changed-field assignee --changed-after -1w

# I logged time against it
$ jr issue list --worklog-author currentUser --worklog-after -7d

# It was mine at some point, whoever has it now
$ jr issue list --was-assignee currentUser
```

Two limits worth knowing rather than discovering:

- **Comment authorship is not searchable.** JQL has no field for it, so nothing
  here answers "issues I commented on". `--involving` says so rather than
  quietly approximating it. What you can do is fetch the threads and look, in
  the request the listing already costs — see below.
- **`CHANGED` names one field at a time.** There is no way to ask whether _any_
  field changed, so `--changed-field` defaults to `status` and anything else has
  to be named.

Every user-valued flag takes a display name, an email, an account id, or the
word `currentUser`. A name that resolves to nobody is refused rather than sent —
because `assignee = "Ada Lovelace"` against Cloud matches nothing and comes back
complete, empty, and successful, which is indistinguishable from a real answer.

### Building the whole picture of somebody's week

Three sources, and none of them subsumes the others. What is mine, what I
changed, and what I said.

```console
# What changed on an issue, and who changed it
$ jr issue history ENG-101

# Just the transitions, which is usually the question
$ jr issue history ENG-101 --changed-field status

# The issues, with every comment thread, in one request per page
$ jr issue list --involving ada --updated-after -7d --with-comments --format json
```

A field holding several values changes one element per row: adding a label is a
row with only `to`, removing a sprint a row with only `from`, the same way Jira
records a component. A save that did both is two rows.

**Reach for `--changed-field` before reading a bare `issue history`.** A
changelog carries every description and Acceptance Criteria edit as a full
before-and-after body on a single row, so one issue with a few revisions can
cost more to read than every other question about it put together. Repeat the
flag for several fields, and pass the name the changelog records or the field's
id. A field the issue never changed warns and names the ones it did, so a typo
is not another empty answer to read.

`--with-comments` is the one to understand before relying on it, because the two
deployments answer differently and the row says which you got:

```console
$ jr issue list --project ENG --with-comments
key      status  assignee  updated               summary       comments  comments-total
ENG-3    To Do             2026-08-12T16:32:09Z  Second story  20        25
```

`20` of `25` means the server did not send the rest. Data Center inlines the
whole thread; **Cloud caps it at twenty and sends the _newest_ twenty**, so the
five oldest comments on that issue are not in the response, the structured
formats carry `start-at="5"` saying so, and the run exits 3. Read that one
thread properly with `jr issue comment list ENG-3 --limit all`.

So a scan for "issues this person commented on" is exact on Data Center and, on
Cloud, exact only for issues with twenty comments or fewer. The counts are in
the output precisely so a script can tell which rows it has to check the hard
way:

```console
$ jr issue list --project ENG --with-comments --format tsv \
    | awk -F'\t' 'NR>1 && $6 != $7 { print $1 }'
ENG-3
```

**`comments-total` is empty when the server sent no count at all.** That is not
a thread of length zero, it is this tool saying it does not know how long the
thread is, and the run exits 3 for it exactly as a thread known to be clipped
does. The `awk` above already does the right thing with it: an empty cell is not
equal to the count, so the row is one to read the hard way, which it is.

Comment authorship is still not searchable — this fetches threads and looks
rather than asking Jira a question it cannot answer. What it saves is the
request per issue, not the reading.

### Or ask for the events directly

`issue activity` merges all of it into one time-ordered feed, newest first, in
the request the page already costs:

```console
$ jr issue activity --since -7d --user ada
at                    issue   kind        author         field   time-spent  from         to        body
2026-08-11T14:02:11Z  ENG-412 comment     Ada Lovelace                                              rolled the runner back
2026-08-11T13:58:04Z  ENG-412 transition  Ada Lovelace   status              In Progress  Blocked
2026-08-10T09:14:00Z  ENG-388 worklog     Ada Lovelace           2h
2026-08-10T08:41:37Z  ENG-430 created     Ada Lovelace
```

A `created` row is an issue Ada filed inside the window. It is matched on the
issue's creator, not its reporter, so an issue she filed for somebody else is
still hers here.

`--kind` narrows it, and narrows the request with it, so a transition feed does
not pay for comment bodies:

```console
$ jr issue activity --since -1d --kind transition --kind field
```

`--kind` filters which events come back and not how much of each, so a feed that
*does* include comments pays for every one of them in full. When the question is
what was touched and when, drop the text:

```console
$ jr issue activity --since -1d --no-body
```

The events all survive and only their text goes, in every format, not just TSV.
The body is the feed's only unbounded column, so a day with a few long comments
in it is mostly comment. Note this saves output and not requests: Jira sends
comments inline with the issues they belong to, so the bytes are already on the
wire by the time they are dropped.

When the first line of each comment is what decides which issue to open next,
keep that much and no more:

```console
$ jr issue activity --since -1d --body-chars 120
```

A body longer than 120 characters is cut there, and its row says how long it
was in a `body-length` column, so the pasted log excerpts stop dominating the
feed and the two-line status comments survive whole.

`--kind` cannot cut a *field*, though: `Rank`, `Sprint`, and `assignee` are all
`kind=field`, and on a groomed backlog `Rank` is most of the feed by row count
while carrying nothing you can act on. That is what the field filter is for:

```console
# Drop the grooming, keep everything else including the conversation
$ jr issue activity --since -1d --not-changed-field Rank

# Only what moved on one field
$ jr issue activity --since -7d --changed-field assignee
```

A comment and a worklog move no field, so they are never dropped by
`--not-changed-field` and never matched by `--changed-field`. Use `--kind` when
the question is about kinds. Both flags are on `issue history` too, and both
match the name the changelog records rather than the site's field catalogue,
because Data Center sends no field id in a changelog at all.

`Rank` is not excluded by default, and the reason is that it would be a
different command answering the same invocation. `jr issue activity --since -1d`
means every event, and a default that quietly held some back would be the thing
this tool exists not to do. Name the exclusion and it is yours.

A window has two ends, and `--until` is the second. "What changed in the half
hour before the outage" is one command rather than a feed trimmed by hand:

```console
$ jr issue activity --since "2026-09-30 09:00" --until "2026-09-30 09:30" --all-projects
```

`--until` keeps the events *before* its instant and `--since` keeps those at or
after its own, so two windows that meet share no event and miss none. A bare
date or time is read in the Jira account's timezone, as on `--since`. It
narrows the answer and not the search: an issue changed inside the window may
have changed again since, so every issue updated after `--since` is still read,
and a sweep `SWEEP_TOO_LARGE` would refuse is refused with or without it.

Five things it will not pretend about:

- **It is scoped to the context's project unless you say otherwise.** "What did
  I do today" is a question about you, not about one project, and scoped to one
  it answers a narrower question in bytes identical to the wider one. Pass
  `--all-projects` to mean the wider one. When the feed comes back empty either
  way, `EMPTY_RESULT` on stderr names the scope it searched, the instant
  `--since` resolved to, and the account `--user` resolved to.
- **The feed is bounded by the issues `--since` matched.** Somebody who
  commented on an issue they never otherwise touched is not in it, because JQL
  cannot search comment authorship and no number of requests changes that.
- **`--user` matches who Jira recorded, not who did the work.** An integration
  writes as itself, so commit links and build results carry the integration's
  service account and never match a person. A developer who spent the day on an
  issue entirely through commits has no events here, and the empty answer is
  correct rather than wrong.
- **A sweep too big to answer is refused rather than run.** `--user` narrows the
  answer and not the search: every issue updated in the window is read, with
  its changelog, comments and worklogs, and the person is matched afterwards.
  One request counts the candidates first, and past ten search pages (a
  thousand issues at the default page size) the run exits 2 with
  `SWEEP_TOO_LARGE`. Narrow the candidates to the person's involvement, the
  fields `issue list --involving` covers plus the transitions they made:

  ```console
  $ jr issue activity --since -7d --user currentUser --all-projects \
      --jql 'assignee = currentUser() OR reporter = currentUser() OR creator = currentUser() OR worklogAuthor = currentUser() OR status changed by currentUser()'
  ```

  That misses a comment, or a change to a field other than status, on an issue
  they are not otherwise tied to. The refusal's `remedy` spells the same clause
  for whoever `--user` named. When the whole sweep is the question, pass the
  `--max-requests` value the refusal names.
- **Some of it may be clipped**, and then the run exits 3 rather than looking
  whole. Cloud sends the newest twenty comments of a longer thread; both
  deployments send the *oldest* twenty worklogs, which for a feed about recent
  work is the wrong twenty, so an issue with more than that costs one extra
  request to read properly and gets it. Cloud also caps the changelog it inlines
  at forty saves, and an issue with more costs one further request, which reads
  up to a hundred, so only an issue edited more than that is reported clipped.

### Polling for what changed

`issue activity` answers "what happened lately" once. `issue changes` answers it
repeatedly without gaps or repeats (on Cloud, within the limit below), which is a
different problem: each answer carries the cursor the next one starts from.

```console
$ jr issue changes --since -1h --format json
```

```json
{
  "kind": "issue.changes",
  "v": 1,
  "complete": true,
  "count": 2,
  "changes": [ … ],
  "next-since-token": "eyJkIjoiY2xvdWQiLCJ0IjoiMjAyNi0wOC0xN1QxNDozMDowMFoifQ"
}
```

A poller keeps that token and passes it back:

```bash
token=$(jr issue changes --since -1h --format json | jq -r '."next-since-token"')
while sleep 60; do
  out=$(jr issue changes --since "$token" --format json) || continue
  echo "$out" | jq -c '.changes[]'
  # Only advance when the answer was whole. An empty token means this poll did
  # not cover its window, and the next one has to ask for the same window again.
  next=$(echo "$out" | jq -r '."next-since-token" // empty')
  [ -n "$next" ] && token=$next
done
```

Three things worth knowing:

- **Do not build the cursor yourself.** `updated >= <the last timestamp>` is the
  obvious poll and it is wrong on both deployments: JQL cannot express a bound
  finer than a minute and neither operator can bisect one, so that query either
  repeats a minute of changes every poll or skips whatever landed inside the
  minute it rounded past. The token names a window instead, and two consecutive
  windows cover every instant exactly once.
- **On Cloud, a change can arrive one poll late, and older than the rows before
  it.** Cloud's search returns an edited issue seconds after the edit (27 s at
  worst in a half-hour measurement), so each poll also reads the two minutes
  before its window and reports what an earlier poll could not yet see. The
  token carries what was already reported, so nothing comes twice. Sort by
  `created` if order across answers matters. A change the search takes more than
  two minutes to return is missed.
- **A poll wants a structured format.** The cursor is in the envelope and TSV has
  none.
- **No token means poll again with the same `--since`.** A run cut short by
  `--limit`, by the request budget, or by a clipped changelog exits 3 and issues
  no cursor, because advancing past a window it did not fully report is how a
  feed loses a change quietly.

## Reading an issue

```console
$ jr issue get ENG-101

# With the comment thread
$ jr issue get ENG-101 --with-comments

# With a link you can click or pipe to a browser
$ jr issue get ENG-101 --url

# Reading, not parsing (needs the render tag; make build has it)
$ jr issue get ENG-101 --format markdown
```

`--age` adds a column saying how long since each issue was updated, in words,
without touching the timestamp it is derived from:

```console
$ jr issue list --age
key      status       assignee       updated               summary          age
ENG-101  In Progress  Ada Lovelace   2026-08-10T14:30:31Z  Retry drops...   3 hours
```

Both forms are in the row, so a script keeps parsing `updated` while you read
`age`. It is coarse, one unit and no "ago", and it stops at days, because a month
has no fixed length and this tool will not pick one for you.

`--tz` writes the timestamps themselves in a zone, for a write-up somebody will
read in local time. Do not convert them by hand: a conversion that is off by an
hour across a clock change looks exactly like one that is right.

```console
$ jr issue get ENG-101 --tz Europe/Berlin | grep updated
  <updated>2026-05-12T11:10:00+02:00</updated>

# In the zone on your Jira profile, which is the zone your date flags are read in
$ jr issue activity --since -1d --tz account

# For every command under one context
$ jr context edit work --tz account
```

The offset stays in the value, so it is still one unambiguous instant and a
script can still parse it. `utc` is the default, `local` is the machine `jr`
runs on, and anything else is an IANA name. Warnings and errors on stderr keep
their instants in UTC.

`--url` adds a bare browse URL, on `issue get` and `issue list` alike. It is a
plain string rather than a terminal escape sequence, so it is both clickable in
most terminals and usable in a pipe:

```console
$ jr issue list --assignee currentUser --url | cut -f6 | xargs open
```

## Creating and editing

```console
# Preview first — this sends nothing
$ jr issue create --type Bug --summary 'Retry drops the last error' --dry-run

# Then for real
$ jr issue create --type Bug --summary 'Retry drops the last error'

# With more of it filled in
$ jr issue create \
    --type Story \
    --summary 'Add keyset pagination' \
    --description 'Offsets shift when a row is inserted above them.' \
    --assignee currentUser \
    --priority High \
    --label transport
```

`--description` is sent as **plain text** by default: `**bold**` reaches Jira as
six characters. To have markup interpreted, ask for it:

```console
$ jr issue create --type Bug --summary Probe \
    --description '## Repro

1. Start the server
2. Kill it mid-request' \
    --body-format markdown
```

`--body-format markdown` is Cloud only, and refuses by name anything the
supported subset cannot hold rather than approximating it.

Editing works the same way:

```console
$ jr issue edit ENG-101 --summary 'A better summary'
$ jr issue edit ENG-101 --priority Highest --assignee ada@company.com

# Labels: --label replaces the whole set
$ jr issue edit ENG-101 --label transport --label retry

# ...or adjust it without knowing what is there
$ jr issue edit ENG-101 --add-label flaky --remove-label wontfix
```

Combining `--label` with `--add-label` is refused, because one replaces the set
and the other adjusts it, and doing both has no single right answer.

### Editing a description in place

Ticking one checkbox in a long description means reading the stored text,
changing one line, and writing the rest back untouched. Both halves have an
exact form:

```console
$ jr issue get ENG-101 --raw-field description > description.wiki
$ $EDITOR description.wiki
$ jr issue edit ENG-101 --description-file description.wiki
```

`--raw-field` writes the stored bytes and nothing else: no envelope, no added
newline, CRLF line endings intact. `--description-file` sends a file's exact
bytes back, or stdin's when the path is `-`, so the round trip never passes
through a shell substitution, which would eat the trailing newline. For a
guarded write, take `precondition` from a plain `jr issue get` first and add
`--if-unchanged`.

A field with no value is a refusal (`UNSET_FIELD`), not zero bytes, and a
field whose value is not text refuses as `FIELD_NOT_TEXT` naming the form
that can carry it: a Cloud description is a document, which `--raw-body`
emits.

### Seeding a ticket from a template issue

A team that keeps a template issue ("make it like ENG-1") can copy its
scaffold without retyping it, and retyping is where the drift comes from: a
dropped macro, an h3. that became an h4., and nothing to diff against.

```console
$ jr issue get ENG-1 --raw-field description > template.wiki
$ jr issue create --type Story --summary 'Renewal flow: retries' \
    --description "$(cat template.wiki)"
```

The scaffold arrives exactly as the template stores it, wiki markup
untouched, with no XML or JSON to unwrap in between. The command
substitution eats the file's trailing newline, which a scaffold does not
miss; where the bytes must survive exactly, create first and then
`jr issue edit <key> --description-file template.wiki`, the byte-exact
write.

On Cloud a description is a document rather than text, so `--raw-field`
refuses it with `FIELD_NOT_TEXT`. Read it as markdown instead, and write it
back as markdown. A template's coloured headings come through as
`{color:#0747a6}User Story{color}`, which `--body-format markdown` turns back
into the same colour:

```console
$ jr issue get ENG-1 --format json | jq -r .issue.description.text > template.md
$ jr issue create --type Story --summary 'Renewal flow: retries' \
    --description "$(cat template.md)" --body-format markdown
```

Check `.issue.description.format` first. A template holding something
markdown cannot (a highlight, an underline, a merged table cell) comes back as
the document, with `format` `adf`, and goes back in with `--body-format adf`
instead.

### Making a retry safe

A `create` that gets a 503 may or may not have created the issue. `jr` never
replays a POST after an upstream error for exactly that reason — but if you want
a retry to be safe, hold an idempotency key:

```console
$ jr issue create --type Task --summary 'Ship release 42' \
    --idempotency-key release-42
```

Run it twice and the second returns the first issue instead of making another.

That holds when the first run finished. When it ended in `OUTCOME_UNKNOWN`, a
503 or a dropped connection after the request went out, nobody knows whether
the issue exists, `jr` included, so the key stays claimed and a second run
inside ten minutes is refused as `IDEMPOTENT_IN_FLIGHT`. Look first:
`jr issue list --creator currentUser --created-after -10m`.

The same flag is on `issue move`, where it matters more: a transition is not
idempotent, so a retry that guesses wrong either fails confusingly or does the
work again.

```console
$ jr issue move ENG-101 'Close Issue' --idempotency-key release-42
```

The second run answers from the ledger without asking Jira anything, and marks
the result `replayed="true"`. Use a new key for a different issue or a different
transition — the same one is refused rather than answered with the first move's
result.

## Moving issues through a workflow

Ask what an issue can do before telling it to do something:

```console
$ jr meta transitions ENG-101
```

Then move it. The transition is named as Jira names it — which is the transition
name, not the destination status:

```console
$ jr issue move ENG-101 'Start Progress'
$ jr issue move ENG-101 'Close Issue' --resolution Done

# Preview it
$ jr issue move ENG-101 Done --dry-run
```

**`--resolution` only works where the transition's screen has a resolution
field**, and on a default workflow no transition has one. The value is resolved
against what that screen offers, by name in any case or by id, and the site's
spelling is what gets sent. A value the screen does not offer is refused with
`UNKNOWN_RESOLUTION`, listing the ones it does; a transition with no such field
is refused with `TRANSITION_TAKES_NO_RESOLUTION`. Both are refused before
anything is sent, `--dry-run` included, so a preview no longer prints a request
Jira would refuse for its resolution.

**`--comment` only works on a transition that has a screen**, and on a default
workflow none does. Where it does not, the transition is refused with
`TRANSITION_TAKES_NO_COMMENT` and nothing is sent, rather than the transition
being applied and the comment quietly dropped, which is what Jira does with it.
Check with `jr meta transitions <key> --format xml`: a transition with no
fields has no screen and will not take one. On Cloud, which says
`has-screen`, the screen also has to list a comment field.

Two commands is the reliable spelling, and the second is what the first would
have done anyway:

```console
$ jr issue move ENG-101 'Done'
$ jr issue comment add ENG-101 'Fixed by the retry rework'
```

A transition the issue does not offer _right now_ is refused with the list of
the ones it does, each with its id and destination.

### Several changes to one issue, as one

Closing a ticket the way a team expects is usually a comment, a field and a
transition: three commands, and a failure at the second leaves the issue half
done. `jr issue sequence` plans them together. Write the steps as the commands
you would have run, one array of words each:

```json
[["issue", "comment", "add", "ENG-101", "Shipped in 1.4."],
 ["issue", "edit", "ENG-101", "--field", "Story Points=1"],
 ["issue", "move", "ENG-101", "Done"]]
```

Plan, read the plan, preview it, then apply:

```console
$ jr issue sequence ENG-101 --steps-file close.json --plan-out close.xml
$ jr issue sequence --apply close.xml --dry-run
$ jr issue sequence --apply close.xml
```

Planning sends nothing. Each step is dry-run as its own command, so it is
refused where that command would be, and then checked for what the commands
leave to Jira: the permission it needs, every edited field on the edit screen
(on Data Center), the assignee assignable, a linked issue readable, a sprint
still open. A plan
with any step that cannot run is not written at all, and the refusal names
every such step.

Applying compares the issue's baseline first and rebuilds every step, so an
issue changed since planning, or a plan file somebody edited, runs nothing.
The first step that fails stops the run, and the document says which steps
landed, which failed with what code, and which were not attempted. Run the
same `--apply` again once the cause is fixed and it sends only the steps not
yet done.

A sequence carries at most one `issue move`, as its first step or its last,
and changes only its own issue (a link's far end excepted). Create stays its
own call: `jr issue create`, then a sequence for the sprint, the link and the
move.

### Reopening an issue and changing it, as one

A reopen runs the other way round from a close: the move comes first, because
the edits belong to the reopened ticket, and a closed status can refuse them
outright (the classic workflow's Closed sets `jira.issue.editable=false`).

```json
[["issue", "move", "ENG-101", "Reopen Issue"],
 ["issue", "edit", "ENG-101", "--summary", "Flaky on ARM", "--description-file", "d.txt"],
 ["issue", "comment", "add", "ENG-101", "Reopening: it came back on the ARM runners."]]
```

The steps after the move will run in a status the issue is not in yet, so the
plan checks what it can now and says what waits. Every step is still dry-run,
so a field name, a value, a person or a sprint that could never work refuses
the plan before anything is sent. The permissions, the edit screen and the
assignee depend on the status, and each later step's checks read
`after step 1: ...` instead.

The apply sends the move, then runs those checks against the reopened issue,
then sends the rest. If one of them fails, the run stops with the issue moved
and nothing else sent, the step reported `failed` with the check's own code
(`FIELD_NOT_ON_SCREEN`, `PERMISSION_DENIED`). Fix the cause and run the same
`--apply` again: the move is `skipped` and the rest go.

Assigning is its own verb:

```console
$ jr issue assign ENG-101 ada@company.com
$ jr issue assign ENG-101 currentUser
$ jr issue assign ENG-101 unassigned
```

## Comments, worklogs, and links

```console
# Comments
$ jr issue comment list ENG-101
$ jr issue comment add ENG-101 'Reproduced on 9.4.2'
$ jr issue comment add ENG-101 '**Fixed**' --body-format markdown

# Worklogs: <key> <time>, in Jira's duration format
$ jr issue worklog list ENG-101
$ jr issue worklog add ENG-101 2h --comment 'Pairing on the retry path'
$ jr issue worklog add ENG-101 '1d 4h' --started 2026-08-01T09:00:00Z
```

The duration is one argument, so quote it if it has a space in it.

A duration is a count of `w`, `d`, `h`, or `m`, largest first. Nothing is
converted between them, because how long a working day is is a site setting.

```console
# Links: <from> <relationship> <to>
$ jr issue link list ENG-101
$ jr issue link add ENG-101 blocks ENG-102
$ jr issue link add ENG-101 'is blocked by' ENG-99
$ jr issue link add ENG-101 'relates to' ENG-102
```

Link wording is customizable per site, so an unknown phrase is refused with
every phrase your site does offer. The relationship is a phrase and not a type
name: `jr issue link add ENG-101 relates ENG-102` is refused with
`AMBIGUOUS_LINK_DIRECTION`, because `Relates` is the type and `relates to` is
the phrase, and a type name says nothing about which way the link runs.
`blocks` works because it is the outward phrase of the `Blocks` type as well as
its name — a coincidence rather than a rule.

```console
# Attachments
$ jr issue attachment list ENG-101
$ jr issue attachment upload ENG-101 ./trace.log
$ jr issue attachment download ENG-101 10042
$ jr issue attachment download ENG-101 10042 --output - > trace.log
```

## Sprints, epics, and boards

```console
$ jr board list
$ jr sprint list --board 42
$ jr sprint list --state active
$ jr sprint get 1001

# Move issues into a sprint, or into an epic
$ jr sprint add 1001 ENG-101 ENG-102 ENG-103
$ jr epic add ENG-1 ENG-101 ENG-102
$ jr epic remove ENG-101

# What is in the active sprint
$ jr issue list --jql 'sprint IN openSprints()' --limit all
```

### Running a sprint end to end

Plan it, fill it, start it, close it. The id you need at every step after the
first is the one `sprint create` reports.

```console
$ jr sprint create "Sprint 14" --board 42 \
    --start 2026-08-17T09:00:00Z --end 2026-08-31T09:00:00Z \
    --goal "Ship the importer"
# → <sprint id="1002" state="future" …>

$ jr sprint add 1002 ENG-101 ENG-102
$ jr sprint start 1002
$ jr sprint close 1002 --yes
```

Dates are RFC 3339, and a bare `2026-08-17` is refused: it names no time and no
zone, and `jr` will not choose one for you.

**The window belongs to the sprint, not to the command.** Because the sprint
above was created with both dates, `sprint start` needs neither flag. A sprint
planned without them wants them at the point it starts:

```console
$ jr sprint create "Sprint 15" --board 42
$ jr sprint start 1003 --start 2026-08-31T09:00:00Z --end 2026-09-14T09:00:00Z
```

Scripting it, where the id is the only thing you need out of the create. A
record in TSV is a field/value table rather than a row, so the id is a lookup by
name and not a column:

```console
$ id=$(jr sprint create "Sprint 14" --board 42 --format tsv |
       awk -F'\t' '$1 == "@id" { print $2 }')
$ jr sprint start "$id" --start 2026-08-17T09:00:00Z --end 2026-08-31T09:00:00Z
```

`sprint close` is the one to be careful with: every unfinished issue returns to
the backlog, no API reopens a closed sprint, and it needs `--yes` and a build
carrying the `admin` tag. Creating and starting need only `write`, so an agent
build can plan an iteration and begin one and cannot end one.

**`sprint = <id>` is not a test of current membership.** Jira's Sprint field
records every sprint an issue has ever been in, so a finished iteration still
answers with its whole contents:

```console
# Everything that was ever in it, including what was carried out at close
$ jr issue list --jql 'sprint = 1002' --limit all
```

Set a default board on your context so you stop passing `--board`:

```console
$ jr context edit work --board 42
```

## Custom fields

Find the field first. Names are what you see in the UI; ids are what the API
wants, and `jr` accepts either:

```console
$ jr field list
$ jr field list | grep -i story
```

Then ask for it. `--field` **adds** to the default columns rather than replacing
them, and what you ask for reaches the output:

```console
$ jr issue list --field 'Story Points'
$ jr issue list --field customfield_10042 --field Sprint
$ jr issue get ENG-101 --field 'Story Points'
```

A name that matches nothing is refused locally, with the near misses and their
ids, rather than sent for Jira to reject opaquely.

**A field you asked for always comes back, and says whether it has a value:**

```console
$ jr issue get ENG-101 --field 'Story Points' --field Team
# → <customfield_10042 name="Story Points" set="false"/>
# → <customfield_10050 name="Team">Platform</customfield_10050>
```

`set="false"` is written only when the issue has no value for the field, so its
absence means the element's text is the value. Without it an empty element read
the same as a broken response.

The `name` is the one from your site's catalogue, not the one you typed, so
asking by name and asking by id produce identical bytes. The TSV column header
is still the id, for the same reason.

**Sprint is structured, not text.** Data Center sends that field as Greenhopper's
Java `toString`, one per sprint an issue has been through, which on a long-lived
issue is thousands of characters of object dump, and Cloud as an array of sprint
objects. `jr` renders both as the same sprints, so the live one is a value you
can read rather than a substring you have to find:

```console
$ jr issue get ENG-101 --field Sprint
# → <sprint id="12346" state="active">ENG Sprint 4</sprint>

$ jr issue list --field Sprint --format tsv
# → the names, comma-joined, like any other list column
```

`state` is `future`, `active`, or `closed`, the same words `sprint list --state`
takes. Anything that does not parse as a sprint is passed through exactly as it
arrived.

**It is not only for custom fields.** The default columns are five, and an issue
carries more than that, so `--field` is also how you widen a listing with the
ones already being fetched:

```console
$ jr issue list --field created --field reporter --field priority
$ jr issue list --field labels        # a list flattens into one cell, comma-joined
```

Naming a field that is already a column (`key`, `summary`, `status`,
`assignee`, `updated`) does nothing, because it is already there. Everything
else gets a column, headed the way the document names it: `--field issuetype`
is a `type` column, `--field fixVersions` a `fix-versions` one.

If your team has fields that belong on every issue, store them on the context:

```console
$ jr context edit work --field 'Story Points' --field Team

$ jr issue get ENG-250            # both included
$ jr issue list --field Sprint    # both, plus Sprint
$ jr issue list --no-context-fields --field Sprint   # just Sprint, this once
```

Two things to know before storing a set: every read then resolves it, so a field
renamed in Jira fails `issue get` and `issue list` until the context is
corrected; and every read consults the field catalogue, which is one request per
cache TTL rather than per command, but is not free on a cold cache.

### Writing one

On a write `--field` takes `id=value` and sets the field. It is the same word
in both places and the `=` is what separates the senses: `--field 'Story Points'`
on a read asks for a column, `--field 'Story Points=5'` on a write sets a value.
A bare name on a write is refused rather than read as the other one.

```console
$ jr issue edit ENG-101 --field 'Story Points=5'
$ jr issue create --type Story --summary Retry --field customfield_10140=5
```

The value is typed from your site's own catalogue, so a number field refuses a
value that is not a number before anything is sent:

```console
$ jr issue edit ENG-101 --field 'Story Points=about five'
FIELD_NOT_A_NUMBER: customfield_10140 (Story Points) takes a number
```

Repeat one id to build an array. Nothing is split on commas, because a comma is
a character a value may contain:

```console
$ jr issue edit ENG-101 --field components=api --field components=transport
```

**Some fields have no type worth guessing at.** Jira reports Epic Link, Rank,
Team, Parent Link, and most plugin fields as type `any`, which says nothing
about what to send. Those are refused by name, and `--field-json` sends the
value exactly as written:

```console
$ jr issue edit ENG-101 --field 'Epic Link=ENG-42'
FIELD_TYPE_UNSUPPORTED: customfield_11350 (Epic Link) has type "any"
  detail: Jira calls it com.pyxis.greenhopper.jira:gh-epic-link
  remedy: send the value as written: --field-json customfield_11350='"..."'

$ jr issue edit ENG-101 --field-json customfield_11350='"ENG-42"'
```

The quoting is JSON quoting inside shell quoting, so a string carries its own
double quotes. `jr field list --format json` shows both the type and the type
key, which is what tells two `any` fields apart.

Everything else a write does still applies. `--dry-run` prints the body,
`--if-unchanged` still refuses a stale write, and a field a typed flag already
owns is refused naming that flag:

```console
$ jr issue edit ENG-101 --field 'Story Points=5' --dry-run
$ jr issue edit ENG-101 --field 'Story Points=5' --if-unchanged "$precondition"
$ jr issue edit ENG-101 --field summary=hello
FIELD_HAS_A_FLAG: summary is written by --summary, not by --field
```

## Exporting and piping

TSV is the default for lists precisely so this works:

> **`--limit all` needs a filter.** With no project and no other filter it is
> refused (`UNCONSTRAINED_QUERY`, exit 2), because it would page until it had
> every issue in every project your credential can see. A context project counts
> as a filter, which is why these examples work. To genuinely mean the whole
> instance, say so: `--all-projects`.

```console
# Straight to a file
$ jr issue list --limit all > issues.tsv

# Pick columns
$ jr issue list --limit all | cut -f1,5

# Skip the header
$ jr issue list --limit all | tail -n +2

# Line it up for reading
$ jr issue list | column -t -s $'\t'

# Count by status
$ jr issue list --limit all | tail -n +2 | cut -f2 | sort | uniq -c | sort -rn
```

To CSV, if something downstream insists on it:

```console
$ jr issue list --limit all | tr '\t' ',' > issues.csv
```

That is only safe because TSV values never contain a raw tab, newline, or
backslash — they are escaped. It is _not_ safe if a summary contains a comma, so
prefer a real converter for anything that matters:

```console
$ jr issue list --limit all --format json | jq -r '.issues[] | [.key, .summary] | @csv'
```

With `jq`:

```console
$ jr issue list --format json | jq -r '.issues[].key'
$ jr issue get ENG-101 --format json | jq -r '.issue.status.text'
$ jr issue list --status Done --count --format json | jq -r '.count.matches'
```

The last one used to fetch every issue and count the Done ones in `jq`. The
filter belongs in the query, and the count in `--count`, which never fetches
a row on Data Center.

Watch the envelope while you are there — it tells you whether you got
everything:

```console
$ jr issue list --limit 50 --format json | jq '{count, complete}'
{
  "count": 50,
  "complete": false
}
```

## Charts and metrics

A chart is drawn by another tool: jr does not draw, count, or group. It gives
you the table, one row an issue, and whatever draws the chart does the
counting: a chart tool that reads a delimited file, a spreadsheet's pivot
table, or SQL.
Each of them groups by a column and buckets dates by week or month, so none of
them needs a script written for one chart.

Three things make the table one a chart tool can read:

- **TSV, not JSON.** TSV writes each value as text: `status` is `In Progress`,
  and an unassigned issue's `assignee` is an empty cell. JSON nests status,
  assignee, and labels as objects, which a tool that reads tables sees as one
  opaque value per row.
- **`--field` adds the columns a chart needs.** The default set is `key`,
  `status`, `assignee`, `updated`, `summary`. Dates are RFC 3339 instants, in UTC
  unless `--tz` names a zone (`2026-09-23T11:44:16Z`), which every chart tool
  reads as a time.
- **`--limit all`, and read the exit status.** A chart of a truncated set is
  wrong and looks right. Exit 3 means jr stopped short of the whole set, so draw
  nothing from that file.

```console
# Every issue created in the last six months, with its creation date and type
$ jr issue list --created-after -180d --field created --field issuetype \
      --limit all > created.tsv || echo "incomplete: exit $?"
```

A column is named the way jr writes it, which is not always the field's id:
`--field issuetype` adds a column called `type`. Read the header row before you
name a column to the chart tool.

When the answer is one number, ask for the number. `--count` takes the same
filters and answers with how many match, exactly, without fetching them:

```console
$ jr issue list --reporter currentUser --created-after -365d --count
<?xml version="1.0" encoding="UTF-8"?>
<result kind="result.count" v="1" site="https://acme.atlassian.net" project="ENG">
  <count matches="66" method="walk"/>
</result>
```

On Data Center that is one request. On Cloud, whose only server-side count is
an estimate, jr reads every match to count them (`method="walk"`), a request
per hundred, so a big count costs what `--limit all` costs in requests.

### With chartshot

[chartshot](https://charts.littleguy.dev) reads jr's TSV as it stands and does
the counting itself. These need chartshot 0.4.4 or later; earlier versions
refuse a TSV with an empty cell, and leave out a month nothing fell in.

```console
# Issues created per month, a line for each type
$ chartshot csv created.tsv -x created --count --every month --by type -o created.png

# The project by status, largest first
$ jr issue list --limit all > issues.tsv
$ chartshot csv issues.tsv -x status --count --sort desc -o status.png

# Throughput: issues resolved each week over the last quarter
$ jr issue list --jql 'resolved >= -90d' --field resolutiondate --field issuetype \
      --limit all > resolved.tsv
$ chartshot csv resolved.tsv -x resolutiondate --count --every week --by type -o resolved.png
```

`--print` in place of `-o` prints the table the chart would draw, and sends
nothing. Drawing an image sends the chart's option to charts.littleguy.dev: the
counted table and its labels (months, types, statuses, and people if you group
by assignee), not the issues themselves.

### With SQL

sqlite3, which macOS and most Linux distributions carry, reads the TSV as it
stands, and its answer is TSV again:

```console
$ sqlite3 :memory: -cmd '.mode tabs' -cmd '.headers on' \
      -cmd '.import created.tsv issues' \
      "SELECT substr(created, 1, 7) AS month, type, count(*) AS n
         FROM issues GROUP BY month, type ORDER BY month, type"
month	type	n
2026-08	Epic	1
2026-08	Story	5
2026-09	Story	3
2026-12	Task	2
```

A `GROUP BY` has no row for a month nothing fell in. October and November are
missing above, and a line drawn from this result runs straight from September to
December as if issues were filed in between. A count over time needs that month
as a zero: fill it in, or leave the counting to a tool that does.

### What is not a column yet

Time in a status, cycle time, and cumulative flow need each issue's status
history rather than the issue: when it entered each status and when it left.
`jr issue activity --kind transition` reports the transitions as events, one row
each with `at`, `issue`, `from`, and `to`. jr does not pair them into intervals,
so that step is still yours, and an issue that last moved before `--since` has
no event in the window to start its interval from.

## Bulk operations

### Editing a set through a plan

`issue edit`, `issue move` and `issue assign` take more than one key only
through a plan, and a plan is a document you read before anything is sent.
On move and assign, every argument before the last is a key and the last is
the transition or the assignee:

```console
$ jr issue edit ENG-101 ENG-102 ENG-103 --add-label triaged --plan-out plan.xml
$ jr issue move ENG-104 ENG-105 ENG-106 Done --plan-out close.xml
$ jr issue assign ENG-104 ENG-105 'Ada Lovelace' --plan-out hand-off.xml
```

A move plan checks each row's own workflow when it is built: a row whose
workflow has no such transition is written `blocked` in the plan and
reported `TRANSITION_UNAVAILABLE` at apply, with nothing sent for it.

That makes no mutating request. It writes the plan to the file and prints the
same document, so you can read it, diff it, or hand it to somebody for approval.
Each row carries the issue, the baseline that issue was at, and the key that
makes applying it twice a no-op. Collecting those baselines costs one request
for the whole set, not one per row.

Then run it:

```console
$ jr issue edit --apply plan.xml
```

The plan is the preview, so `--dry-run` beside `--apply` is refused: it would
ask to see what the file already shows.

Every row is attempted. Each is reported `applied`, `skipped` or `failed` with
its own error code, and a row somebody edited since you planned it is refused
with nothing sent while the rest still go through. The exit is whatever stopped
the rows that failed, so `7` means somebody moved a ticket and `8` means you are
being throttled.

**Re-running the same apply is the resume.** There is no flag for it: a row that
already landed is skipped, because that is what the idempotency key on it means.
So a run interrupted halfway is finished by running it again, and nothing is
edited twice.

Two things a plan will not do. It applies **one** change to many issues, so a
different change per row is a different job and a second plan. And it caps at
fifty rows, which is about how much anybody reads honestly rather than what the
API can carry.

### Or loop, when a plan is the wrong shape

For anything a plan does not cover, loop in the shell and let the exit codes
stop you.

```console
# Transition everything matching a query
$ jr issue list --jql 'status = "In Review" AND updated < -30d' \
      --limit all | tail -n +2 | cut -f1 |
  while read -r key; do
      jr issue move "$key" 'Close Issue' --resolution 'Won'"'"'t Do' || break
  done
```

Rehearse it first. Swap the mutating command for `--dry-run`, or just look:

```console
$ jr issue list --jql 'status = "In Review" AND updated < -30d' --limit all
```

A safer shape, which stops on the first failure and tells you where it got to:

```console
$ set -e
$ jr issue list --label needs-triage --limit all | tail -n +2 | cut -f1 |
  while read -r key; do
      echo "labelling $key" >&2
      jr issue edit "$key" --add-label triaged
  done
```

Note `--limit all`. Without it you get the first 50 and **exit 3**, and a bulk
loop that silently processed the first page would be the exact failure this tool
exists to prevent.

### Editing what you listed, without losing somebody else's edit

The loops above read a set, then write to it. Between those two moments somebody
else can change one of the issues, and their change is gone with nothing to say
so: both commands exit 0.

`--if-unchanged` is the answer, and `issue list --precondition` is what makes it
affordable in a loop. Every row carries the baseline for its own issue, in the
listing you were already running:

```console
$ jr issue list --label needs-triage --limit all --precondition |
  tail -n +2 |
  while IFS=$'\t' read -r key _ _ _ _ precondition; do
      jr issue edit "$key" --add-label triaged --if-unchanged "$precondition" && continue
      status=$?
      [ "$status" -eq 7 ] || exit "$status"
      echo "skipped $key: somebody changed it since the listing" >&2
  done
```

Exit 7 is the one failure this loop expects, and it is the whole point: that row
moved, so nothing was written to it. Every other exit stops the loop, because a
permission error or a rate limit is not something to keep going through. A bare
`||` would treat all three the same and report a throttled run as a busy team.

The alternative is an `issue get` per row to fetch a baseline the listing
already held. The token is the same value either way, so the only difference is
the request count.

A row for an issue Jira reports no `updated` for carries no token, and the cell
is empty. Passing an empty `--if-unchanged` is a usage error rather than an
unchecked write, which is the refusal you want: there was no baseline to check
against, and the loop should say so rather than write anyway.

### Two guarded writes to one issue

A write moves the issue's `updated`, so the token that guarded it is stale the
moment it lands. `--precondition` asks the write for the next one, so a chain of
guarded writes needs no `issue get` between them:

```console
$ p=$(jr issue get ENG-101 --format json | jq -r '.issue.precondition')
$ p=$(jr issue move ENG-101 Open --if-unchanged "$p" --precondition \
        --format json | jq -r '.issue["next-precondition"]')
$ jr issue edit ENG-101 --summary 'Reopened: flaky on ARM' --if-unchanged "$p"
```

It costs one request after the write, which is the read `issue get` would have
made, and it has the same window: a change landing between the write and the
read, such as an automation rule the move fired, is inside the token. If the
write lands and that read fails, the result still says the move happened, and
the exit is the read's; do not retry the move, read the token with `issue get`.

### Attach the evidence, then rewrite the description

An attachment moves `updated` as an edit does, so the guarded edit after an
upload needs the token the upload left. The upload takes both flags, and so do
`issue comment add`, `edit` and `delete` and `issue worklog add` and `delete`.
The token is on the element the write reports, here `attachment`:

```console
$ p=$(jr issue get ENG-101 --format json | jq -r '.issue.precondition')
$ p=$(jr issue attachment upload ENG-101 ./repro.py --if-unchanged "$p" \
        --precondition --format json | jq -r '.attachment["next-precondition"]')
$ jr issue edit ENG-101 --description-file desc.txt --if-unchanged "$p"
```

Guard the upload as well as asking it for the token. Without `--if-unchanged`
on the first write, the token it hands back includes whatever changed between
your read and the upload, and the edit is then checked against a version you
never looked at.

### Resuming a truncated run

If a run is cut short, the stderr warning carries a token:

```console
$ jr issue list --limit 50 --project ENG
# exit 3, and stderr names a next-page-token

$ jr issue list --limit 50 --project ENG --page-token <token>
```

The token is opaque and carries the deployment it was minted against, so one
from Cloud is refused against Data Center rather than read as offset zero.

## Working safely

**Preview every write.** Every mutating command takes `--dry-run` and prints the
exact request it would send, body included:

```console
$ jr issue delete ENG-101 --dry-run
```

**Destructive commands require `--yes`.** Deleting is not something you do by
typo:

```console
$ jr issue delete ENG-101 --yes
```

**Use a read-only context for anything exploratory:**

```console
$ jr context create audit --site your-company.atlassian.net --readonly
$ jr context use audit
```

Or for one invocation:

```console
$ jr issue list --readonly
$ JIRA_READONLY=1 ./some-script.sh
```

Read-only is a one-way latch within an invocation: nothing a command does turns
it off, and `JIRA_READONLY=0` will not clear a context that was created
read-only. Make the context writable again deliberately:

```console
$ jr context edit audit --unset readonly
```

**Or use a binary that cannot write at all.** `make build-reader` produces a
`jr` with no mutating commands compiled in — not refused at runtime, absent:

```console
$ bin/jr-reader schema --limit all | grep -c .
```

**Bound the damage of a runaway query:**

```console
$ jr issue list --limit all --max-requests 20
```

Exceeding the budget truncates and exits 3 rather than running forever.

**Or ask what it will cost before paying it.** `--explain-cost` validates the
invocation, spends one count, and answers with the requests the run would
make instead of making them:

```console
$ jr issue list --limit all --explain-cost
$ jr issue list --limit all --max-requests 14   # the requests it stated
```

The second run reports what it spent on stderr as `REQUESTS_SPENT`, so the
estimate can be checked. On Cloud the count behind it is an estimate, and
the answer says `approximate="true"`.

## Scripting and CI

Set everything from the environment; no login step, no config file:

```bash
export JIRA_SITE=your-company.atlassian.net
export JIRA_EMAIL=ci@company.com
export JIRA_API_TOKEN="$JIRA_TOKEN"   # from your secret store
export JIRA_FORMAT=json
export JIRA_READONLY=1                # if the job only reads
```

On Data Center, leave `JIRA_EMAIL` unset. A token with a user beside it is sent
as HTTP Basic and a token on its own is sent as a bearer token, and a default
Jira 11 refuses Basic outright — `AUTH_SCHEME_REFUSED`, exit 4, on the first
request, before the job does anything. The variable that makes it work is the
one you leave out.

Then branch on the exit code, not on the output:

```bash
#!/usr/bin/env bash
set -euo pipefail

if ! out=$(jr issue list --jql 'labels = release-blocker' --limit all); then
    status=$?
    case $status in
        3) echo "truncated; widen --limit" >&2 ;;
        4) echo "credentials rejected" >&2 ;;
        *) echo "jr failed with $status" >&2 ;;
    esac
    exit $status
fi

count=$(printf '%s' "$out" | jq '.count')
[ "$count" -eq 0 ] || { echo "$count release blockers open" >&2; exit 1; }
```

`set -e` alone is not enough here: exit 3 means _success, truncated_, and you
have to decide whether that is acceptable for your job rather than have it
inherited as a generic failure.

Use the smallest build that does the job. `make build-ci` is query-only and the
smallest of the four; a token it holds cannot write even if the script is wrong.

### Handing the credential to another tool

`jr auth token --header` prints one line, `Authorization: <value>`, so the
obvious capture is the correct one:

```bash
curl -H "$(jr auth token --header)" \
     "https://$JIRA_SITE/rest/api/3/myself"
```

Do not capture `jr auth token` without the flag and use it as a header. Every
other output of that command is a *document*, which is the whole design, and a
document interpolated into a header is a malformed header. curl answers status
000, which is what it also answers for a network failure, so the mistake does
not look like one.

If you want the value on its own rather than the whole header, take the field:

```bash
header=$(jr auth token --format tsv | awk -F'\t' '$1=="authorization"{print $2}')
```

The command reveals a secret on purpose and is the only one that does. It goes
to stdout like any other result, so redirect it deliberately and keep it out of
anything that logs its arguments.

## Agents and MCP

### Installing the skill

`jr skill` prints the instructions an agent needs that the command declarations
cannot carry: which of five near-synonymous filters answers the question asked,
what to do with each exit code, and that a refusal is information rather than an
obstacle to route around. It writes Markdown to stdout and nothing else.

```console
$ jr skill                 # the skill
$ jr skill workflows       # one reference: workflows, failures, or gotchas
```

Two destinations cover the field: `~/.agents/skills` is the cross-agent
convention, read by Codex, Cursor, Gemini CLI and most other skill loaders,
and `~/.claude/skills` is where Claude Code looks. Each recipe below installs
into both.

**Link it, if you installed with Homebrew.** The formula writes the skill with
`jr skill --dir` from the binary it installs, so it always describes that
binary. Homebrew does not write into your home directory, so the links are
yours to make, once; every `brew upgrade` then moves the skill with the binary:

```console
$ mkdir -p ~/.agents/skills ~/.claude/skills
$ rm -rf ~/.agents/skills/jr ~/.claude/skills/jr
$ ln -s "$(brew --prefix)/opt/jr/share/jr/skill" ~/.agents/skills/jr
$ ln -s "$(brew --prefix)/opt/jr/share/jr/skill" ~/.claude/skills/jr
$ readlink ~/.claude/skills/jr
/opt/homebrew/opt/jr/share/jr/skill
```

The `rm` clears what an earlier install left there, a folder from `--dir` or a
copy: `ln -s` onto a folder puts the link inside it, exits 0, and the agent
goes on reading the old copy. `readlink` prints the skill's path under your
Homebrew prefix; if it prints nothing, the link is not there.

**Symlink it, if you have the repository.** `skills/jr/` is generated by
`make skill` and checked in, so it is already current:

```console
$ mkdir -p ~/.agents/skills ~/.claude/skills
$ rm -rf ~/.agents/skills/jr ~/.claude/skills/jr
$ ln -s "$PWD/skills/jr" ~/.agents/skills/jr        # personal, every project
$ ln -s "$PWD/skills/jr" ~/.claude/skills/jr        # personal, for Claude Code
$ readlink ~/.claude/skills/jr
/Users/you/src/jr/skills/jr
```

For one project only, make the same link at that project's
`.agents/skills/jr`, after removing whatever is there. `$PWD` above is this
repository, so from here the destination is the project's full path, and its
`.agents/skills` has to exist first.

A symlink means `git pull` updates the skill. A copy does not.

**Write it from the binary, if that is all you have.** `--dir` writes the whole
skill, `SKILL.md` and each reference under `references/`, the same bytes
`jr skill` prints, so nothing here has to know which references there are:

```console
$ jr skill --dir ~/.agents/skills/jr        # personal, every project
$ jr skill --dir ~/.claude/skills/jr        # personal, for Claude Code
$ jr skill --dir .agents/skills/jr          # this project only
```

It prints nothing; exit 0 means every file was written. It never replaces a
file unless told to, so running it where a skill already is answers
`DESTINATION_EXISTS`, and `--force` replaces the skill's own files. Anything
else in the directory is `STRAY_FILES`, even with `--force`, and the refusal
names it: after an upgrade that is usually a reference an older release
carried, which would otherwise sit beside a skill that no longer mentions it.
A path that is a link, such as the Homebrew link above, is
`DESTINATION_IS_LINK`, also even with `--force`: what it points to belongs to
another install, and writing through it would replace that install's files.

**Generate it from the binary the agent will actually run.** The skill carries a
command inventory taken from the registry of whichever binary printed it, so it
describes that build and not the project:

```console
$ bin/jr-reader skill | grep 'commands, profile'
46 commands, profile `reader`, tags `mcp`.
```

A reader build's skill lists no mutating commands, because a reader build holds
none. Handing a model the full build's skill and the reader binary would
describe 22 commands it cannot call.

**For a host that reads `AGENTS.md`** rather than a skill directory, the same
document works as-is; it is Markdown with a YAML header that other hosts ignore:

```console
$ jr skill >> AGENTS.md
```

`make skill` regenerates the checked-in copy, and
`internal/lint/skill_test.go` fails when it is stale, so the version in the
repository cannot drift from the binary.

**The skill is not reachable over MCP.** It writes Markdown to stdout with no
envelope, which is the stream `jr mcp serve` speaks on, so it is not offered as
a tool and calling it by name is refused rather than corrupting the session.
Install it alongside the server by one of the means above; a client that speaks
only MCP has no way to fetch it until it is served as a resource.

### MCP

Every command in the build is also an MCP tool, generated from the same registry,
so the tool list cannot drift from the CLI:

```console
$ jr mcp serve
```

Point an MCP client at that. Two properties worth knowing:

- **The tool list is the truth about the binary.** A reader build advertises no
  mutating tools because it does not contain any. An agent introspecting the
  server sees what is there, not a list of tools that will refuse.
- **There is no exit code in a tool reply**, so a truncated result carries its
  warning in the content instead. It is never reported as complete.

Serving a reader or agent build is the straightforward way to give a model Jira
access it cannot misuse:

```console
$ make build-reader && bin/jr-reader mcp serve
```

For feeding results to a model directly, TSV is much the cheapest: a hundred
issues cost about 2,930 tokens as TSV against 12,755 as XML. The numbers and the
method are in
[output-contract.md](output-contract.md#what-the-defaults-cost).
