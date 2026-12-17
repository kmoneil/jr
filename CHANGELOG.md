# Changelog

Notable changes, written for somebody deciding whether to upgrade.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
this project follows [semantic versioning](https://semver.org/spec/v2.0.0.html)
with one addition that matters more here than the version number itself:

**Every output kind carries its own schema version, and those move
independently of the release.** A consumer pins `kind` and `v` from the document
it parses, not the release it installed. Any change to a kind's shape is listed
under **Output contract** below, with the kind and its new version, because that
is the section somebody with a script needs to read.

The release workflow reads the section for the tag it is building and refuses to
publish without one — so a release with nothing written here does not happen by
accident.

## [Unreleased]

Nothing yet.

## [0.27.4] - 2026-12-17

**Take this one if you poll `issue changes` on Cloud.** A change Cloud's search
had not caught up with when its window was read was lost, at exit 0 with a
cursor past it. Each Cloud poll now reads the two minutes before its window
again (issue 322, PR 348). The skill also says how to write what people read
(PR 347). The patch position moves: no row, envelope or kind changes shape.

### Fixed

- **`issue changes` on Cloud reports a change the search was late with.**
  Cloud's search returns an edited issue a median 1.7 s after the edit, and up
  to 27.5 s in a half-hour measurement, so a change written inside one poll's
  window could be unsearchable when that window was read and behind the cursor
  by the time it was. Each Cloud poll now also reads the two minutes before its
  window and reports any change there no earlier poll did. The token carries
  the ids it already reported, so nothing comes twice. Three things a poller
  sees:
  - a late change arrives in the next answer, older than the previous answer's
    last row, so rows are oldest first within an answer, not across answers;
  - the Cloud token is longer, and grows with how many saves the last two
    minutes held;
  - a change the search returns more than two minutes late is still missed,
    and the help and `docs/output-contract.md` now say so instead of promising
    every instant exactly once.

  Data Center measured no delay; its feed reads nothing again and its tokens
  are unchanged. A token from an earlier release still works, and starts the
  lookback without reporting anything twice.

### Documentation

- **The skill has a section on writing what people read**: match the
  project's own recent issues first, then a summary that is the ask, a
  description that says what is wrong, how to see it and what done looks like,
  and no headings on a short ticket.
- `docs/output-contract.md`, `docs/recipes.md` and `docs/invariants.md`
  describe the Cloud lookback and its limit.

## [0.27.3] - 2026-12-17

**Take this one if you, or an agent, type a positional as a flag.** `jr issue
move ENG-101 --to Done` was refused as an unknown flag with nothing said about
where the transition goes. It now names the argument and hands back the command
that works (issue 344, PR 345). The patch position moves: only the text of an
`INVALID_USAGE` refusal changed, and no kind, code or exit.

### Fixed

- **An unknown flag that stands for a positional argument says so, and the
  remedy is your own command line with the value moved into place**:

      <detail>--to stands for transition, which is an argument, not a flag: jr issue move [key] [transition...]</detail>
      <remedy>run `jr issue move ENG-101 'In Progress' --dry-run`</remedy>

  `issue move` recognises `--to`, `--status` and `--to-status` for the
  transition, and `issue link add` recognises `--type` and `--link-type` for
  the relationship. A flag spelled as an argument's own name (`sprint add
  --sprint 128 ENG-1`) already got the detail and now gets the rebuilt
  command too. The rebuilt command is offered only when it is certain; an
  invocation with another unknown flag, a missing earlier argument or the
  wrong number of arguments keeps the pointer to `--help`.

## [0.27.2] - 2026-12-16

**Take this one if you, or an agent, ask Jira "how many".** `issue list
--count` answers with the number instead of the issues, and the number is exact
on both deployments or it is not written (PR 342). The patch position moves: a
new flag and a new kind, and nothing that already worked changes.

### Added

- **`issue list --count`** takes the list's filters and answers with a
  `result.count` document, `<count matches="66" method="..."/>`, fetching no
  issue:
  - on Data Center, `method="total"`: the total the search reports, one
    request whatever the size;
  - on Cloud, `method="walk"`: every match read, ids only, a request per
    hundred, because Cloud's only server-side count is an estimate, and an
    estimate is the one answer `--count` does not give.

  A walk `--max-requests` cuts short exits 3 with `REQUEST_BUDGET_EXCEEDED`
  and nothing on stdout, since part of a count looks like a whole one. A Cloud
  count of zero over one project asks whether the project exists, so a mistyped
  key is `UNKNOWN_PROJECT` and not 0. With no filter it is
  `UNCONSTRAINED_QUERY`, as `--limit all` is; `--all-projects` means it. Flags
  that only shape rows (`--limit`, `--sort`, `--field`, `--url` and the rest)
  are refused beside it rather than ignored, and so are `--explain` and
  `--explain-cost`.
- **The MCP `issue_list` tool takes `count`**, on the same terms. The flag is
  derived from the command's declaration, the way `--limit` is, so a tool has
  the argument exactly when its command can answer it.

### Documentation

- `docs/output-contract.md` describes `--count` and `result.count`;
  `docs/invariants.md` adds "a count is exact, or it is not written";
  `docs/troubleshooting.md` covers `--count` under `UNCONSTRAINED_QUERY` and a
  budget-cut count; `docs/recipes.md` and the skill say "how many" is
  `--count`. The recipe that fetched every issue to count the Done ones in `jq`
  now asks `--status Done --count`.

### Output contract

- `result.count` v1 is a new kind. Additive, under the row for adding a kind:
  `issue list` already exists, but only an invocation carrying `--count` emits
  it, and that flag was refused as unknown until this release, so no invocation
  a consumer already makes sees it. The same reading priced `request.cost` in
  0.22.1.
- No existing kind's schema version moves.

## [0.27.1] - 2026-12-15

**Take this one if an agent reads jr's skill from a Homebrew install and
draws charts from Jira.** The skill now says how to chart a result without
writing a script: hand jr's TSV to whatever draws the chart, and let that
count, group, and bucket the dates. Nothing about what the binary does
changes.

### Documentation

- `docs/recipes.md` has a "Charts and metrics" section: TSV rather than JSON,
  `--field` for the columns a chart needs, `--limit all` and the exit status,
  then the same tables counted by `chartshot csv` and by `sqlite3`. It names
  the trap a SQL `GROUP BY` sets for a count over time, where a month nothing
  fell in has no row, and what is not a column yet: time in a status and cycle
  time need transitions paired into intervals, which jr does not do (PR 340).
- The skill's workflows reference gains "Charting a result", the same for an
  agent: do not script the counting, draw only on exit 0, and say so when
  intervals were computed outside jr (PR 340).

### Internal

- `golang.org/x/term` 0.49.0 and `golang.org/x/sys` 0.51.0 (PR 316).
- The worked-example lint excuses chartshot's `--count`, `--every`, `--by` and
  `--print`, each with its reason (PR 340).

### Output contract

- No kind's schema version moves.
- **Priced a patch.** Documentation, the skill's text and two dependency bumps:
  no output, exit code, or error code changes.

## [0.27.0] - 2026-12-15

**Take this one if you write Cloud bodies from markdown, or read coloured
ones.** Coloured text has a markdown spelling now, the one Jira's wiki markup
uses, `{color:#0747a6}text{color}`, in both directions, so a template whose
headings are coloured round-trips through markdown instead of a hand-edited
ADF document (issue 337). The minor position moves because markdown holding
that spelling used to reach Jira as its characters and now means a colour or
is refused, and because a coloured Cloud body that came back as the document
now comes back as markdown.

### Changed

- **Coloured text is `{color:#rrggbb}text{color}` in markdown.** Under
  `--body-format markdown`, `issue create`, `issue edit`,
  `issue comment add`, `issue comment edit` and `issue worklog add` build a
  text colour from it:

  ```console
  $ jr issue edit ENG-1 --body-format markdown \
      --description '### {color:#0747a6}User Story{color}'
  ```

  The colour is `#` and six hex digits, either case, because that is the only
  form Cloud stores: it refuses a name, three digits, eight digits and an
  empty value alike, with a 400 naming none of them. A malformed form exits 2
  with `MARKDOWN_UNSUPPORTED` naming its line, before anything is sent:
  `{color:red}`, a colour never closed, a `{color}` that closes nothing, a
  colour inside a colour (Cloud stores two on one span and keeps the first),
  one around nothing or a mention, and one on inline code. `\{color}` writes
  the characters. Colour composes with bold, italic, strikethrough and a link,
  in a heading, list, quote or table.
- **A coloured Cloud body reads as markdown.** `issue get`, `issue list`,
  `issue comment list`, `issue worklog list` and `issue activity` write a body
  whose only obstacle was a text colour as markdown, `format="markdown"`,
  where it was the document under `BODY_KEPT_AS_ADF`. Text holding
  `{color:` or `{color}` as characters is read back with the brace escaped, so
  it writes back as the same text; no other brace is escaped.
- **`--lossy-body` no longer drops a text colour**, since markdown now holds
  one, and `BODY_MARKS_DROPPED` no longer counts `textColor`. A highlight
  (`backgroundColor`) still has no spelling: it is still what keeps a body as
  the document and what `--lossy-body` drops, and its refusal now says
  "highlighted text" where it said "coloured text".

### Documentation

- The template recipe in `docs/recipes.md` and the skill covers Cloud: read the
  template's description with `issue get --format json`, and create with
  `--body-format markdown`. A `--style-from` flag was the issue's other option
  and is not built, for the reason issue 158 settled on a recipe rather than
  a flag: it would freeze one team's idea of a template into the contract.
- `docs/output-contract.md` describes the spelling, its escape rule and its
  refusals; `docs/troubleshooting.md` gains `MARKDOWN_UNSUPPORTED`; and the
  skill's gotchas say colour reads and writes as the wiki spells it.

### Internal

- The recordings of a body kept as the document are re-recorded from a Cloud
  probe whose description and comment carry a highlight beside the colour,
  since a colour alone now converts. The ADF fuzzers build coloured spans
  (PR 338).

### Output contract

- No kind's schema version moves.
- **Priced a minor**, on two rows of the stability policy:
  - refusing an input that used to be accepted: `--body-format markdown`
    text holding `{color:` with no six-digit hex colour, or a `{color}` that
    closes nothing, exits 2 with `MARKDOWN_UNSUPPORTED` where it was sent as
    its characters;
  - changing text that was stable for an input: a well-formed
    `{color:#rrggbb}...{color}` is sent, and shown under `--dry-run`, as a
    colour where it was characters; a Cloud body holding a text colour is
    markdown with `format="markdown"` where it was the document; under
    `--lossy-body` it keeps the colour; and text holding either token reads
    back with the brace escaped.

  If you send `{color` as characters, escape the brace: `\{color}`. If you
  read a coloured body's document from `format="adf"`, read the markdown, or
  ask for it with `--raw-body`, which every reader but `issue list` takes.
- The `ADF_UNREPRESENTABLE` message for a highlight is reworded, with the code
  and exit unchanged: additive.

## [0.26.0] - 2026-12-14

**Take this one if you poll `issue changes`, create issues on Data Center, or
read sprints on Cloud.** `issue changes` could leave out an edit made in the
second its poll ran, at exit 0 and with a cursor each time, so no later poll
reported it either (issue 321). The minor position moves for three changes,
each one a script may have been built around: a Data Center `issue create`
is now checked against its create screen and refused before anything is sent,
under codes other than `BAD_REQUEST`; a Cloud sprint field now has the shape
Data Center's has; and `--field thumbnail` and Cloud's
`--field issuerestriction` are refused where they answered something untrue.

### Changed

- **A Data Center `issue create` is held to its create screen.** It reads the
  project and issue type's create screen (`createmeta`) before it sends or
  previews, and a field the screen does not hold is refused as
  `FIELD_NOT_ON_SCREEN`, exit 2, naming the field and listing the ones the
  screen does hold. Nothing is sent. Jira refused the same create as
  `BAD_REQUEST`, and `--dry-run` approved it at exit 0 first. A type the
  project lacks is now `UNKNOWN_ISSUE_TYPE` (exit 2) and a project the
  credential cannot create in is `UNKNOWN_PROJECT` (exit 5), both
  `BAD_REQUEST` before. `--parent` is left to Jira, whose refusal of a parent
  on a type that is not a sub-task names the real reason. Cloud is not held to
  its screen: it was measured storing fields its `createmeta` does not list.
  `issue edit` has been held to its edit screen the same way since 0.23.0
  (PR 332).
- **A Cloud sprint field has the shape Data Center's has.** Under
  `issue get --field Sprint` and `issue list --field Sprint`, Cloud's value
  was the sprint names as the element's text; it is now a list of sprints,
  each with its id and its state:

  ```xml
  <customfield_10020 count="2" name="Sprint">
    <sprint id="1" state="closed">ENG Sprint 1</sprint>
    <sprint id="3" state="active">ENG Sprint 3</sprint>
  </customfield_10020>
  ```

  A TSV `issue get` writes a row per sprint, as it always did on Data Center;
  an `issue list` TSV column is still the names. A field is read as sprints
  only when the site's catalogue types it as Jira Software's sprint field, so
  a custom field that merely looks like one is rendered as it arrives
  (PR 334).
- **Two fields `--field` rendered falsely are refused** as
  `UNRENDERABLE_FIELD`, exit 2. `thumbnail` ("Images") is in every site's
  field catalogue and Jira never puts it in an issue's fields, so it wrote
  `set="false"` on every issue, a claim that each had no images; the remedy
  names `issue attachment list`. Cloud's `issuerestriction` ("Restrict to")
  is a structure, and its whole JSON was written into the element (PR 335).

### Fixed

- **`issue changes` no longer loses an edit made in the second a poll ran.**
  Each window ended at the site's clock truncated to the second, so a poll
  whose clock read 14:30:00.300 claimed all of 14:30:00, and an edit at
  14:30:00.700 fell before the next window. Measured with polls back to back
  on Data Center, 40 edits of 40 were missed; on Cloud, polling a second
  apart, 2 of 24. A window now ends at the last whole second the clock had
  finished, and the second it reads in belongs to the next poll. A cursor
  from an earlier release still works: one inside that second gets an empty
  window ending where it began. Cloud's search can lag a write by a second or
  more, which this does not cover; that is issue 322 (PR 323).
- **A Data Center listing under a lowered page cap no longer stops after its
  first page.** Data Center caps a page at an administrator's setting that can
  be below any `--page-size`, and a keyset walk (`--project`, and the key
  sort) read the first short page as the end, then refused the run as
  `PAGINATION_SHORT` at exit 9, retryable, the same on every retry. The walk
  now compares a page against the cap the server echoed. The
  `PAGINATION_SHORT` remedy said to narrow the query with `--project`, which
  is what puts a walk on keyset; it now says to lower `--page-size` (PR 327).
- **A write that landed is never reported as retryable.** `sprint create`,
  `sprint update`, `issue comment add`, `issue worklog add`,
  `issue attachment upload` and `issue create` each refused an answer from
  Jira they could not read, after a 2xx, with `retryable` true, so an agent
  was told to send again a write that had already been made. Each is now
  `retryable` false, with the same code and exit, a message that leads with
  what was done, and a remedy that says not to send it again and where to read
  the result. An `issue create` with no idempotency key whose answer named no
  issue is now recorded, so the next identical create warns
  `POSSIBLE_DUPLICATE` (PR 325).
- **`context create --credential` is honoured.** The credential a context
  names was stored and shown back and never read: every request, and
  `auth status`, `auth token`, `doctor` and the 401 explanation, used the
  entry for the site's host. They all use the context's entry now, on the
  context's own site. A `--site` or `JIRA_SITE` naming another site gets that
  site's own entry, or `NO_CREDENTIALS`, and never the one the context names
  (PR 326).
- **`issue list --with-comments` under TSV no longer refuses over a comment.**
  The rows carry each thread as two counts and print no comment body, and one
  comment markdown cannot hold still refused the listing with
  `ADF_UNREPRESENTABLE`, or under `--lossy-body` warned
  `BODY_MARKS_DROPPED` about text that appears nowhere in the answer. A
  counted thread's bodies are no longer converted (PR 324).
- **`MALFORMED_ADF` names a command that takes `--raw-body`.** Its remedy
  offered `--raw-body` to `issue list --field description`, which does not
  take it, and to `issue comment add --body-format adf`, where it means
  nothing. A description that cannot be read now names `issue get <key>
  --raw-body` and `issue comment list <key> --raw-body` (PR 328).

### Documentation

- Every example of `AMBIGUOUS_LINK_DIRECTION` named `"Blocks"`, which is
  accepted. They now use `"Duplicate"`, which is refused on both
  deployments, and say why `"Blocks"` is not (PR 330).
- `docs/output-contract.md` has rows for the create-screen refusals and the
  two fields, and its sprint section describes both deployments;
  `docs/troubleshooting.md` and the skill have the create-screen refusal.

### Internal

- A `jr` command in a fenced block of a hand-written document is held to its
  own command's flags, not the union of every command's. The skill told an
  agent to resume `issue activity` with `--page-token`, which only
  `issue list` has, and the old check passed it (issue 122, PR 333).
- `issue changes` and an `issue activity` created event are replayed from
  Data Center recordings: three polls chained through their tokens, and a
  creator search (PR 331).
- `scripts/land` lands a branch checked out in another worktree, and a re-run
  after it stopped on a rebase conflict finishes the rebase it started
  (PR 329).

### Output contract

- No kind's schema version moves. The sprint list was already a declared shape
  of the field in `issue.get` v13 and `issue.list` v11.
- **Priced a minor**, on three rows of the stability policy:
  - moving a refusal earlier so that the same input carries a different
    `code`: a Data Center create that Jira answered `BAD_REQUEST` is now
    `FIELD_NOT_ON_SCREEN`, `UNKNOWN_ISSUE_TYPE` or `UNKNOWN_PROJECT`, and
    `--dry-run` refuses it where it exited 0;
  - changing text that was stable for an input: a Cloud sprint field's text
    is now child elements;
  - refusing an input that used to be accepted: `--field thumbnail`,
    `--field Images`, and on Cloud `--field issuerestriction` and
    `--field 'Restrict to'`.

  If you branch on `BAD_REQUEST` from a Data Center create, branch on those
  three codes. If you read a Cloud sprint field's text, read its `<sprint>`
  children, or its names in a TSV column.
- Everything else is additive: a `retryable` corrected where it contradicted
  what the write had done, a credential flag that now has the effect it
  described, rows `issue changes` left out, a listing that answers where it
  was refused, a refusal and a warning about a body no row prints removed, and
  reworded remedies.
- **More requests:** a Data Center `issue create` reads its create screen, two
  GETs (the project's issue types, then the type's fields, one more per
  hundred fields), cached for a day per project and type. A create the cached
  screen would refuse reads it again first. A run under `--max-requests` with
  a budget that was exactly enough may now stop as `REQUEST_BUDGET_EXCEEDED`.

## [0.25.1] - 2026-12-14

**Take this one whichever commands you use**, for a standard-library fix: the
binaries are built with Go 1.26.12, where 0.23.1 through 0.25.0 were built
with 1.26.11. 1.26.12 fixes three advisories that `govulncheck` reports
reachable from this code:

- `GO-2026-7052`, `net/http/httputil`: excessive CPU usage in ReverseProxy when
  forwarding many trailers.
- `GO-2026-7051`, `net/http`: excessive CPU consumption in IDNA processing.
- `GO-2026-7049`, `net/http`: an HTTPS proxy's HTTP/2 connection pooled under
  the target's authority.

The paths `govulncheck` prints run through the client `jr` makes every request
with. Which of them a client is exposed to has not been judged; the toolchain
moved so that the question does not have to be (PR 319).

**And take it if you read Cloud issues made from a template.** Since 0.24.2 a
description with a coloured heading comes back as the ADF document, which keeps
the record and leaves you walking JSON to read it. `--lossy-body` reads it as
markdown instead, without the colour, and says so (issue 315).

### Added

- **`--lossy-body` reads a Cloud body as markdown without the marks markdown
  cannot hold.** On `issue get`, `issue list`, `issue comment list`,
  `issue worklog list` and `issue activity`. The marks dropped are colour,
  highlight, underline, sub- and superscript, an inline comment's anchor, a
  border, and alignment or indentation where they sit on text; the characters
  they sat on are all kept. Measured on the story that raised it, 68 KB of
  document was three coloured headings away from 15 KB of markdown (PR 318).

  ```xml
  <description format="markdown" lossy="true"><![CDATA[### User Story
  ...
  ```

- **A body the flag dropped something from says `lossy="true"`** on its
  element, and a `BODY_MARKS_DROPPED` warning on stderr names the body, the
  marks with how many of each, and where the first sat:

  ```text
  the description of ENG-1 is markdown without the marks markdown cannot hold, lossy="true": dropped textColor x3, the first at doc > heading > text
  ```

  A body nothing was dropped from carries neither, so an absent `lossy` still
  means the markdown is the whole document. Do not write a lossy body back to
  Jira unless losing the colour is what you mean.
- **It answers where a document is refused today:** in the TSV body column of
  `issue list --field description` or `--with-comments`, `issue comment list`,
  `issue worklog list` and `issue activity`, and under
  `issue activity --body-chars`, which cannot cut a document but can cut
  markdown.
- Only those marks are dropped. A mark `jr` does not know, a merged table
  cell, a layout or a macro is treated exactly as it is without the flag. On
  Data Center the flag changes nothing.
- `--lossy-body` beside `--raw-body` is refused as `LOSSY_BODY_AND_RAW_BODY`,
  exit 2, before any request, and it joins the flags `--raw-field` refuses
  (`RAW_FIELD_ALONE`).

### Documentation

- `docs/output-contract.md` has a section on the lossy body and a row for
  `BODY_MARKS_DROPPED`; `docs/troubleshooting.md` has entries for
  `BODY_MARKS_DROPPED` and `LOSSY_BODY_AND_RAW_BODY`, and points
  `ADF_UNREPRESENTABLE` and `BODY_KEPT_AS_ADF` at the flag. The skill's
  gotchas say when to reach for it.

### Output contract

- `issue.list` v11, `issue.get` v13, `issue.comment.list` v3,
  `issue.worklog.list` v3 and `issue.activity` v4 add an optional `lossy`
  attribute to a body element, written only under `--lossy-body` and only on
  a body something was dropped from. `issue.comment.add` and
  `issue.worklog.add` do not move.
- New warning `BODY_MARKS_DROPPED`, new error `LOSSY_BODY_AND_RAW_BODY`.
- **Priced a patch.** Every change is additive: a new flag, an optional
  attribute, a warning code, and a refusal of a flag combination that did not
  exist before. An invocation that worked on 0.25.0 answers with the same
  content, and only the `v` of those five kinds moves.

## [0.25.0] - 2026-12-09

**Take this one if you set a paragraph custom field on Cloud, or run
`issue activity` over busy issues.** `--field 'Acceptance Criteria=...'` was
refused by Jira Cloud after a dry run that passed (issue 311), and
`issue activity` exited 3 without saying which issue to go and read, sometimes
over comments older than the window it was asked for (issue 310). The minor
position moves for one change: a timestamp from Jira that lands outside the
years 0000 to 9999 is now refused under a different `code` (issue 307).

### Fixed

- **`--field` on a rich-text field sends a document on Cloud.** A paragraph
  (multi-line text) custom field and the system Environment field report their
  schema type as `string`, and Cloud takes an Atlassian Document for both. A
  plain string was answered `BAD_REQUEST`, "Operation value must be an
  Atlassian Document", and only on the real write: `--dry-run` printed the
  string and exited 0. On `issue create` and `issue edit` the value is now
  read by `--body-format` exactly as `--description` is: sent as text by
  default, converted from `markdown`, or taken as a document with `adf`. A
  value the format cannot read is refused before anything is sent, and the dry
  run prints the document that will be. Data Center stores both fields as text
  and is unchanged, `--body-format` included (PR 313).
- **An `issue activity` warning names what was clipped.** When a comment
  thread, a worklog or a changelog was cut short by the server, the exit 3
  warning said `element event` and told you to read "that subresource with the
  command that pages it", naming neither the issue nor the subresource. The
  rows could not say either: they are events that passed `--user` and
  `--kind`, and the clipped issue need not hold one. The warning now lists
  each clipped source, and its `read` is the command to run:

  ```text
  clipped/source/@issue  ENG-412
  clipped/source/@name   comments
  clipped/source/@count  20
  clipped/source/@total  50
  clipped/source/@read   jr issue comment list ENG-412 --limit all
  ```

  (PR 312).
- **`issue activity` no longer exits 3 over entries the window excludes.**
  Cloud inlines the newest twenty comments of a longer thread. When the oldest
  of those is already before `--since`, everything left out is older still,
  and nothing the window can hold is missing: the run is complete and exits 0.
  The same holds for a changelog past a hundred saves, which is read for its
  newest hundred. Worklogs still count, because they arrive oldest first and
  are dated by when the work started (PR 312).

### Changed

- **A timestamp Jira sends that falls outside the years 0000 to 9999 in UTC
  is refused as `MALFORMED_TIMESTAMP`, exit 9**, naming the field and carrying
  the value as sent. A `9999-12-31` meaning "never", on a site whose
  timestamps carry an offset west of UTC, is such a value: it lands in year
  10000, which RFC 3339 cannot spell. It used to be refused as
  `SCHEMA_VIOLATION`, whose remedy reports a bug in this tool, and in the
  change feed it marked the page short. The remedy now says to correct the
  date in Jira (PR 309).

### Documentation

- `docs/output-contract.md` describes the `clipped` list and when a source
  counts as clipped, and `docs/troubleshooting.md` shows the warning and has
  an entry for `MALFORMED_TIMESTAMP`.

### Output contract

- No kind's schema version moves.
- The `RESULT_TRUNCATED` warning gains an optional `clipped` list on
  `issue activity`. It is a list in every format: `clipped.source` is an array
  in JSON and YAML for one entry as for several. The warning's `v` stays `1`.
- **Priced a minor**, on one row of the stability policy: moving a refusal so
  that the same input carries a different `code` (`SCHEMA_VIOLATION` to
  `MALFORMED_TIMESTAMP`). If you branch on `SCHEMA_VIOLATION` to catch a date
  out of range, branch on `MALFORMED_TIMESTAMP`.
- Everything else is additive: an optional element on a warning, an input
  Cloud refused that is now accepted, and a value corrected where it
  contradicted the command's own account. That last one has a reader. An
  `issue activity` run that reported `complete="false"` at exit 3 for a window
  it held whole now reports `complete="true"` at exit 0, so a script that
  treated that exit 3 as "go and read the comments" will no longer see it
  where there was nothing in the window to read.

## [0.24.2] - 2026-12-07

**Take this one if you read Cloud issues whose descriptions come from an
issue template.** A description holding a single construct markdown cannot
represent, most often a coloured heading, made `jr issue get` exit 2 with
`ADF_UNREPRESENTABLE`, and the summary, status, parent and precondition were
lost with it (issue 305). Reads now answer, with that one body reported as
the document Jira sent and a warning saying so. No kind moved.

### Fixed

- **A body markdown cannot hold no longer costs the record.** On Cloud, a
  description, comment or worklog note holding coloured text, underlined text
  or another construct with no markdown spelling is reported exactly as Jira
  stored it, with `format="adf"` on its element, the attribute `--raw-body`
  and the write echo already set. Every other body in the same answer is
  still markdown. This covers `issue get` in every format (with or without
  `--with-comments`), and `issue list`, `issue comment list`,
  `issue worklog list` and `issue activity` under `--format xml`, `json` or
  `yaml` (PR 306).
- **Each body kept that way carries a `BODY_KEPT_AS_ADF` warning** on stderr,
  naming the body, the construct and where it sits, so a caller expecting
  markdown is told rather than left to notice. The message reads:

  ```text
  the description of ENG-1 is reported as the document Jira sent, format="adf": the document contains coloured text, which markdown cannot represent, at doc > heading > text
  ```

  It is written only for a body the command prints: `issue activity` decodes
  bodies its filters and `--limit` then discard, and those are not warned
  about. `--raw-body` asks for every body as the document, so it warns about
  none. The `comment add` and `worklog add` echo already reported such a body
  as the document, and now warns as well.
- **`issue activity --no-body` no longer refuses over a body it does not
  print.**

### Changed

- **Two places still refuse, with a remedy that works there.** A TSV
  collection that writes bodies as a column (`issue comment list`,
  `issue worklog list`, `issue activity`, and `issue list` with
  `--field description` or `--with-comments`) cannot say a cell is a document
  rather than markdown, so it still exits 2 with `ADF_UNREPRESENTABLE`; the
  remedy now names `--format xml`, `json` or `yaml`, and no longer names
  `--raw-body`, which `issue list` does not declare. `issue activity
  --body-chars` still refuses in every format, because a document cut short
  is not a document; the remedy now says to drop the bound.
- **The `ADF_UNREPRESENTABLE` remedy says what `--raw-body` leaves alone**:
  it emits every body as the document Jira sent and changes nothing else in
  the output.
- A body Jira sends that is not a document jr can parse is still
  `MALFORMED_ADF`, exit 9.

### Documentation

- `docs/troubleshooting.md` has entries for `ADF_UNREPRESENTABLE` and
  `BODY_KEPT_AS_ADF`, and the skill's gotchas explain when a Cloud body comes
  back as a document.

### Output contract

- No kind's schema version moves. `format="adf"` was already a declared
  value of the body's `format` attribute.
- **Priced a patch**, on three rows of the stability policy: accepting an
  input that used to be refused (every read above that now answers), adding
  a warning `code` (`BODY_KEPT_AS_ADF`), and rewording an error's `remedy`
  with its `code` and exit unchanged (`ADF_UNREPRESENTABLE`). Nothing that
  answered before now refuses. If you worked around the refusal by rerunning
  with `--raw-body`, the first call now answers, and the `format` attribute
  on each body says which form it is in.

## [0.24.1] - 2026-11-25

**Take this one if you, or an agent, run `jr issue activity --user` across
more than one project.** When such a sweep was too large to answer, the
`SWEEP_TOO_LARGE` refusal said to narrow it with `--jql` and did not say with
what (issue 302). It now spells out the clause for that person, ready to
paste. No kind moved.

### Changed

- **`SWEEP_TOO_LARGE` names the `--jql` that narrows a `--user` sweep.** With
  `--user` and no `--jql`, the `remedy` carries the person's involvement: the
  fields `issue list --involving` covers, plus the status changes they made.
  It names `currentUser()` where that was typed, and otherwise the id the
  deployment puts in JQL, an accountId on Cloud and a username on Data
  Center, shell-quoted. It says what the clause misses, as the docs do: a
  comment, or a change to a field other than status, on an issue the person
  is not otherwise tied to. With `--jql` given, or without `--user`, the
  remedy reads as it did (PR 303).

  ```json
  "remedy": "narrow the candidates with --project, a shorter --since, or the person's involvement, --jql 'assignee = currentUser() OR reporter = currentUser() OR creator = currentUser() OR worklogAuthor = currentUser() OR status CHANGED BY currentUser()', which misses a comment, or a change to a field other than status, on an issue they are not otherwise tied to; or pass --max-requests 63 or more to accept the cost"
  ```

### Output contract

- No kind's schema version moves.
- **Priced a patch.** The `SWEEP_TOO_LARGE` `remedy` is reworded with its
  `code` and exit unchanged, which is the stability policy's row for
  rewording an error.

## [0.24.0] - 2026-11-16

**Take this one if you installed with Homebrew and ever ran
`jr skill --dir`.** Pointed at a symbolic link, such as the one the Homebrew
recipe makes from `~/.agents/skills/jr` into the keg, `--dir --force`
rewrote the keg's `SKILL.md` and references and exited 0, leaving the path a
link (issue 299). A link is now refused, with or without `--force`, as
`DESTINATION_IS_LINK`. The same input carries a different `code`, which is
why this release takes the minor position. No kind moved.

### Fixed

- **`jr skill --dir` refuses a symbolic link, even with `--force`.** What the
  link points to is another install's skill, and `--dir` never removes what it
  did not write, so it neither writes through the link nor replaces it. The
  `detail` names where the link points, and the `remedy` says to leave it or
  remove the link itself (PR 300).

  ```xml
  <error v="1">
    <code>DESTINATION_IS_LINK</code>
    <message>/Users/you/.agents/skills/jr is a symbolic link, and --dir does not write through one, even with --force</message>
    <detail>it points to /opt/homebrew/opt/jr/share/jr/skill</detail>
    ...
  </error>
  ```

- **The documented skill links replace an earlier install** rather than
  landing inside it. `ln -s` onto a folder, from an earlier `--dir` or a copy,
  puts the link inside the folder and exits 0, and the agent goes on reading
  the old copy. Each `ln -s` block in the README and `docs/recipes.md` now
  removes the destination first and runs `readlink` after, which prints the
  skill's path or nothing. The recipe's third repository link, into
  `.agents/skills/jr` from inside the clone, failed because this repository
  has no `.agents/skills`; a sentence on linking one project replaces it.

### Output contract

- No kind's schema version moves.
- **Breaking**, under the row for the same input carrying a different `code`:
  `jr skill --dir PATH`, where PATH is a symbolic link, reports
  `DESTINATION_IS_LINK` (exit 7, nothing written). A link to a folder holding
  the skill reported `DESTINATION_EXISTS` (exit 7), and a dangling link
  `SKILL_UNWRITABLE` (exit 1).
- With `--force`, or at a link to an empty folder, the same invocation exited
  0 having written through the link. Those alone are additive, a wrong answer
  now refused.
- `docs/troubleshooting.md` gains `DESTINATION_IS_LINK`.

## [0.23.1] - 2026-11-16

**Take this one whichever commands you use**, for a standard-library fix: the
binaries are built with Go 1.26.11, where 0.23.0 and every release back to
0.20.3 were built with 1.26.10. 1.26.11 fixes one advisory that `govulncheck`
reports reachable from this code:

- `GO-2026-6859`, `net/http`: HTTP/1 server crash due to MaxBytesReader header
  race. `jr` runs no HTTP server. `govulncheck` reports it because the fixed
  code is in `net/http`, and the paths it prints run through the client `jr`
  makes every request with. Whether a client is exposed to a server-side race
  has not been judged; the toolchain moved so that the question does not have
  to be.

### Changed

- Help shows a bool flag's value syntax, `--debug[=true|false]`, from pflag
  1.1.0. Every bool flag takes `--flag=false`, as it did before.
- A typed flag given a value it cannot parse says what it wanted, where it
  quoted Go's parser. The `code` is still `INVALID_USAGE` and the exit still 2:

  ```xml
  <message>invalid argument "abc" for "--retries" flag: must be an integer</message>
  ```

  It read `strconv.ParseInt: parsing "abc": invalid syntax` after the colon,
  and `--debug=maybe` now reads `must be true or false`. One loss: an integer
  too large for its flag also reads `must be an integer`, where it used to say
  `value out of range` (spf13/pflag#544).

### Internal

- Go 1.26.11 (PR 294).
- `github.com/spf13/pflag` 1.1.0 (PR 290), `golang.org/x/term` 0.48.0 and
  `golang.org/x/sys` 0.50.0 (PR 295).
- The Windows gate tries Chocolatey's install of make three times, a minute
  apart. The feed answered a 504 before any test ran on the first attempt at
  0.20.0 and on a pull request since, and each time the only fix was a re-run
  (PR 297).

### Output contract

- No kind's schema version moves.
- Help is not a result document, so its new flag syntax moves no kind.
- **Priced a patch.** A parse error's `message` is reworded with its `code` and
  exit unchanged. The stability policy's row for rewording an error named only
  `remedy` and `detail`, which left `message` under the stable-text row and
  this release a minor; the row now names `message` too, for the reason it
  already gave: `code` is what a program branches on.

## [0.23.0] - 2026-11-10

**Read this one if anything branches on `BAD_REQUEST` from `issue edit` on
Data Center.** An edit naming a field the issue's edit screen does not hold
was approved by `--dry-run` and then refused whole by Jira, dropping every
other change sent beside it (issue 291). It is now refused before anything is
sent, as `FIELD_NOT_ON_SCREEN`, exit 2, and `--dry-run` refuses it too. The
same input carries a different `code`, which is why this release takes the
minor position. No kind moved.

### Fixed

- **`issue edit` on Data Center is held to the issue's edit screen.** It reads
  `editmeta` before it previews or sends, one request, and refuses a field the
  screen does not hold with nothing sent. The `message` names the field by id
  and name, the `detail` lists every field the screen does hold, and the
  `remedy` says what to drop to apply the rest (PR 292).

  ```console
  $ jr issue edit ENG-7 --summary "New summary" --field 'Story Points=5' --dry-run
  ```

  ```xml
  <error v="1">
    <code>FIELD_NOT_ON_SCREEN</code>
    <message>customfield_10110 (Story Points) is not on the edit screen of ENG-7</message>
    ...
  </error>
  ```

- **`issue sequence` no longer refuses a Cloud edit that Cloud makes.** Its
  pre-flight held every edit step to `editmeta` on both deployments, and on
  Cloud an edit was measured setting and storing fields its `editmeta` does
  not list. The screen is now checked on Data Center only, by both commands.
  Whether Cloud refuses such a field to a credential without administration
  has not been measured.

### Output contract

- No kind's schema version moves.
- **Breaking**, under the row for the same input carrying a different `code`:
  on Data Center, `issue edit` setting a field off the issue's edit screen
  reports `FIELD_NOT_ON_SCREEN` (exit 2, nothing sent) where Jira's refusal
  reported `BAD_REQUEST` (exit 2). Under `--dry-run` the same invocation
  exited 0 and now refuses.
- On Cloud, an `issue sequence` edit step is no longer refused as
  `FIELD_NOT_ON_SCREEN`; that plan is now written. Additive: an input that
  was refused is accepted.
- `docs/output-contract.md` gains the `issue edit` row and the request it
  costs, `docs/troubleshooting.md` rewrites `FIELD_NOT_ON_SCREEN` for both
  commands, and `docs/recipes.md` and the skill say the screen is Data
  Center's.

## [0.22.2] - 2026-11-06

**Take this one if you run `issue activity` or poll `issue changes` on Cloud.**
An issue edited more than forty times was reported clipped and left
unread, so `issue activity` exited 3 and a poll over it issued no cursor at
all: one busy issue stalled `issue changes` until it left the window. It is
now read whole (PR 288). Nothing a script parses has changed shape.

### Fixed

- **A clipped Cloud changelog is read whole.** Cloud inlines the newest forty
  saves of an issue's changelog in a search and says how many it holds. Both
  feeds now spend one further request on Cloud's paged changelog for an issue
  the search cut off, the way worklogs already were, and nothing for one it
  did not. That request reads up to a hundred saves, so an issue with forty to
  a hundred is complete, and a run over it exits 0 where it exited 3.
- **`issue changes` issues the cursor it withheld** for such an issue, so the
  next poll starts where this one ended rather than from the same window.
- An issue past a hundred saves is read for its newest hundred, not its
  oldest, and is still reported clipped, exit 3, with no cursor.
  `issue history` reads it in full.
- The `--max-requests` floor `issue activity` states for a sweep leaves this
  request out, as it leaves out the worklog one: an issue past forty saves on
  Cloud costs one more than the floor.

### Output contract

- No kind's schema version moves.
- A run over a Cloud issue with forty to a hundred saves is complete where it
  was partial. Additive, under the row for populating what was already
  declared: the rows and the `complete` attribute were always there, and
  more inputs now fill them.
- `docs/output-contract.md` says how the changelog is topped up and where it
  still clips; `docs/recipes.md` and `docs/troubleshooting.md` follow.

## [0.22.1] - 2026-11-06

**Take this one if you pass `--max-requests`.** The flag bounds a run from
above and never said what number to give it, so a caller guessed: too low and
a legitimate `issue list --limit all` exits 3 partway, too high and the flag
bounds nothing. A run can now say what it will cost before it spends anything,
and a run given a budget says what it spent of it. Nothing a script already
reads has moved.

### Added

- **`--explain-cost` says what a run will cost.** A new global flag. Instead of
  running, the command answers with a `request.cost` document: how many
  requests the invocation would make, split by what each one is for. That
  number is the `--max-requests` the run needs. `issue list` is the first
  command to price itself (PR 286).

  ```console
  $ jr issue list --jql 'labels = flaky' --limit all --explain-cost
  ```

  ```xml
  <result kind="request.cost" v="1" site="https://acme.atlassian.net" project="ENG">
    <cost requests="14" approximate="true" retries="3" spent="2">
      <steps count="2">
        <step name="preparation" requests="1"/>
        <step name="search" requests="13" rows="1250" page-size="100" paging="cursor"/>
      </steps>
    </cost>
  </result>
  ```

- **Preparation is measured, not predicted.** The flag runs validation exactly
  as a run would, so the deployment probe on a cold cache and the server-side
  check of a raw `--jql` are counted because they were made, and an invocation
  that would be refused is refused rather than priced.
- **The search is sized by one count**, the one `issue activity` already
  spends to size its sweep, and paged with the walk's own arithmetic. Data
  Center's count is exact. Cloud's is an estimate, and the document says
  `approximate="true"`. A Data Center offset page after the first re-reads one
  row, so at the largest page size 200 issues are three pages, not two.
- A Cloud search over one project that comes back empty asks afterwards
  whether the project exists. That request is a `check` step, present only
  when it will be made.
- Retries are named in `retries`, not predicted. `spent` says what the answer
  itself cost: the preparation and the count.
- Refused with `INVALID_USAGE`, before any request: beside `--explain` or
  `--describe`, beside `--page-token` (a Cloud cursor is opaque, so what lies
  past it cannot be sized), and on any command other than `issue list`.
- **A run given `--max-requests` says what it spent of it**, as the
  `REQUESTS_SPENT` warning on stderr:
  `N of M requests spent, retries included`. A run without a budget says
  nothing, so an agent that never asked pays nothing to read it.

### Output contract

- `request.cost` v1 is a new kind. Additive, under the row for adding a kind:
  only an invocation carrying `--explain-cost` emits it, and that flag was
  refused as unknown until this release, so no invocation a consumer already
  makes sees it.
- `REQUESTS_SPENT` is a new warning code. Additive, and it bumps no kind.
- No existing kind's schema version moves.
- `docs/output-contract.md` gains "`--explain-cost` answers with what the run
  would spend" and the warning's row. `docs/invariants.md` gains "A stated
  cost is what the run spends", and `docs/troubleshooting.md` says how to size
  a budget under exit 3.

## [0.22.0] - 2026-11-05

**Read this one if anything branches on `NOT_FOUND` after a delete.** A delete
Jira carried out while a proxy in front of it answered 503 was reported as
`NOT_FOUND`, exit 5, by the run that had just removed it. It is now
`OUTCOME_UNKNOWN`, exit 9, not retryable. The same failure carries a different
code and exit, which is why this release takes the minor position. Nothing
else a script reads has moved.

### Fixed

- **A delete found gone on its resend is not reported as missing.** `jr` sends
  a `DELETE` again after a 5xx or a dropped connection, as HTTP allows, and
  Jira Cloud answers a second delete of an issue, a comment, a worklog or a
  link with 404 (measured 2026-11-05). So `issue delete`,
  `issue comment delete`, `issue worklog delete` and `issue link remove` could
  say that what they named did not exist, after deleting it. A 404 cannot say
  whether the first attempt removed it or it was never there, so that is now
  `OUTCOME_UNKNOWN`, and its remedy says that sending it again settles nothing
  (PR 284).
- A 404 after a 429, which Jira refuses before doing anything, or after a
  connection that never opened, is still `NOT_FOUND`, and so is a 404 on a
  `PUT`, which removes nothing. `issue watch --remove` was never affected:
  Jira answers a second removal with 204.

### Internal

- `scripts/ci-wait` reads a request GitHub failed as no answer. A 500 with an
  empty body on the check-runs endpoint ended it with exit 1, its code for a
  failed check, and "unexpected end of JSON input", and `scripts/land` gave up
  on a green pull request. It now names the request and the status, reads the
  same check runs through GraphQL, and waits when both fail, so an outage ends
  in the timeout's exit 2 (PR 283).
- A test holds every request the transport may resend to `update` operations
  that are safe to apply twice, and reads the source for any new one, so a
  `PUT` that posts a comment cannot arrive unnoticed (PR 282).

### Output contract

- No kind's schema version moves.
- **Breaking**, under the row for the same input carrying a different `code`:
  a `DELETE` answered with a 5xx or lost, and then 404 when it was sent again,
  reports `OUTCOME_UNKNOWN` (exit 9, `retryable` false) where it reported
  `NOT_FOUND` (exit 5).
- `docs/output-contract.md` says so under Idempotency and in the
  `OUTCOME_UNKNOWN` row, and `docs/troubleshooting.md` gains the delete case
  and what to read instead of deleting again.

## [0.21.0] - 2026-11-05

**Read this one if anything parses `issue activity`.** It now reports creating
an issue as an event, and that event appears in the default feed, so a
consumer that branches on an event's `kind` meets a value it has not seen
(issue 278). That is why this release takes the minor position. The feed as
it was is one flag away:
`--kind comment --kind transition --kind field --kind worklog`.

**And take it if you pass `--field` with a date or time field.** A requested
`resolutiondate`, `lastViewed` or datetime custom field was written exactly as
Jira sent it, in the server's zone and not in RFC 3339, beside built-in
timestamps that were (issue 277).

### Added

- **`issue activity` reports a creation.** A `created` event is written when
  an issue's `created` timestamp falls inside the window, with `at` that
  timestamp and `author` the issue's creator. The changelog has no entry for a
  creation on either deployment, so before this an issue somebody filed showed
  up only through what they changed on it afterwards, and an issue filed for a
  colleague and then given an epic read as "set an epic link on a colleague's
  ticket".

  ```console
  $ jr issue activity --since -7d --user currentUser
  at                    issue  kind     author        field      time-spent  from  to     body
  2026-11-04T19:18:51Z  ENG-2  field    Ada Lovelace  Epic Link                    ENG-9
  2026-11-04T19:12:22Z  ENG-2  created  Ada Lovelace
  ```

- **The creator, not the reporter.** `reporter` can be set to anybody, and an
  issue filed on somebody else's behalf is reported by them; `--user` matches
  whoever filed it. `--kind created` asks for creations alone, and costs no
  projection at all.
- The search asks Jira for `creator` only when created events are wanted.
  `--kind` without `created` sends exactly the request it did in 0.20.4.

### Fixed

- **A requested datetime field is a timestamp.** A `--field` the site's
  catalogue types `datetime` is written as `created` and `updated` are: RFC
  3339, in UTC to the second, and in the zone `--tz` names. Before this, one
  row could carry `updated` as `2026-11-04T18:50:16Z` and `resolutiondate`,
  the same instant, as `2026-11-04T13:50:16.000-0500`, which no date flag
  would take back, and `--tz` moved only the first.
- A value in such a field that does not parse is refused as
  `MALFORMED_TIMESTAMP`, as an unreadable `created` always was. A `date` field
  such as `duedate` is unchanged: a calendar date has no zone, and Jira already
  sends `YYYY-MM-DD`.

### Output contract

- `issue.activity` is **v3**: the event `kind` enum gains `created`, and the
  default feed emits it. **Breaking**, under the row for a kind an existing
  command starts emitting: the enum is closed and branching on it is what it
  is for. Nothing else in the event's shape moved.
- No other kind moved. A requested `datetime` field on `issue.list` and
  `issue.get` changes its text from Jira's spelling to RFC 3339 in UTC; its
  declared type is still `string`. The contract already said every timestamp
  `jr` emits is RFC 3339 in UTC, so this is priced as a correction: patch, on
  its own.
- `docs/output-contract.md` gains "Creating an issue is an event", and its
  open-shape section says which requested fields are timestamps.

## [0.20.4] - 2026-11-04

**Take this one if you pass `--field key`, or keep the key in a context's field
set.** Through 0.20.3 it added an `issuekey` column that was empty on every row,
and an element saying the issue had no key (issue 274).

### Fixed

- **Naming the key adds nothing.** `--field key` resolves to Jira's `issuekey`
  field, and Jira never sends a value for it there: the key is the issue's own
  top-level property, already the first column. `jr` asked for it, found
  nothing, and reported `<issuekey name="Key" set="false"/>` beside
  `key="ENG-102"`, with a TSV `issuekey` column empty on every row. Naming the
  key now does what naming `summary` always has, which is nothing, because it
  is already there. The same holds for every spelling that reaches it: `key`
  and `issuekey`, and on Cloud `id`, `issue` and `workItem` too. `issue list`
  and `issue get` print the same bytes with the flag as without it.
- Measured on Jira Cloud. There, every built-in field arrives in `fields` when
  asked for except the key, `thumbnail`, `issuerestriction` and an unset
  `parent`. Data Center 10.3.26 reports the key the same way, from the issue.
  Two of those are not fixed here: `--field thumbnail` still says `set="false"`
  on every issue, and `--field issuerestriction` still prints raw JSON.

### Output contract

- No kind moved. Under `--field key`, `issue.get` and `issue.list` no longer
  carry an `issuekey` element, and TSV no longer has an `issuekey` column. The
  element was in the open part of the shape, and its `set="false"`
  contradicted what the contract says that attribute means, so this is priced
  as a correction: patch.

## [0.20.3] - 2026-11-04

**Take this one whichever commands you use**, for a standard-library fix: the
binaries are built with Go 1.26.10, where 0.20.2 and every release back to
0.19.8 were built with 1.26.9. 1.26.10 fixes one advisory that `govulncheck`
reports reachable from this code:

- `GO-2026-6809`, `crypto/x509`: distrust compromised intermediate
  certificates. The path runs through verifying the Jira server's certificate
  chain, which `jr` does on every TLS request.

**And take it if you attach files, comment or log work between guarded
writes.** An upload, a comment or a worklog moves the issue's `updated` as an
edit does, so a guarded edit after your own upload was refused `STALE_WRITE`
and the only way on was another `issue get` (issue 270). The six writes that
change one issue without editing it now take the same two flags as edit:

```console
$ p=$(jr issue get ENG-101 --format json | jq -r '.issue.precondition')
$ p=$(jr issue attachment upload ENG-101 ./repro.py --if-unchanged "$p" \
        --precondition --format json | jq -r '.attachment["next-precondition"]')
$ jr issue edit ENG-101 --description-file desc.txt --if-unchanged "$p"
```

- `--if-unchanged` and `--precondition` on `issue attachment upload`,
  `issue comment add`, `edit` and `delete`, and `issue worklog add` and
  `delete`. The guard is compared before the write and before a `--dry-run`
  preview; on the two deletions `--yes` confirms the deletion and does not
  replace the check.
- The token is on the element the write reports, so read it from
  `.attachment`, `.comment` or `.worklog`, not `.issue`.
- Guard the first write as well as asking it for the token: a token read after
  an unguarded write includes whatever changed between your read and that
  write. Every write with `--precondition` now has `--if-unchanged`, and a test
  keeps it that way.
- If the write lands and the read after it fails, the result still says what
  landed ("comment 10099 was added to ENG-101"), and the error is never
  retryable: retrying a comment posts it twice.
- Measured on Jira Cloud and Data Center 10.4.0, and the upload-then-edit chain
  is recorded from both. Every one of the six moves `updated` on both. So does
  watching or unwatching an issue on Cloud, though not on Data Center, and
  neither a comment nor a watch is in the changelog: a guarded write can be
  refused for a change `jr issue history` does not show.

Nothing changed for anybody who does not use the new flags, except that the
six kinds report a new schema version in `v`.

### Documentation

- docs/output-contract.md: which writes take the guard, where their token is,
  and what moves it on each deployment.
- docs/recipes.md: attach the evidence, then rewrite the description.
- docs/troubleshooting.md: `STALE_WRITE` after your own upload or comment, and
  why the changelog cannot tell you a change was yours.
- docs/invariants.md: the guard and the read-back come as a pair.
- The skill: the same chain, and the `.attachment|.comment|.worklog` paths.

### Internal

- Go 1.26.10 (PR 272).
- Recordings from Jira Cloud and Data Center of an upload guarded and read
  back, then an edit guarded by its token. The fixture replayer now sets a
  multipart boundary aside when it matches a body, which is what lets an
  upload be recorded at all; every other byte, the file included, still has to
  match.

### Output contract

- `issue.attachment.upload` **v2**, `issue.comment.add` **v3**,
  `issue.comment.edit` **v2**, `issue.comment.delete` **v2**,
  `issue.worklog.add` **v3**, `issue.worklog.delete` **v2**: an optional
  `next-precondition` attribute on the record's element, present only under
  `--precondition`, and an optional `precondition` child, present only when
  `--if-unchanged` ran.
- `PRECONDITION_TAKES_NO_VALUE`, `PRECONDITION_NEEDS_A_WRITE` and
  `STALE_WRITE` can now come from those six, reached only through the new
  flags. On a sequence step, `--if-unchanged` on `comment add` is
  `STEP_TAKES_NO_PLAN_FLAG` where it was an unknown flag.
- **Priced a patch.** Each change is additive by its row. The two flags were
  unknown on these verbs, so an invocation that uses them is an input that used
  to be refused and now answers. Six kinds gain an optional attribute and an
  optional element. No invocation that worked before answers differently, and
  none makes more requests unless the new flags ask it to. No exit code changed
  meaning.

## [0.20.2] - 2026-10-20

**Take this one if you reopen issues, or write to one issue more than once
under `--if-unchanged`.** A sequence can now open with its move, so a reopen
and the changes that go with it are one plan (issue 265), and a guarded write
can hand back the precondition for the next one (issue 266).

Nothing changed for anybody who does not use the new spellings, except that
`issue edit`, `issue move` and `issue assign` report their new schema version
in `v`: a consumer pinning `v` on those three has a version to add.

**A reopen is one sequence.** `issue sequence` carried one move, as its last
step, which is a close. A reopen runs the other way round: the move first, then
the edits that belong to the reopened ticket, which a closed status can refuse
outright (the classic workflow's Closed sets `jira.issue.editable=false`).

```json
[["issue", "move", "ENG-101", "Reopen Issue"],
 ["issue", "edit", "ENG-101", "--summary", "Flaky on ARM"],
 ["issue", "comment", "add", "ENG-101", "Reopening: it came back on the ARM runners."]]
```

- One move, as the first step or the last. A move in the middle, or a second
  move, is still `TRANSITION_NOT_LAST`.
- Every step is still dry-run when the plan is written, so a field, a value, a
  person or a sprint that could never work refuses the plan before anything is
  sent. The checks that depend on the status (the permission, the edit screen,
  the assignee) wait for the move, and each later step's checks say
  `after step 1: ...`.
- The apply sends the move, runs those checks against the reopened issue, then
  sends the rest. One that fails stops the run with the issue moved and nothing
  else sent, and that step is `failed` with the check's own code. Re-applying
  the same file once it is fixed sends the rest.
- Measured against Jira Cloud. A status with `jira.issue.editable=false` has
  not been measured on either deployment; the tests stand in for one with a
  constructed issue.

**The next precondition, from the write.** A write moves the issue's
`updated`, so the token that guarded it is stale once it lands, and a chain of
guarded writes cost an `issue get` between every two.

```console
$ p=$(jr issue move ENG-101 Open --if-unchanged "$p" --precondition \
        --format json | jq -r '.issue["next-precondition"]')
$ jr issue edit ENG-101 --summary 'Reopened' --if-unchanged "$p"
```

- `--precondition` on `issue edit`, `issue move` and `issue assign` reads the
  issue back after the write and reports its token as `next-precondition`, with
  or without `--if-unchanged`. It costs one request, so it is asked for.
- It is the issue as read after the write, not the version the write made. A
  change landing in between, such as an automation rule the write fired, is
  inside it, as it would be in an `issue get` after the write.
- If the write lands and the read fails, the result still says the write
  happened and the exit is the read's. The error says not to send it again and
  is never retryable: retrying a move sends a second transition.
- A token after `--precondition` is refused as `PRECONDITION_TAKES_NO_VALUE`,
  because it belongs to `--if-unchanged`. Beside `--dry-run`, `--plan-out` or
  `--apply` the flag is `PRECONDITION_NEEDS_A_WRITE`.
- Measured against Jira Cloud. On Data Center it is covered by constructed
  fixtures and has not been run against a live server.

**`--tz` on a live Data Center.** The 0.20.1 notes said `--tz` had not been run
against a live Data Center. It has since, on 10.4.0: `issue get`, `issue list`,
`issue activity` and `issue changes` under a named zone, `local` and `account`,
`JIRA_TZ`, and a printed value given back to `--updated-after`. Nothing needed
to change.

### Documentation

- docs/output-contract.md: what a write's `next-precondition` is and what it
  is not; a sequence's first move and when the checks after it run; an
  archived project on Data Center answers a search with no rows.
- docs/recipes.md: reopening an issue and changing it, as one sequence; two
  guarded writes to one issue.
- docs/troubleshooting.md: `PRECONDITION_TAKES_NO_VALUE` and
  `PRECONDITION_NEEDS_A_WRITE`; `TRANSITION_NOT_LAST` with a move first or
  last; an archived Data Center project that reads as empty.
- The skill: `--precondition` on the first of two writes to one issue, and a
  sequence that reopens.

### Internal

- Recordings from Jira Cloud: a guarded edit, then a move guarded by the
  token the edit handed back; a reopen sequence's plan and its apply. A
  recording from Data Center of one unknown project, with its manifest row.
- golang.org/x/sys 0.49.0 and golang.org/x/term 0.47.0.

### Output contract

- `issue.edit` **v3**, `issue.move` **v4**, `issue.assign` **v3**: an optional
  `next-precondition` attribute on `issue`, present only under
  `--precondition`.
- New error codes `PRECONDITION_TAKES_NO_VALUE` and
  `PRECONDITION_NEEDS_A_WRITE`, exit 2, reached only through `--precondition`.
  On a sequence step the flag is `STEP_TAKES_NO_PLAN_FLAG`.
- `TRANSITION_NOT_LAST` no longer refuses a move as the first step.
  `issue.sequence.plan` and `issue.sequence` did not move: a first move's
  waiting checks are entries in the `checks` list the plan already had.
- **Priced a patch.** Each change is additive by its row. A first move was
  refused and now answers, and so does `--precondition`, which was an unknown
  flag: accepting an input that used to be refused. Three kinds gain an
  optional attribute. The two new codes are reached only through the new flag,
  so no invocation that worked before answers with one. No command makes more
  requests than it did unless `--precondition` asks it to.

## [0.20.1] - 2026-10-13

**Take this one if you read `jr`'s timestamps anywhere but UTC, or if a
context or a script of yours can name a project that is gone.** `--tz` writes
timestamps in a zone you name (issue 218). And on Jira Cloud an empty answer
over a project Jira does not know is now refused, where through 0.20.0 it was
reported as an empty result at exit 0.

**One consequence worth knowing before you upgrade:** on Jira Cloud, a search
over one project that reads no issue now costs a second request. A
`--max-requests` that was exactly enough for that answer is one short, and the
command stops at the budget, `REQUEST_BUDGET_EXCEEDED` at exit 3, where it
answered at exit 0. `--max-requests 1` on `issue list` is the plain case: make
it 2.

**Timestamps in a zone you choose.** Every timestamp `jr` printed was UTC,
while every date it is given is read in the Jira account's zone, so a write-up
for people in one place meant converting each one by hand.

```console
$ jr issue get ENG-101 --tz Europe/Berlin | grep -E 'created|updated'
  <created>2026-05-12T01:30:00+02:00</created>
  <updated>2026-05-12T11:10:00+02:00</updated>
```

- `--tz` takes `utc` (the default, and the same bytes as before), `account`
  (the zone on your Jira profile, for one GET to `/myself`), `local` (the
  machine `jr` runs on), or an IANA name such as `America/Chicago`. The value
  keeps its offset, so it is still one instant, still RFC 3339, and still goes
  straight back into any date flag.
- It can be asked for in three places, and the nearest wins: `--tz`, then
  `JIRA_TZ`, then a context's `tz`, which `jr context create --tz` and `jr
  context edit --tz` set and `--unset tz` clears. `jr context show` reports the
  one in effect.
- The flag exists only on a command that writes a timestamp. `jr schema
  <command>` lists it there, and `jr version --tz local` is an unknown flag.
  `JIRA_TZ` and a context's `tz` are ignored by a command with nothing to
  respell.
- Over MCP a tool call takes `tz` on the same commands, and one that names none
  falls back to the zone `jr mcp serve` was started with.
- The zone is settled before the command runs. A write under `--tz account`
  that cannot learn the zone is refused before anything is sent, so it cannot
  change Jira and then fail to say so.
- What stays in UTC: `jr doctor`, which has no `--tz`, because under `account`
  its zone would be a request made with the credential it is there to
  diagnose; every instant in a warning or an error on stderr, the `reached` of
  a walk that was cut short and the bounds in `EMPTY_RESULT` among them; and
  `version`'s `built`. A `date` has no zone and does not move.
- A zone that names nothing is `INVALID_TZ` at exit 2, and the message says
  whether it was read from `--tz`, `JIRA_TZ` or the context. An empty `--tz` is
  refused and not read as UTC. `JIRA_TZ` is checked on every command, as
  `JIRA_FORMAT` is.
- Sorting a timestamp column as text sorts it by time only in UTC. Under a zone
  with daylight saving, use `--sort` or parse the values.
- Measured against Jira Cloud. On Data Center it is covered by recorded
  fixtures and has not been run against a live server.

**An unknown project is not an empty result.** Jira Cloud answers a search over
a project it has never heard of with HTTP 200 and no rows, which is exactly
what it says of a real project with nothing in it, and `jr` passed both on as
`EMPTY_RESULT` at exit 0. A context whose project had been deleted or renamed
went on reporting that there was nothing to do.

- When `issue list`, `issue activity` or `issue changes` reads no issue at all
  over a scope of one project, it asks Jira about the project, and refuses with
  `UNKNOWN_PROJECT` at exit 5, in Jira's own words, when Jira does not know it.
  Nothing has reached stdout at that point, in any format, and an MCP caller
  gets the same refusal.
- The scope is asked about wherever it came from: `--project`, `JIRA_PROJECT`,
  or the context.
- A project that exists and holds nothing that matches is still an empty result
  at exit 0.
- The question costs one request, and only when no issue came back. An answer
  with rows is never asked about. A poll of `issue changes` that finds nothing
  updated pays it on every tick.
- Jira Cloud only. Data Center refuses such a search itself, as `BAD_REQUEST`
  at exit 2 (measured on 10.4.0), and that has not changed.
- TSV writes its header with the first row, or at the end of a collection that
  has none, so a command that reads an empty page and then refuses has written
  nothing. Output from a command that succeeds is the same bytes.

### Documentation

- docs/output-contract.md: a section for `--tz`, with what moves and what does
  not; `EMPTY_RESULT` says when a project is asked about and what that costs;
  `UNKNOWN_PROJECT` covers one project as well as a set. The stability policy
  gains a row for a command that makes more requests than it did.
- docs/troubleshooting.md: entries for `INVALID_TZ` and for `UNKNOWN_PROJECT`
  on one project.
- docs/recipes.md: writing timestamps in a zone.
- The skill tells an agent to ask for a zone and not convert by hand, and that
  no rows over a project that does not exist is an error.

### Internal

- A sweep runs every command the test harness can answer under a zone, on both
  deployments' fixtures, and fails on any timestamp left in UTC. It is the
  check for an instant built into a field declared a string, which every other
  check would pass. It found none.
- Two recordings from Jira Cloud: the empty answer over a project that does not
  exist and over one that does, which the search answers identically.

### Output contract

- `context.get` **v3** and `context.list` **v3**: an optional `tz` attribute,
  absent when no zone is set.
- `timestamp` is RFC 3339, in UTC unless a zone was asked for, and then with
  that zone's offset in the value. No kind that holds one moved, and with no
  zone asked for every document is the bytes it was.
- New error code `INVALID_TZ`, exit 2. `NO_ACCOUNT_TIMEZONE` and
  `UNKNOWN_ACCOUNT_TIMEZONE`, exit 2, are also reached by `--tz account`.
- `UNKNOWN_PROJECT`, exit 5, is also reached by one project that answers empty
  on Jira Cloud, where the result was `EMPTY_RESULT` at exit 0.
- On Jira Cloud an answer with no issues over one project costs one more
  request than it did.
- **Priced a patch.** Each change is additive by its row. `--tz` was an unknown
  flag and now answers: accepting an input that used to be refused. Two kinds
  gain an optional attribute. `INVALID_TZ` is reached only through `--tz`,
  `JIRA_TZ` or a context's `tz`, none of which `jr` read before. An unknown
  project reported as empty was a successful answer that was wrong, and an
  error code for that condition is additive. The extra request is priced by a
  row this release writes: a command that makes more requests than it did is
  additive and is listed, which is what 0.18.0 did with the request it added
  to every `issue activity` run. The reader that row costs something is the
  one named at the top of this section, whose budget was exactly enough.
- `JIRA_TZ` is a name `jr` did not read before, so no setting made for `jr` is
  refused. A shell that already exports it for something else now has it read,
  and refused on every command if it is not a zone.
- No exit code changed meaning.

## [0.20.0] - 2026-10-12

**Take this one if you ask about more than one project, and read it first if
anything you run passes `--project` twice.** `--project` now repeats where the
answer is a union over projects, and is refused where it is not (issue 216).
Through 0.19.8 a second `--project` was accepted on every command and the last
one won, without a word about the others.

```console
$ jr issue list --project OPS --project NET --project DO --updated-after -3d
```

- `issue list`, `issue activity`, `issue changes` and `jql explain` take
  several, and search `project IN ("OPS", "NET", "DO")` with every key quoted. A
  key that is a reserved JQL word, as `DO` is, needs nothing from you. The
  spelling this replaces, `--all-projects --jql 'project in (...)'`, still
  works, and still leaves the quoting and the scope to the caller.
- The result names the set. The envelope carries `projects="OPS NET DO"`, a
  list in JSON and YAML, and no `project`. One project is written as `project`,
  exactly as before, so check for either when you need to know an answer was
  scoped. `EMPTY_RESULT` says `projects=OPS NET DO`, and `SCOPE_MISMATCH`
  compares a `--jql` against the whole set.
- A key Jira does not know is refused, `UNKNOWN_PROJECT` at exit 5, in Jira's
  own words. Jira Cloud's search leaves an unknown key out of `project in
  (...)` and answers with the rest, so a mistyped key would have shortened the
  answer and said nothing. The check costs one request, and only when there are
  two or more keys.
- **Every other command refuses a second `--project`**, as `PROJECT_REPEATED`
  at exit 2, before any request. `jr board list --project OPS --project NET`
  used to list NET's boards and say nothing about OPS. Run such a command once
  per project. `jr schema <command>` reports `repeatable` on `--project` per
  command, so a caller can ask before it sends.
- A member of a repeated `--project` has to be a project key
  (`INVALID_PROJECT_KEY` otherwise), and a key given twice is one key. One
  `--project` is still passed to Jira as typed. `JIRA_PROJECT` and a context's
  `project` still hold one key each.
- `jr mcp serve` started with several projects follows the same rule: a tool
  call for a command that reads one project is refused.

**`auth login` reports the credential it stored as site-scoped.** Its result
said `site-scoped="false"` for a credential it had just stored keyed by the
site's host, where `auth status` for the same site said `true`. Only the
login's own result was wrong. How a credential is found and where it is sent
did not change.

### Documentation

- docs/output-contract.md: `repeatable` on `--project` is per command, the
  envelope's `projects`, the three codes a repeated `--project` can meet, and
  `jql.explain` v3. The stability policy's row for an answer that contradicted
  the command's own account now covers a value as well as rows.
- docs/troubleshooting.md: entries for `PROJECT_REPEATED` and for
  `UNKNOWN_PROJECT` on a set, and the reserved-word section teaches repeating
  `--project` instead of hand-written `project in (...)`.
- The skill tells an agent to repeat `--project` rather than write the JQL.

### Internal

- A registry sweep holds every command's declaration that it takes several
  projects to the accessor the command calls, with a negative control. A
  command that declared the set and read one project would be handed nothing
  and answer for the whole site.
- Three recordings: a two-project listing on Cloud whose third page crosses
  from one project to the other, and the refusal of an unknown key on Cloud and
  on Data Center 10.4.0. On Data Center a set of projects is walked by offset
  and never by issue key, because a key bound does not compare across
  projects: measured there, over two projects, to the last row.

### Output contract

- `jql.explain` **v3**: an optional `projects` list, written in place of
  `project` when the scope is several projects.
- The envelope gains an optional `projects` attribute, written in place of
  `project` for a set. It moves no kind's version: the envelope is outside
  every kind's shape.
- New error code `PROJECT_REPEATED`, exit 2. `UNKNOWN_PROJECT`, exit 5, and
  `INVALID_PROJECT_KEY`, exit 2, are also reached by a repeated `--project`.
- `auth.status`: `site-scoped` on a login's result is `true` where it was
  `false`. The kind did not move.
- **Priced a minor, on one row.** A second `--project` on a command that reads
  one project was accepted, the last key winning, and now exits 2 with
  `PROJECT_REPEATED`: refusing an input that used to be accepted. The rest is
  additive. On the four commands that take a set, the same input now answers
  for every key and not the last, and a set holding an unknown key is an error
  where it was an answer about fewer projects than were named: both are a
  wrong answer corrected, with nothing on a command line to edit. So is the
  login's `site-scoped`, under the row this release widens from rows to a
  value.
- No exit code changed meaning.

## [0.19.8] - 2026-10-12

**Take this one whichever commands you use.** Nothing `jr` does changes: no
flag, no output, no exit code. The binaries are built with Go 1.26.9, where
0.19.7 and every release back to 0.13.3 were built with 1.26.8, and 1.26.9
fixes nine advisories in the standard library that `govulncheck` reports
reachable from this code:

- `GO-2026-6603`, `net/http`: HTTP/2 server memory exhaustion due to Trailer
  headers.
- `GO-2026-6605`, `net/http`: HTTP/1 client connection desynchronization after
  CONNECT rejection.
- `GO-2026-6607`, `crypto/tls`: reject malformed ECH outer extension
  references.
- `GO-2026-6608`, `net/textproto`: memory limit bypass when parsing MIME
  headers.
- `GO-2026-6610`, `net/http`: HTTP/2 transport accepts malformed
  framing-related headers.
- `GO-2026-6611`, `net/http`: excessive CPU consumption from repeated initial
  window changes.
- `GO-2026-6612`, `net/http`: double flow control refund on HTTP/2 server
  streams.
- `GO-2026-6613`, `net/http`: HTTP/1 server connection desynchronization after
  a 2xx CONNECT response.
- `GO-2026-6617`, `net/http`: HTTP/2 server crash due to an HPACK encoder race.

Those are the advisories' own titles. "Reachable" is the scanner's word and
means the call graph gets there. Nobody has judged here which of the nine a
Jira server, or a proxy in front of one, could use against `jr`. What the
titles do say: four name an HTTP server (6603, 6612, 6613, 6617), and `jr`
listens on no socket in any profile. Two name the client (6605, 6610), and
three do not say whose side they are on.

### Internal

- `internal/render` gains the two tests the weekly mutation sweep asked for
  (issue 252). The truncation warning's `total`, and its `sort`, `order` and
  `reached`, were asserted only from `internal/cli`, and the sweep measures a
  package against its own tests. The package's count of surviving mutants
  falls from 12 to 11.

### Output contract

- No kind moved, no code was added, and no invocation is answered differently.
- **Priced a patch.** A toolchain is nothing a caller sends and nothing a
  consumer parses, so no row of the stability policy is touched and the
  default position moves.

## [0.19.7] - 2026-10-06

**Take this one if you work against more than one Jira site, or read
comment-heavy activity feeds.** Logging in to a second site now makes its
context (issue 206), and `issue activity --body-chars` keeps the first part of
each body rather than all of it or none of it (issue 219).

```console
$ printf '%s' "$TOKEN" | jr auth login --site other-company.atlassian.net \
      --email you@company.com --token-stdin
$ jr --context other-company issue list --assignee currentUser
```

- With a context already defined, a login to a site no context named stored
  the credential, reported `authenticated="true"`, and made nothing, so
  `--context` answered `UNKNOWN_CONTEXT`. It now makes a context named for the
  host's first label and reports it in `context`. The current context never
  changes.
- A context already naming the site is left alone. Naming it means the same
  host in any case, with the scheme and a trailing slash ignored and the path
  exact, so a Data Center site under `/jira` and the root of its host are two
  sites.
- The first label of a Data Center host is usually `jira`, so a second one
  often finds that name taken. Then nothing is made, the credential is still
  stored, and the warning `CONTEXT_NOT_CREATED` names the context holding the
  name and both ways out. `--context-name` names the context yourself; a name
  another site's context holds is refused as `CONTEXT_NAME_TAKEN`, exit 2,
  before the credential is checked or stored, because making it would replace
  that context.

```console
$ jr issue activity --since -1d --body-chars 120
```

- `--body-chars N` keeps the first N characters of each comment and worklog
  body, counted in code points so a cut never splits one. A cut body carries
  `truncated="true"` and the whole body's `length`; TSV gains a `body-length`
  column after `body`, filled only where the body was cut.
- A cut body does not make the result incomplete. Every event is there, and
  the exit stays 0.
- Refused before any request beside `--no-body` (`BODY_CHARS_AND_NO_BODY`),
  beside `--raw-body` (`BODY_CHARS_AND_RAW_BODY`, since an ADF document cut
  short is not a document), and below 1 (`INVALID_BODY_CHARS`).
- In markdown, a bounded feed stays one table instead of a section per event.

### Output contract

- `issue.activity` **v2**: optional `truncated` and `length` on an event's
  `body`, written only when `--body-chars` cut it. No other kind carrying a
  body moved.
- `auth.status`: `context` is now populated on a second site's login, where it
  used to be absent. The kind did not move.
- New warning `CONTEXT_NOT_CREATED`, from `auth login`.
- New error codes, each only on an invocation using one of the new flags:
  `CONTEXT_NAME_TAKEN`, `INVALID_BODY_CHARS`, `BODY_CHARS_AND_NO_BODY`,
  `BODY_CHARS_AND_RAW_BODY`.
- **Priced a patch.** Two new flags, a new warning code, new optional
  attributes, and an optional attribute populated where it was absent are each
  additive. The new refusals refuse only invocations that use a new flag, so
  nothing that worked before is refused.

## [0.19.6] - 2026-10-05

**Take this one if you sort a list and cut it short, or read jr through its MCP
server.** A list cut short under `--sort` now says how far down that order it
got (issue 217), and the MCP server's truncation warning now carries the
`total` the command line has carried since 0.19.2.

```console
$ jr issue list --updated-after -3d --sort updated --order desc --limit 100
# stderr: RESULT_TRUNCATED, count: 100, sort: updated, order: desc,
#         reached: 2026-05-09T14:20:00Z, remedy: resume with --page-token, ...
```

- `reached` is the sort field's value on the last row written, as the row
  renders it, so "every issue updated after 14:20" is a statement the warning
  supports. Rows sharing that value can sit on either side of the cut: a walk
  resumed from the token may begin on it again.
- `sort` names the field id and `order` the resolved direction. A named field
  ascends unless `--order` says otherwise, and `reached` reads the opposite way
  in each.
- The sort field is fetched for this whether or not a column shows it, and is
  not added to the rows. A `--sort` naming a field outside the default set
  (`due`, `'Story Points'`) is resolved through the field catalogue, the cached
  request `--field` makes; sorting by the key or a default field costs nothing
  more.
- The three are absent where the boundary is unknown: a list-valued sort field
  (labels, a multi-select, a sprint field), a sort the catalogue cannot name,
  and an empty value on the last row.

The MCP server built its own copy of the truncation warning and never learned
`total` when 0.19.2 added it to the command line, so a model was told
"truncated" where a terminal was told "100 of 104". Both now come from one
conversion.

### Output contract

- The `RESULT_TRUNCATED` warning gains optional `sort`, `order` and `reached`
  leaves on a cut `issue list --sort`. The warning's `v` stays 1, and no kind
  changed.
- Over MCP, the same warning now carries `total` wherever the command knows it,
  as the command line's has since 0.19.2.
- **Priced a patch.** Optional leaves on a warning, populated where they used
  to be absent; nothing a consumer reads today reads differently.

## [0.19.5] - 2026-10-02

**Take this one if your issues link outward, or your projects are filed under
categories.** Two reads the API had and this tool did not, issues 214 and 220,
both measured on Cloud and Data Center before anything was built.

`jr issue remotelink list` returns an issue's links to things outside Jira:
the web links a person pastes in, and the links an integration writes to a
commit, a build, a document. Until now `issue activity` showed a link being
added and nothing could return its URL.

```console
$ jr issue remotelink list ENG-101
id     application  relationship  title           url
10000                             Deploy runbook  https://wiki.example.com/runbook
10001  Example CI   mentioned in  Pipeline 42     https://ci.example.com/pipelines/42
```

- A link an application wrote names it, and may carry the remote side's own
  resolved state. One a person added arrives with neither: Jira sends an empty
  application object for it, and that is reported by absence, so a
  `remotelink` with no `application` is a hand-added web link.
- The id is the value an activity item names (`RemoteIssueLink` on Data
  Center, `RemoteWorkItemLink` on Cloud), so the listing resolves what the
  changelog refers to. After a removal the id resolves to nothing: read the
  links while they exist.
- `issue get --with-remote-links` folds the same set into the record. The
  endpoint serves it whole in one response on both deployments, so unlike the
  comment thread this container is never partial.

`jr project list` now reports the category a project is filed under, and can
filter by it, so "the platform team's projects" is one invocation on a site
whose categories name the owning teams:

```console
$ jr project list --category Platform --with-category
```

- The `category` element carries the server's name and id, and is absent, not
  empty, on a project with none, which is how both deployments report that.
- `--category` keeps the projects filed under that exact name, ignoring case.
  It is not a substring search, unlike `--match`: a category is a closed set
  an administrator curates, so a fragment matches nothing rather than
  guessing. A blank value is refused as `EMPTY_QUERY`.
- The filter runs client-side on both deployments, because Cloud's search can
  filter by category where Data Center's listing silently ignores the same
  parameter, and a rule only one server applies cannot be held to one answer.
- `--with-category` appends the column; the default table keeps its four
  columns, because adding one there is a breaking change.

### Output contract

- New command: `issue remotelink list`; new kind `issue.remotelink.list` v1.
- `issue.get` v12: an optional `remotelinks` container, present only with
  `--with-remote-links`.
- `project.list` v3 and `project.get` v3: an optional `category` element,
  present when the server sent one.
- New flags: `issue get --with-remote-links`; `project list --category` and
  `--with-category`. `--raw-field` refuses `--with-remote-links` beside it,
  as it refuses every document-shaping flag.
- New error code: `MALFORMED_REMOTE_LINKS`, exit 9.
- **Priced a patch.** Everything here is additive: a new command, a new kind,
  and optional elements nothing existing looks for. The three kind versions
  moved because a changed shape at an unchanged version is refused, and a
  kind's version moving decides nothing about the release by itself.

## [0.19.4] - 2026-10-02

**Take this one if you make several changes to one issue at a time.** Closing a
ticket the way a team expects is a comment, a field and a transition: three
commands, and a failure at the second leaves the issue half done with nothing
saying so. `jr issue sequence` plans them as one document and applies them in
order (issue 157). Each step is written as the command it would have been, as
JSON, and read by that command's own flags:

```console
$ jr issue sequence ENG-101 --steps-file close.json --plan-out close.xml
$ jr issue sequence --apply close.xml --dry-run
$ jr issue sequence --apply close.xml
```

- **Planning sends nothing.** Every step is dry-run as its own command, so it is
  refused where that command would be, and then checked for what the commands
  leave to Jira: the permission each step needs, every edited field on the edit
  screen, the assignee assignable, a linked issue readable, the sprint open. A
  plan with any step that cannot run is not written, and the refusal names
  every such step.
- **Applying sends nothing from the file.** The issue's baseline is compared,
  and every step is rebuilt through its own command and held byte for byte to
  what the plan recorded, so an issue changed since planning (`STALE_WRITE`) or
  a plan that drifted or was edited (`PLAN_DRIFTED`) runs nothing.
- **The first failure stops the run**, and the document says which steps were
  applied, which failed with what code, and which were not attempted; the exit
  is the failing step's. Applying the same file again resumes.
- A step is `issue edit`, `issue assign`, `issue comment add`, `issue link add`,
  `sprint add` or `issue move`, on the sequence's issue, with at most one move,
  last. Create stays its own call.

### Documentation

- docs/recipes.md closes a ticket as one sequence; docs/troubleshooting.md
  gains the sequence's refusals; the skill's workflows reference teaches it.

### Internal

- Parsing a command's flags moved from the CLI into the registry, so a step
  parses exactly as the same words do at a prompt; a sweep holds the two to one
  answer for every command.
- A plan of six steps is recorded on each deployment and replayed, so every
  read the pre-flight makes was answered by a real server.

### Output contract

- New command: `issue sequence`.
- New kinds: `issue.sequence.plan` v1, what `--plan-out` writes, and
  `issue.sequence` v1, what `--apply` reports.
- New error codes, all exit 2 unless noted: `SEQUENCE_NEEDS_A_PLAN`,
  `NO_STEPS`, `STEPS_AND_STEPS_FILE`, `INVALID_STEPS`, `TOO_MANY_STEPS`,
  `STEP_NOT_ALLOWED`, `GLOBAL_FLAG_IN_STEP`, `STEP_TAKES_NO_PLAN_FLAG`,
  `STEP_NAMES_ANOTHER_ISSUE`, `STEP_READS_STDIN`, `TRANSITION_NOT_LAST`,
  `FIELD_NOT_ON_SCREEN`, `USER_NOT_ASSIGNABLE`, `PERMISSION_DENIED` (exit 6),
  `PERMISSION_NOT_REPORTED` (exit 9), `PLAN_DRIFTED` (exit 7).
- **Priced a patch.** A new command and two new kinds only it emits are
  additive by the stability policy; no existing kind moved, nothing that ran
  before is refused or answered differently.
- No exit code changed meaning.

## [0.19.3] - 2026-10-02

**Take this one if you paste a timestamp `jr` printed back into a date flag.**
Every date flag refused the RFC 3339 instants `jr` prints, so asking what else
happened around a moment meant converting a UTC timestamp into the Jira
account's timezone by hand, and a conversion off by an hour is a complete,
exit-0 answer for the wrong window (issue 213). Every date flag now takes one:
`2026-05-12T09:00:00Z`, without seconds, with a fraction, or with a numeric
offset. JQL reads a date only to a minute of the account's clock, so `jr`
converts the instant into that zone, which costs one request to learn, and only
when a flag holds an instant.

- An instant with seconds is widened to the minute, outward: down for an
  `-after` flag and up for a `-before`, so the window sent holds the one you
  asked for. On `issue list` the new `DATE_ROUNDED` warning names the bound
  that was sent. An instant on the minute is sent exactly and nothing is said.
- On the night the account's clock goes back, a minute in the repeated hour
  names two instants, and `jr` never sends one: the bound moves on to a minute
  that names one instant, up to two hours further, and the warning says why.
- `issue activity` and `issue changes` compare each event to the instant
  itself, so their answers are exact and they never warn.
- A clock with no offset, and Jira's own `+0000` spelling, are refused as
  `INVALID_DATE`, with a hint naming the two spellings that work. On Data
  Center, `--worklog-after` and `--worklog-before` refuse an instant as they
  refuse any time of day.

**`issue changes` could skip an hour on the night the clocks go back.** Its
query bound was the window's start truncated to the minute in the account's
zone, and inside the repeated hour that minute names two instants. A server
reading it as the later one left out an hour of changes the window still
needed. The bound now moves to a minute that names one instant, as above.

### Documentation

- The recipe for meaning your own day, in docs/recipes.md,
  docs/troubleshooting.md and the skill, is one command now: send your
  midnight with your own offset, from `date -Iseconds`, and `jr` converts it.
  docs/troubleshooting.md gains `DATE_ROUNDED`.

### Internal

- `scripts/land` waits on and merges the commit its checkout holds, refuses a
  branch holding commits that are not pushed, and from a second worktree says
  where the base is checked out instead of pulling into the pull request's
  branch. It has a test now, against a bare repository and a stand-in `gh`.
- Two new invariants: no accepted date form reaches a query in a shape JQL
  refuses, and a rounded bound moves outward and never to a minute that names
  two instants. The second is a year-long sweep in eight zones, dense around
  every transition, checked against a reading that does not use the code.

### Output contract

- No kind moved.
- New warning code on `issue list`: `DATE_ROUNDED`.
- **Priced a patch.** An input that used to be refused now answers, and a
  warning code is added, and the stability policy prices both as additive.
  Nothing that ran before is refused or answered differently, except that
  `issue changes` reads the hour it used to skip on the night the clocks go
  back.
- No exit code changed meaning.

## [0.19.2] - 2026-10-01

**Take this one if a script or an agent reads a truncated result to decide what
to do next.** The `RESULT_TRUNCATED` warning carried `total`, how many rows the
whole answer held, on two commands. It now carries it wherever `jr` knows the
number: on every list that reads its whole set before `--limit` cuts it (the
board, epic, sprint, project, component, version, status, field, transition,
create-field, link and attachment lists), on `issue list` against Data Center,
whose search counts every query, and on `issue comment list` and
`issue worklog list`, whose endpoints send a count. "100 of 104" and "100 of
5,000" now read differently, which is the difference between one more page and
a narrower question (issue 217). Where nothing counts the rows, `issue list`
and `issue history` on Cloud and `user list`, there is still no `total`, and
its absence still means unknown.

**`issue activity --until` ends a window.** "What changed in the half hour
before 09:30" is one command rather than a feed trimmed by hand (issue 215).
`--since` keeps the events at or after its instant and `--until` the events
before its own, so two windows that meet share no event and miss none. It
narrows the answer and not the search: every issue updated after `--since` is
still read. A window that holds no instant is refused as `EMPTY_WINDOW`.

**`project list --match` finds projects by key or name**, ignoring case, and
repeats for any of several, in place of `--limit all` piped to `grep`
(issue 220). `jr` applies it on both deployments, so they agree, and it costs
no request, because the listing already reads the whole catalogue. A blank
`--match` is refused as `EMPTY_QUERY`, so an unset shell variable cannot list
everything as if it had been filtered.

### Documentation

- The skill's main page says that a pipe hides the exit code: `jr ... | head`
  reports `head`'s zero over a truncated result's 3 (issue 221). It was only in
  reference files an agent may never open.
- docs/troubleshooting.md gains `EMPTY_WINDOW` and `EMPTY_QUERY`,
  docs/recipes.md an incident-window recipe, and docs/getting-started.md finds
  a project's key with `--match`.

### Internal

- A fourth sweep, driven from the registry with a negative control and a
  ledger: every paginated command is cut to one row on both deployments, and
  the warning's `total` has to be the answer's size, or the ledger has to say
  why the command cannot know it. Against 0.19.1 it failed 34 runs across 17
  commands.
- The paging sweep's fake no longer sends a count on Cloud's enhanced search,
  which the real server never does.

### Output contract

- No kind moved.
- New error code, exit 2, on `issue activity`: `EMPTY_WINDOW`, for `--until`
  at or before `--since`.
- `EMPTY_QUERY`, exit 2, which `user list` gives a blank search, is also what
  `project list` gives a blank `--match`.
- **Priced a patch.** The warning's `total` is populated for inputs where it
  used to be absent, which is the stability policy's row for an optional
  element the schema already declared. `issue activity --until` and
  `project list --match` are new optional flags; nothing that ran before is
  refused or answered differently.
- No exit code changed meaning.

## [0.19.1] - 2026-10-01

**Take this one if you pass `--if-unchanged` beside `--dry-run` or
`--plan-out`.** On `issue edit`, `issue move` and `issue assign` both accepted
the token and never compared it. A dry run of a write the real run would refuse
as `STALE_WRITE` printed "would send" at exit 0. A plan was written over a
change the caller never saw: it takes fresh baselines from its own search, so
the apply that followed wrote over the change. Both compare now, and a stale
preview or plan is refused `STALE_WRITE` at exit 7 with nothing written. A
plan's token may name any issue the plan holds, where it had to name the first.

### Internal

- Three more sweeps, each driven from the registry, each with a negative
  control and a ledger that only falls:
  - every example a command publishes resolves to that command, checked with
    `--describe`, because `--help` answered a mistyped subcommand at exit 0;
  - every pair of mode flags on a command is refused, asserted by a named test,
    or open on a card, which is what found the `--if-unchanged` drop above;
  - every paginated command answers identically when the server sends one row
    per page. It found a Data Center walk that stops at a page smaller than it
    asked for and refuses the result as `PAGINATION_SHORT`, loudly rather than
    silently; carded, not yet fixed.

### Output contract

- No kind moved, and no code was added.
- **Priced a patch.** A dry run or a plan of a stale issue given
  `--if-unchanged` exited 0 and now exits 7 with `STALE_WRITE`. The old answer
  was wrong by the flag's own description, which is the stability policy's row
  for a condition that used to be reported as a success.
- A plan's `--if-unchanged` token may describe any issue the plan holds, which
  used to be refused: accepting an input, additive.
- No exit code changed meaning.

## [0.19.0] - 2026-10-01

**Take this one if anything you run passes `--idempotency-key`, or applies a
plan.** Two promises `jr` makes about writes were not kept. Both were found by
reading the code while designing something else, not by a report, and both are
the kind a test suite misses when its harness cannot produce the failure.

**A keyed create could make two issues.** `jr issue create --idempotency-key K`
that met a 503 after Jira had already made the issue, which is what a proxy
timing out in front of a slow create answers, sent the create again and
reported the second issue at exit 0. The first was an orphan nobody was told
about. The key protects a second run of the command, through the ledger; the
transport's own retry happens inside one run and never asked it. The same
replay sent a keyed `issue move` twice, reporting a move that happened as
`BAD_REQUEST`, sent every move row of a plan apply twice, and reached
`issue clone`. `jr` now never sends a write again after an answer that leaves it
unknown whether it happened, key or no key.

**A write whose outcome is unknown says so.** A 5xx, a connection that dropped
after the request went out, or a timeout on a write is now `OUTCOME_UNKNOWN`,
exit 9, with `retryable` false and a remedy that says to check before trying
again. It was `UPSTREAM_ERROR`, `NETWORK` or `TIMEOUT` with `retryable` true,
and the skill told agents to back off and retry any exit 9: for a create
without a key, that retry is the duplicate. With a key the claim stays held, so
a repeat inside ten minutes is refused as `IDEMPOTENT_IN_FLIGHT` instead of
making another.

**A dry run of an apply wrote.** `jr issue edit --apply plan.xml --dry-run`, and
the same on `issue move` and `issue assign`, applied the plan for real:
`--dry-run` was never read once `--apply` was given. The pair is now refused
with `CONFLICTING_PLAN_FLAGS` before the plan is read; the plan file is the
preview. If you ran that combination believing nothing happened, check the
issues the plan named.

**Three reads retry now.** Data Center's validating search, and Cloud's JQL
check and issue count, travel as POSTs, and a 503 on one of them was never
retried. They are marked as reads and retried like any other.

### Documentation

- docs/troubleshooting.md: `OUTCOME_UNKNOWN` replaces "A write failed and you
  do not know whether it happened", which said `jr` never replayed a write;
  `CONFLICTING_PLAN_FLAGS` gains an entry.
- docs/output-contract.md, docs/recipes.md and the skill's exit table,
  failures and workflows no longer say a key makes resending safe or that every
  exit 9 is retryable, and the plans section says the plan is the preview.

### Internal

- Two sweeps in the shape of the flag sweep: every mutating command under
  `--dry-run` with each of its flags, which may send no write, and every
  mutating command at the default retry budget against a server that applies a
  write and then answers 503, which may land no non-idempotent write twice.
  Each has a negative control and a table a new command cannot skip. The second
  found `issue clone`, which nobody had listed.
- The Data Center rig runs its Python through uv, at 3.12 or later.

### Output contract

- No kind moved.
- New error code, exit 9, never retryable: `OUTCOME_UNKNOWN`, for a write whose
  outcome is unknown. A read keeps `UPSTREAM_ERROR`, `NETWORK` and `TIMEOUT`.
- **Priced a minor, on two rows.** `--apply` with `--dry-run` on `issue edit`,
  `issue move` and `issue assign` ran the plan and now exits 2 with
  `CONFLICTING_PLAN_FLAGS`, having sent nothing: refusing an input that used to
  be accepted. And a write answered 5xx, cut off or timed out now carries a
  different `code` and `retryable` than it did, while a keyed `issue create`,
  `issue clone` or `issue move` that used to succeed by sending twice now exits
  9: the same input carrying a different code.
- No exit code changed meaning.

## [0.18.0] - 2026-09-30

**Take this one if you, or an agent, point `jr issue activity` at more than one
project or a long window.** `--user`, `--kind` and the field filters narrow what
the feed writes and not what it reads: every issue updated in the window is a
candidate, and every candidate's changelog, comments and worklogs are
downloaded before the filters run. So "what did I do this week" across a whole
instance paid for everybody's week. The report that raised it (issue 149) was
about sixty pages on Data Center, killed after five minutes with nothing on
stdout, for 31 events. `--limit` never helped, because every candidate is read
before the newest events are chosen.

**The sweep is sized before it starts, and one too large is refused.** One
request counts the candidates: Data Center's exact total, or Cloud's
approximate count, which the refusal quotes as "about N". Past ten search pages
(a thousand issues at the default page size, somewhat fewer on a Data Center
`--all-projects` walk, which gains 99 new issues a page), the run exits 2 with
`SWEEP_TOO_LARGE` before reading any of them. The refusal names the count, the
fewest requests the sweep can take, and the `--max-requests` value that accepts
the cost. Narrowing is usually the better answer: `--project`, a shorter
`--since`, or `--jql` with the person's involvement, which docs/recipes.md
spells out. With `--max-requests` given, the sweep runs when the budget covers
it and is refused when it does not, because the feed has no resume token and a
sweep the budget cuts short cannot be continued.

**Take this one too if a script reads labels or Sprint changes from
`issue history`, `issue activity` or `issue changes`.** A change to either
was one row carrying the whole list before and the whole list after, so a save
on a long-lived issue repeated every sprint it had been through, twice (issue
120). It is now one row per label or sprint added or removed: an addition has
`to` and no `from`, a removal `from` and no `to`, and a sprint carries its id.
That is how Jira already records a component or a fix version, so every
multi-valued field now reads one way. Measured on both deployments first:
components and fix versions were already one element per row, and watcher
changes are not in the changelog at all, so neither changes. The split is made
only where it is exact. A sprint whose name holds `, `, and anything else that
cannot be split without guessing, keeps both lists as before.

### Documentation

- docs/troubleshooting.md gains `SWEEP_TOO_LARGE`, with the narrowing recipe
  and the `--max-requests` that accepts the cost; docs/recipes.md carries the
  recipe beside the activity examples, and the skill's failure table, cost
  notes and gotchas tell an agent to narrow before it accepts.
- docs/output-contract.md gains "A change to a list is the elements that
  moved", with what each deployment sends for each multi-valued field, and
  docs/recipes.md says how to read one where `issue history` is introduced.
- The README and the repository link GitHub Sponsors.

### Internal

- The prompt tests run under the BSD `script(1)` macOS ships, as well as
  util-linux's; on a Mac they failed on a clean tree and stopped
  `scripts/land` after every rebase.
- Two `--no-body` tests had asked for the last seven days over fixed fixture
  dates, so one failed and one stopped checking anything a week after they
  were written. Both are pinned to the fixture's dates.
- Six mutants the weekly sweep caught are killed, and the sweep is back at
  its baseline.

### Output contract

- No kind moved.
- New error code, exit 2, on `issue activity`: `SWEEP_TOO_LARGE`.
- **Priced a minor, on one row.** `jr issue activity` over more than ten search
  pages of candidates without `--max-requests`, or over more than a given
  `--max-requests` leaves, ran and now exits 2 with `SWEEP_TOO_LARGE`, having
  read no page. Refusing an input that used to be accepted is the stability
  policy's row for a minor.
- Every `issue activity` run makes one more request, the count, so a
  `--max-requests` that was exactly enough before is one short now, and is
  refused rather than cut.
- **Priced a minor, on a second row.** A labels or Sprint change in
  `issue history`, `issue activity` and `issue changes` is one row per element
  added or removed, where it was one row holding both whole lists. The
  documents parse identically, and `issue.history`, `issue.activity` and
  `issue.changes` stay at `v` 1 because their shape did not change; what a row
  holds did, for inputs where it was stable, which is the stability policy's
  row for a minor.
- No exit code changed meaning.

## [0.17.3] - 2026-09-27

**Take this one if you read `jr issue activity` or `jr issue changes` over more
than one page of issues, or with `--limit`.** Both promised one time-ordered
feed and delivered it a page at a time: rows were in time order inside each
page of candidate issues and in issue-key order between pages. Under `--limit`
it was invisible: the run exited 3 with `complete="false"`, correctly, over rows
that were not the newest (or the oldest) the command claimed, only the ones page
one held.

### Fixed

- **`issue activity` is newest first across the whole feed, and `issue changes`
  oldest first across the whole window.** Both read every candidate before
  writing a row, and `--limit` keeps the newest events or the oldest changes.
- **That costs requests, and it is the point.** Both commands default to
  `--limit 50`. A default run that used to stop after one page of candidates now
  reads all of them, because the newest fifty cannot be known any other way.
  `--limit` bounds output, not requests; to make a run cheaper, narrow it with
  `--project`, `--jql` or a shorter `--since`.

### Added

- **A limit-cut feed says how many rows it held.** When `--limit` cuts
  `issue activity` or `issue changes`, the `RESULT_TRUNCATED` warning carries
  `total` directly after `count`, in every format, so `count 10, total 347`
  says what raising the limit would return. It is written only where it is
  exact: a run the request budget stopped carries none, and neither does any
  other collection.

### Documentation

- docs/output-contract.md documents the warning's `total`, including the one a
  clipped comment thread's warning always wrote without saying so, and gains a
  stability-policy row for correcting rows that contradicted a command's own
  description.
- docs/troubleshooting.md shows the total under exit 3, docs/invariants.md
  carries both rules, and the skill's failure table tells an agent what `total`
  means.

### Internal

- `scripts/preflight` sorts changed files in byte order. Under a macOS locale it
  handed the same change to gofumpt in a different order than CI did, and its
  own test failed on the order alone.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no error
  `code` changed.
- `RESULT_TRUNCATED` gains an optional `total` for these two commands. The
  warning's `v` stays `1`.
- Row order and, under `--limit`, row selection changed for `issue activity`
  and `issue changes` wherever the candidates spanned more than one page: they
  now match what both descriptions always said.
- **Priced a patch**, under the new row for correcting rows that contradicted a
  command's own description, and the row for adding an optional element.

## [0.17.2] - 2026-09-24

**Take this one if you run jr on Windows, which no earlier release could do.**
Every profile now ships for `windows/amd64` and `windows/arm64`. The suite runs
on Windows in CI and again on the tagged commit before any Windows binary is
built, and its first run found the two reasons a Windows build of any earlier
release could not have worked: the credential store refused its own file, and
the idempotency lock outlived its holder. Nothing changes on macOS or Linux.

### Added

- **Windows builds of every profile**, as
  `jr-<profile>_<version>_windows_<arch>.zip` holding `jr.exe`, `LICENSE`,
  `NOTICE` and `README.md` in one directory named for the archive. A zip
  because Windows opens one with nothing installed; `checksums.txt` and build
  provenance cover the zips as they cover the tarballs.

### Fixed, on Windows

- **The credential store refused its own file on every read after
  `jr auth login`.** Go reports every Windows file as `0666`, and the check was
  a Unix mode. On Windows the store is written with a protected DACL granting
  the current user alone, and refused on read when its owner or any granting
  entry names an account other than the user, SYSTEM or Administrators. The
  remedy names `icacls`, and `detail` names every account the ACL lets in.
- **The idempotency lock outlived its holder under contention.** Windows will
  not delete a file another process holds open, and a create over a file mid-
  delete is refused as access denied, so concurrent writes with idempotency
  keys stopped at `LEDGER_LOCKED` or failed with `LEDGER_UNWRITABLE`. Both are
  waited out for up to a second.

### Documentation

- The README and docs/recipes.md link the skill the Homebrew formula has
  installed since kmoneil/homebrew-tap PR 15, written at install by the binary
  it installs: `ln -s "$(brew --prefix)/opt/jr/share/jr/skill"
  ~/.claude/skills/jr`, once, and every `brew upgrade` moves it.
- docs/architecture.md says what holds on Windows where the permissions table
  does not, and docs/troubleshooting.md gives `STORE_PERMISSIONS` its Windows
  remedy.

### Internal

- CI runs the suite on `windows-latest` under all four tag sets, and the two
  lock tests twenty times; the release runs the same steps before it builds.
- `.gitattributes` keeps text LF in every checkout, and every `testdata/`
  untranslated.
- `golang.org/x/sys` is a direct dependency, imported only by the Windows
  build, to read and write an ACL.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no error
  `code` changed.
- On Windows, `STORE_PERMISSIONS` carries an ACL in `detail` and `icacls` in
  its remedy where Unix carries a mode and `chmod`. Both are text, and `code` is
  the field to branch on.
- **Priced a patch.** A platform is added and no invocation that worked before
  behaves differently.

## [0.17.1] - 2026-09-24

**Take this one if you install the agent skill from the binary rather than
from a clone of this repository.** `jr skill` printed `SKILL.md` and
`jr skill <ref>` printed one reference, so an install had to name every
reference itself: the recipe did it in a shell loop over three names, which
goes stale the day a fourth reference ships.

### Added

- **`jr skill --dir DIR` writes the whole skill into a directory**, laid out
  the way a skill loader reads one: `SKILL.md`, and each reference under
  `references/`, the bytes `jr skill` prints for each. It prints nothing, and
  exit 0 means every file was written.

      jr skill --dir ~/.claude/skills/jr

  Every check runs before the first write, so a refusal leaves the directory
  as it was:

  | Code | Exit | When |
  | --- | --- | --- |
  | `DESTINATION_EXISTS` | 7 | the directory already holds one of the skill's files and `--force` was not given |
  | `STRAY_FILES` | 7 | the directory holds anything the skill does not write, even with `--force`; `detail` names ten and counts the rest |
  | `NOT_A_DIRECTORY` | 7 | the path is a file |
  | `EMPTY_DIR` | 2 | `--dir ""`, most likely a variable that was never set |
  | `FORCE_WITHOUT_DIR` | 2 | `--force` alone |
  | `DIR_AND_REFERENCE` | 2 | `--dir` beside a reference; `--dir` writes the whole skill |

  `STRAY_FILES` holds even with `--force` because both ways past it are
  wrong: deleting the entry removes something this command did not create,
  and keeping it leaves a reference an older release carried beside a skill
  that no longer mentions it.

### Documentation

- The README and docs/recipes.md install the skill with `--dir`, and the
  recipe's shell loop is gone. Its transcript of the reader build's skill
  said 41 commands against a real 46, and 21 commands the reader cannot call
  against a real 22.
- docs/troubleshooting.md gains `STRAY_FILES` and `DESTINATION_EXISTS` as
  `jr skill --dir` raises them.

### Internal

- `make preflight` runs the checks a pull request fails on against the
  packages that changed. The commit hooks refuse a commit on `main` and an
  em dash in added prose or in the message, and every build target refuses
  to replace a `bin/jr` that cannot run on the machine building it.
  `scripts/probe` sends one raw request to the Data Center rig or the Cloud
  sandbox, with the credential on stdin.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no
  existing error `code` changed.
- `skill` gains `--dir`, `--force`, and exit 7. `STRAY_FILES` and
  `NOT_A_DIRECTORY` are new at exit 7, and `EMPTY_DIR`, `FORCE_WITHOUT_DIR`
  and `DIR_AND_REFERENCE` at exit 2. `DESTINATION_EXISTS` keeps its exit 7
  and is now raised by `skill --dir` as well as by a download.
- `skill` still owns stdout and emits no document, with `--dir` or without,
  so it is still not a tool `mcp serve` offers.
- `jr schema` and `--help` summarize `skill` as "Print the agent skill for
  this build, or write it to a directory". A summary is text, not a branch
  point.
- **Priced a patch.** Every invocation that worked before works the same, and
  `--dir` is an input that used to be refused as an unknown flag: the
  stability policy's row for accepting an input that used to be refused.

## [0.17.0] - 2026-09-23

**Take this one if you move issues with `--resolution` or `--comment`,
especially on Data Center, or if a script branches on the refusal a bad
resolution gets.** Two fixes to `issue move`, both found by measuring it
against a real Jira rather than by reading it. One changes the code a
refusal carries, which is why the version is a minor; the pricing section
below names the exact invocation.

**`--resolution` is resolved against the transition's own screen.** It
went out as typed, so `--dry-run` printed a clean request for a resolution
the site does not have (issue 180), while the transition named in the same
command was resolved and refused with the candidates. Jira always refused
the bad name, so nothing was lost, but the preview promised a request Jira
would reject, and two more things were wrong underneath: Jira matches the
name case-sensitively, so `won't do` failed where the resolution is
`Won't Do`, and an id could not be passed at all. The value now resolves by
id, or by name in any case, against the values the transition's screen
offers. Those arrive with the transitions read the command already makes,
so it costs no request. What is sent is the site's own spelling. A value
the screen does not offer is refused before anything is sent, dry run
included, with every value it does offer and its id, and a transition whose
screen has no resolution field is refused as Jira would refuse it. A bulk
plan checks each row against its own transition and carries the site's
spelling.

**`--comment` works through a Data Center transition that has a screen.**
Since 0.13.0 it was refused on every Data Center transition with
`TRANSITION_TAKES_NO_COMMENT`, including ones whose screen keeps the
comment, because Data Center never lists a comment among a screen's fields
and never says whether there is a screen at all. There, a transition that
lists any field has a screen, and takes the comment. What drops a comment
is a transition with no screen, and that refusal stands, now measured on
Cloud as well as Data Center. On Cloud, a screen that lists no comment
field is still refused, because no such screen has been measured.

### Documentation

- docs/troubleshooting.md gains `UNKNOWN_RESOLUTION`,
  `AMBIGUOUS_RESOLUTION` and `TRANSITION_TAKES_NO_RESOLUTION`, and the
  skill's failure references gain the same.
- Two docs/recipes.md examples that never worked are fixed. One used a
  resolution neither deployment ships; the other, offered as the reliable
  spelling, passed `--resolution` to a default workflow's Done, which has
  no screen.
- The skill said `--field` refuses a bad value before sending. It checks
  the value's type; a named value (an option, a priority, a version) goes
  as typed, and Jira refuses one it does not have. The output contract now
  says which named values are resolved before sending and which are not
  yet.

### Output contract

- No kind moved.
- New error codes, all exit 2, all on `issue move` and a move plan's rows:
  `UNKNOWN_RESOLUTION`, `AMBIGUOUS_RESOLUTION`,
  `TRANSITION_TAKES_NO_RESOLUTION`.
- **Priced a minor, on one row.** `jr issue move <key> <transition>
  --resolution <value>` with a value the transition's screen does not
  offer, or on a transition whose screen has no resolution field, answered
  Jira's `BAD_REQUEST` at exit 2, and now answers `UNKNOWN_RESOLUTION` or
  `TRANSITION_TAKES_NO_RESOLUTION` at exit 2 having sent nothing. The same
  invocations under `--dry-run` exited 0 and now refuse. The exit is
  unchanged, but `code` is the field this contract tells a consumer to
  branch on, and the same input carrying a different code is the stability
  policy's row for a minor. The `--comment` change is additive: it accepts
  an input that used to be refused.
- No exit code changed meaning.

## [0.16.0] - 2026-09-23

**Take this one for the byte-exact description round trip and the bulk
move.** Four features, every one of them raised by somebody using the tool
from an agent: a global --explain, `sprint current`, a raw read paired with
a file write, and `issue move` and `issue assign` through the plan
machinery. The version is a minor for one narrow reason the pricing section
below spells out; everything a working script does today still works.

**Any command that composes JQL now answers `--explain`.** `jql explain`
showed the query you already wrote and took none of the 36 filter flags
that compose JQL on your behalf, which were exactly the JQL nobody could
see. `--explain` on `issue list`, `issue activity`, or `issue changes`
prints the query that invocation would send, as a `jql.explain` document,
and makes no request at all. Values the command resolves only at send time
(a typed `--assignee`, the changes feed's `--since` floor) go out as typed
and are named in an `unresolved` list, so a consumer can tell a literal
query from one with substitutions pending. A drift test holds the explained
bytes equal to the JQL a real run sends.

**`jr sprint current` resolves the board's one active sprint**, as a
`sprint.get` document, so the id an agent should re-derive rather than
remember is one request. The refusals are the feature: `NO_ACTIVE_SPRINT`
at exit 5 when nothing is running, and `AMBIGUOUS_SPRINT` at exit 2 naming
every candidate when the board runs several at once, because handing a
script one of several without saying so would be a guess dressed as an
answer.

**A description round trip is now byte-exact, both directions.**
`issue get --raw-field description` writes the stored bytes to stdout with
no envelope and no added newline, the third member of the output contract's
raw-bytes family and the first that reads. String-valued fields only: a
field with no value refuses (`UNSET_FIELD`, exit 5) rather than writing
zero bytes that cannot say unset from empty, and a structured value refuses
(`FIELD_NOT_TEXT`) rather than inventing a serialization. The write half is
`issue edit --description-file <path>`, a file's exact bytes or stdin's
when the path is -, so nothing passes through a shell substitution that
eats the trailing newline. The wiki-markup scanner still sees a body that
arrives by file. Seeding a ticket from a template issue is now a recipe
built on this pair, in docs/recipes.md.

**`issue move` and `issue assign` take a plan.** Several keys before the
final argument, then `--plan-out <file>`, then `--apply <file>`: the same
reviewable document, per-row baselines, and idempotent resume that
`issue edit` shipped. A move plan resolves the transition against each
row's own workflow when the plan is built and records the id, or a
`blocked` reason the apply reports as `TRANSITION_UNAVAILABLE` with nothing
sent for that row; the row's baseline is what keeps a plan-time id honest.
An assignee resolves once, at plan time, so the same file means the same
person on every day it is applied. An apply refuses a plan built for
another verb rather than reinterpreting its change set.

### Documentation

- The output contract now states the rule raw-bytes output follows, so the
  next such flag is designed rather than excused: opt-in by flag, never a
  format, an explicit --format refused beside it, NO_STDOUT under
  mcp serve, the stored bytes exactly, and a missing value refused rather
  than written as zero bytes.
- docs/recipes.md gains the read-modify-write description recipe and the
  template-issue recipe; docs/troubleshooting.md gains every code this
  release adds; the skill teaches the raw round trip and the bulk verbs.

### Internal

- scripts/ci-wait and scripts/land wrap the wait-for-checks and
  rebase-merge chains; `make build-here` builds the full binary at a named
  path; the Data Center rig now validates a reused token before seeding
  over it, so a stale one is caught at the top of the run rather than at
  the final login.

### Output contract

- `jql.explain` is **v2**: an optional `unresolved` list, each `filter`
  child carrying the flag's name and the typed value. Additive; everything
  a v1 consumer parses is unchanged. `issue.list`, `issue.activity` and
  `issue.changes` declare it as an alternative output, selected by
  --explain.
- `issue.plan` is **v2** and `issue.apply` is **v2**: the verb enum gains
  `issue.move` and `issue.assign`, a plan's change element gains optional
  `transition`, `resolution` and `comment` children, and its rows gain
  optional `transition` and `blocked` attributes. Additive; an edit plan is
  byte-compatible with v1 except the version it declares.
- New error codes, every one on an invocation that did not exist before
  this release and therefore additive: `DESCRIBE_AND_EXPLAIN`,
  `NO_ACTIVE_SPRINT` (exit 5), `AMBIGUOUS_SPRINT`, `RAW_AND_FORMAT`,
  `RAW_FIELD_ALONE`, `UNSET_FIELD` (exit 5), `FIELD_NOT_TEXT`,
  `DESCRIPTION_AND_FILE`, `EMPTY_DESCRIPTION_FILE`,
  `DESCRIPTION_FILE_UNREADABLE`, `NO_STDIN`, `TRANSITION_UNAVAILABLE`.
- **Priced a minor, on one row.** `issue move` and `issue assign` stopped
  requiring their positional arguments so --apply can take none, which
  moved their argument-count mistakes out of the generic arity check:
  `jr issue move ENG-1` answered `INVALID_USAGE` and now answers
  `NO_ISSUES`; three keys with no plan flag answered `INVALID_USAGE` and
  now answers `BULK_NEEDS_A_PLAN`. The invocations never worked, the exit
  is 2 either way, and the refusals are better; but `code` is the field
  this contract tells a consumer to branch on, and the same input carrying
  a different code is the stability policy's own row for a minor,
  the same one the date refusals paid in 0.3.0. Everything else in this
  release is patch-priced.
- No exit code changed meaning.

## [0.15.0] - 2026-09-23

**Take this one if a consumer parses `jr contract`, or branches on the
refusal `sprint add` answers a closed sprint with.** Both change spelling
here, and both are listed with their new shapes under Output contract below.
Everything else is additive: an attribute that says a requested field is
unset rather than empty, a flag that drops comment bodies from the activity
feed, and a warning for wiki markup with more than one reading.

**A requested field the issue has no value for now says so.** A custom field
with no value rendered as a bare empty element, which the reporter of issue
159 read as looking "as much like a malformed response as an empty value".
They were right: absent from the response, null, the empty string, and the
empty list all collapsed to the same bytes, and nothing in the document said
which had happened. The element now carries `set="false"` in exactly that
case, so the absence of the attribute says the element's text is the value.
A numeric 0 and the string "0" were never part of the collapse and are
unchanged, which a test now asserts rather than assumes.

Beside it, the same element carries `name`, the field's name in the site's
catalogue. `--field 'Story Points'` and `--field customfield_10042` still
render identical bytes, because `name` is the catalogue's spelling and not
the caller's, and the TSV column header remains the field id.

**Moving an issue into a closed sprint is now a typed refusal.** Jira
refuses the move and the issue does not change, measured against a 10.4.0
Data Center, so issue 155's report of a silent failure was a report of an
unreadable one. The refusal arrived as a generic `BAD_REQUEST` at exit 2,
with a remedy pointing at the offending field when no field was wrong.
`sprint add` now reads the sprint's state after such a refusal and answers
`SPRINT_CLOSED` at exit 7, a state conflict, which is what it is. The
diagnosis comes from the sprint and never from matching Jira's message, and
a 400 the state cannot confirm keeps Jira's own words as `BAD_REQUEST`.

**`issue activity --no-body` drops comment and worklog text.** The feed
answers "what did I touch yesterday" and charged for the full text of every
comment in the window; the body is its only unbounded column, and issue 156
noted there was no way to decline it. The flag drops the column and the
element together in every format, so JSON does not keep what TSV was asked
to leave out, and the skill's advice to ask for only the columns you need
now names it. It saves output and not requests: Jira sends the bodies
inline either way. No kind moves, because `body` was declared optional on
`issue.activity` from the start.

**Wiki markup that has more than one reading gets a warning.** The reporter
of issue 161 nearly sent `{{/subjects/{subject\}}}` as a description and
rewrote it instead, because there was no way to tell how it would render. A
person posts, looks at the result, and edits it; an agent has no such loop,
and a mangled span is cosmetic enough that nobody ever mentions it. On a
write whose body the deployment stores as wiki markup, `jr` now scans for
the constructs that cannot be resolved by reading: a run of three or more
braces, an unclosed `{code}`, `{noformat}`, `{quote}`, `{panel}` or
`{color}`, and an unequal number of `{{` and `}}` outside a fence. Each
earns an `AMBIGUOUS_WIKI_MARKUP` warning on stderr. The write still happens
and exit stays 0, because nothing reported is known to be wrong, and a brace
run inside a `{code}` fence is left alone, because pasting a shell snippet
is the common case. This is a scanner and not a parser: it decides nothing
about what a construct means, and reports only where one has no single
meaning. Cloud stores ADF and never warns.

### Documentation

- `docs/recipes.md` now says what `text ~` does, measured rather than
  reasoned: it stems (`report` matches a stored "reports"), a stop word
  matches nothing and says nothing about it, and a two-clause conjunction
  is the intersection it looks like. It also says what nothing before it
  said: every query `jr` sends carries `ORDER BY issuekey`, so a text
  search is not ranked and never was. The five results issue 162 read as
  poor relevance were the five highest keys that matched. Whether a ranked
  search is worth offering at the cost of stable pagination is carded, not
  decided.

### Output contract

- `issue.get` is **v11** and `issue.list` is **v10**. A field requested
  with `--field` carries two new optional attributes: `name`, the field's
  catalogue name, present whenever a catalogue was consulted, and `set`,
  written only when the issue has no value for the field. Absence of `set`
  means the element's text is the value. The TSV column header is
  unchanged. This is additive under the new-optional-attribute row; the
  versions move because a changed shape at an unchanged version is what
  the golden gate exists to refuse, and a kind's version moving decides
  nothing about the release.
- `contract` is **v4**, and this one is breaking. A schema that declines
  to describe its own children, the meta-schema's recursion, said
  `<extra type="string">` and described those children as strings, which
  they were not. It now says so honestly with a `<recursive>` element
  carrying a short explanation. `<extra>` keeps its one meaning, an open
  shape, and gains an `<attributes>` child publishing the attributes an
  open element may carry, which are now enforced rather than hedged
  around.
- `SPRINT_CLOSED` is a new error `code`, at exit 7 (`CONFLICT`). The same
  invocation answered `BAD_REQUEST` at exit 2 before, and `code` is the
  field this contract tells a consumer to branch on, so this is breaking
  under the row for a refusal that changes its spelling.
- `AMBIGUOUS_WIKI_MARKUP` is a new warning `code`. Additive: a warning is
  a separate document on stderr, the result beside it is unchanged, and no
  kind moves.
- **Priced a minor** on the two breaking rows above. The field attributes,
  the flag, and the warning would have been a patch on their own.
- No exit code changed meaning: 7 already meant `CONFLICT` and 2 still
  means what it did. What changed is which of them one refusal earns.

## [0.14.0] - 2026-09-22

**If you run Data Center and ask for the Sprint field, take this one.** It was
answering with Greenhopper's Java `toString`, one object dump per sprint the
issue had been through. On an issue through a dozen sprints that one field came
to roughly 3,000 tokens, and the fact anybody wanted from it, which sprint this
is in and whether that sprint is live, was a substring of a format outside the
output contract entirely.

    customfield_10109 | com.atlassian.greenhopper.service.sprint.Sprint@1f581600[
    activatedDate=<null>,autoStartStop=false,completeDate=<null>,endDate=<null>,
    goal=<null>,id=1,incompleteIssuesDestinationId=<null>,name=ENG Sprint 1,
    rapidViewId=1,sequence=1,startDate=<null>,state=FUTURE,synced=false]

It now renders as sprints:

```xml
<customfield_10109 count="2">
  <sprint id="12345" state="closed">ENG Sprint 1</sprint>
  <sprint id="12346" state="active">ENG Sprint 2</sprint>
</customfield_10109>
```

A TSV column over the field flattens to the names, comma-joined, like any other
list column. `state` is `future`, `active`, or `closed`, the words
`sprint list --state` already takes.

Reported as issue 154, by somebody who noted this was the only place in `jr`'s
output they could not rely on the contract. That was exactly right, and it is
the reason this is a minor rather than a patch.

**Cloud is unchanged and the two deployments now differ in shape.** Cloud sends
the same field as an array of objects whose names already rendered, so nothing
there moves. A caller reading `state` gets it on Data Center and finds nothing
on Cloud, which is a split worth knowing about before you write the branch.
Closing it needs an anchor on the Cloud side as specific as the Java class name
on this one, and nobody has measured a real Cloud payload to find one.
`docs/output-contract.md` describes both shapes.

**The parse refuses rather than approximates, in three places.** A field holding
one parseable dump beside one unparseable string falls back entirely, because
reporting a sprint list with a member silently missing is worse than reporting
the raw value. A dump naming neither an id nor a name does not parse. And the
match is anchored on the fully qualified class name, so a text field that merely
mentions `com.atlassian.greenhopper.service.sprint.Sprint` is prose and is left
alone.

The shape was measured against a Jira 10.4.0 Data Center rather than inferred
from the report. That is what established `state` is in the dump: deriving it
from which dates are set would have been a rule invented here, and wrong the
first time anybody looked at a sprint that was started and not yet activated.

### Output contract

- `issue.get` is **v10** and `issue.list` is **v9**. A requested field holding
  Data Center sprints renders as a `<sprint>` list rather than as text: the
  element carries a `count`, and each child carries an optional `id`, an
  optional `state` of `future`, `active`, or `closed`, and the sprint name as
  its text. A TSV column over the field flattens to the names joined with `,`
  instead of to the raw dumps.
- `contract` is **v3**. An open shape now publishes the structure it takes when
  its value is not a scalar, as an `<element>` under `<extra>`.
- **Priced a minor**, under the row for changing a kind. A consumer parsing the
  dump with a regular expression gets no value from that element any more, and
  one reading the element's text gets the names where it used to get the dumps.
  Both are changes a script can observe, which is what the row is for.
- The `contract` bump was not foreseen when this was priced and is the reason
  the release notes say three kinds and not two. `render.Extra` could say an
  open shape held a string and had no way to say what it looks like when it
  holds something else, so `jr contract` advertised `<extra type="string">`
  while the writer emitted a container. The kind whose whole job is to let a
  consumer verify a response against its shape was the one describing itself
  wrongly, and the golden gate refused the change until it was versioned.
- No exit code changed meaning and no error `code` changed.

## [0.13.4] - 2026-09-17

**A result stopped by `--max-requests` told you to raise `--limit`.** One
release after `--limit all` became the way to ask `issue activity` for a whole
window, and that command has no `--page-token` to resume from either, so a
budget cut answered with a remedy in which every word named something the caller
could not do:

    jr --max-requests 4 issue activity --since -3650d --all-projects \
       --page-size 1 --limit all
    exit 3, complete="false"
    remedy: raise --limit, or use --limit all

Nothing about the answer was wrong. The rows are the rows, `complete="false"` is
true, and exit 3 is right. What was wrong was the one line telling you what to do
about it, which for a command with no token is the entire repair.

Patch: no kind moved a schema version, no exit code changed meaning, and no error
or warning `code` changed. A `remedy` is free text and this contract names `code`
as the field to branch on.

### Fixed

- **The truncation warning names the bound that stopped the walk.** A result cut
  short by `--limit` and one cut short by `--max-requests` arrive at the warning
  as the same document, rows and a count and maybe a token, so the walk now says
  which, and `--limit` is offered only where raising it would change the answer:

  | Stopped by | Token | `remedy` |
  | --- | --- | --- |
  | `--limit` | yes | resume with --page-token, or raise --limit |
  | `--limit` | no | raise --limit, or use --limit all |
  | `--max-requests` | yes | raise --max-requests, or resume with --page-token |
  | `--max-requests` | no | raise --max-requests, or narrow the query |

  Only the two budget rows are new. A limit cut says exactly what it said
  before, which is what the second test in this change exists to hold.

### Documentation

- The agent skill's Cost section said exceeding `--max-requests` "exits 3 with a
  resume token". It does not on every command: `issue list` has one, and
  `issue activity` and `issue changes` do not, which is precisely when the
  `remedy` carries the whole answer. It now says so.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no error or
  warning `code` changed. `RESULT_TRUNCATED` is emitted for the same conditions
  it always was.
- **A `remedy` is not a branch point.** Goldens pin remedy text, and this changes
  two of the four a truncated collection can carry, both for a condition that
  previously produced advice nobody could follow. What a consumer reads is
  `code`, `count` and `next-page-token`, and none of them moves.

## [0.13.3] - 2026-09-17

**A paged walk could skip a row and still call the answer complete, on Data
Center.** It reaches any query that pages by offset, which since 0.13.2 is every
`--all-projects` walk and every sort that is not the issue key. An offset is a
count of rows to skip, so it names a different row the moment anything above it
joins or leaves the result set, and an ordinary edit by somebody else on the
instance is enough to move it.

Measured on Jira 10.4.0 on 2026-09-17, six rows at two a page, with page two
held open while the set changed underneath. One row leaving above the walk and
one joining below it cancelled in the count, so the reconciliation 0.13.2 added
saw nothing, and six rows came back at `complete="true"` and exit 0 over a row
that was never fetched. The other direction, a row joining above the walk,
returned one row twice; against `issue activity` that wrote one issue's whole
changelog into the feed a second time, 30 events beside 15 for every other
issue. Neither case needs anybody to touch the rows being read: `updated >=
"-7d"` is re-evaluated by the server on every request, so a sweep long enough
for an issue to cross that boundary moves its own result set while it walks it.

If you have scripted a long `--all-projects --limit all` on `issue list` or
`issue activity` against Data Center, some of those answers may have been short
or held a row twice, and nothing in them said so. Cloud pages by cursor and
never took this path.

Patch: no kind moved a schema version, no exit code changed meaning, and no
error `code` changed. One is added, under the policy row 0.13.2 wrote for
exactly this shape.

### Fixed

- **An offset page now has to start where the page before it ended.** Every page
  after the first is fetched one row early and must come back holding the last
  row of the previous one. That row is a check rather than a result and is
  dropped before the answer, so the price is a row per page and no extra
  request. A page arriving with anything else is refused, because the rows it
  does hold are an unknown distance from the rows the walk is owed.

  A change *below* the walk moves nothing it has already read and is not
  refused. A row created under a walk in progress is collected when the walk
  reaches it, exactly as before.

  The row to expect travels inside `--page-token`, so a walk resumed with one
  checks its first page too. A token minted by an earlier version carries no
  such row, and that page goes unchecked rather than refused.

### Added

- **`PAGINATION_SHIFTED` (exit 9): the result set changed while paging, so a
  page did not start where the one before it ended.** It names the row expected
  and the row that arrived, and it is `retryable`, because a long `--limit all`
  on a busy instance races ordinary edits and a re-run usually finishes. If it
  repeats, the way through is a narrower query, or `--project`, where the walk
  pages by issue key and cannot shift at all.

### Internal

- The release binaries are built with the toolchain `go.mod` names, read from
  that file by every workflow rather than pinned separately in four of them.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no error
  `code` changed. `PAGINATION_SHIFTED` is new, at the existing exit 9.
- **Priced a patch under the row 0.13.2 added**: an error `code` for a condition
  that used to be reported as a successful answer is additive, because the
  invocation it changes is one whose previous answer was wrong and nothing a
  caller sends has to change. Every walk this refuses was returning rows it
  could not vouch for.
- The extra row a page carries is a change to the requests `jr` sends and not to
  what it prints. It never reaches stdout, and `--max-requests` is unaffected,
  because the check costs a row rather than a request.

## [0.13.2] - 2026-09-04

**`issue list` and `issue activity` dropped every project but one, and said the
answer was complete.** Reported as issue 143 against a Data Center instance
where `jr issue list --all-projects --updated-after 2026-09-04 --limit all`
returned 111 rows of 697 at `complete="true"`, exit 0, and nothing on stderr.
The same query with `--order asc` returned all 697, and the short result was a
strict subset of the long one, so the walk had stopped early rather than
selected differently. `issue activity` shares the candidate scan and reported
433 events of 2763.

If you have scripted a whole-instance sweep on either command against Data
Center, the answers it gave were short and nothing in them said so. Re-run it.
Cloud is unaffected: it pages by cursor and never took this path.

Patch: no kind moved a schema version, no exit code changed meaning, and no
error `code` changed. One is added, and **Output contract** has the policy row
that had to be written before this release could price itself.

### Fixed

- **A keyset walk now stays inside one project.** `ORDER BY issuekey` orders
  across projects, by project key and then by number. `issuekey <` does not
  compare across them at all: measured on Jira 10.4.0 Data Center and on Cloud
  with projects ABC and ENG, `ORDER BY issuekey DESC` runs `ENG-1` straight into
  `ABC-6`, while `issuekey < "ENG-1"` returns nothing and `issuekey > "ENG-1"`
  returns no ABC row either.

  So the bound taken from the last row of a page selected inside that row's own
  project and excluded every project the walk had not reached. The short page
  that came back read as the result set running out. Data Center now pages by
  offset for any query not already confined to a project, which is the fallback
  every other non-key sort has always used and the one `--order asc` was using
  when it returned the whole set. Scoped to one project the two orderings agree,
  which is why `--project ENG` was always right, and why every test in the tree
  was too: all of them scope to `ENG`.

  The comment authorising the bound said the sort order "is the order JQL's
  issuekey comparison uses". True of `ORDER BY`, false of `<`, and never
  measured.

### Added

- **`PAGINATION_SHORT` (exit 9): a walk that stopped holding fewer rows than
  Jira counted for the query it started from.** This is the check that would
  have made the defect above loud on the day it shipped. Every stop condition a
  paged walk had, a page shorter than the one asked for, an offset past the
  total, a page with no rows, is the server answering about the *narrowed* query
  it was just sent, so a bound that excludes too much makes all of them true at
  once. The count on the first response is the only number in the exchange about
  the whole query, and the walk now reconciles against it before claiming to be
  complete.

  It names both numbers and it is `retryable`. Retry it once: rows deleted
  while a long `--limit all` was paging produce it, and a re-run answers
  cleanly. The same failure twice is the count and the pages disagreeing, and
  then the way through is a narrower query or a smaller `--page-size`. Cloud's
  cursor API reports no count and the check is inert there, which is right:
  those cursors are authoritative about where a set ends.

### Documentation

- **A project key that is a reserved JQL word.** Raised in the same report, and
  not a defect: every fragment `jr` builds goes through the JQL builder, which
  quotes every value unconditionally, so `--project GO` renders
  `project = "GO"` and has always worked. Only a `--jql` written by hand can
  carry a bare `TRANS`. `docs/troubleshooting.md` now says so under
  `JQL_NOT_UNDERSTOOD`, with the output a project named `GO` actually produces.
- `docs/tour.md`'s pagination section named two conditions that fall back to
  offsets and there are three. It also said the result records which mode was
  used, which no output attribute does; `ListResult.Keyset` records it for the
  tests.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no error
  `code` changed. `PAGINATION_SHORT` is new, at the existing exit 9.
- **A `--limit all` walk can now fail rather than truncate.** Truncation says
  the answer stops where a bound put it. A walk that stops on its own while
  short of the server's own count cannot say that: nothing bounded it, so there
  is no bound to raise, and the rows it is missing were never requested, so
  there is no position to resume from. Documented under Truncation.
- **The stability policy gains a row: adding an error `code` for a condition
  that used to be reported as a successful answer is additive and moves the
  patch position.** The invocation it changes is one whose previous answer was
  wrong, and nothing a caller sends has to change. The boundary is whether the
  old answer was right: a new code for a condition that used to produce a
  correct result is refusing something that used to work, which is breaking.

## [0.13.1] - 2026-09-04

**Documentation, and the shape of it rather than the words.** A user reported
the docs as "extremely hard to follow. Lots of text, good info, but really hard
to understand". Measuring that falsified most of the obvious readings: the
reading level is ordinary technical prose, the paragraphs are short, and every
document already opened with a table of contents. What was true is that the
good information was placed where somebody trying to get something done had to
read past it.

Nothing was deleted to fix it. Every sentence that moved is still in the tree.

Patch: no kind moved a schema version, no exit code changed meaning, and no
error `code` changed. **Output contract** has the one policy row this release
had to write before it could price itself.

### Fixed

- **`jr <command> --help` leads with the reference instead of the argument.**
  Cobra prints a command's long description before its usage and flags, and
  these descriptions are prose: `jr issue list --help` was 119 lines with the
  first of its 38 flags on line 66, so on an 80x24 terminal the flag you opened
  `--help` to find was two screens below the fold. The description now prints
  after the flags. The first flag arrives on line 14 for `issue list`, 11 for
  `issue activity`, 10 for `auth login`.

  Nothing is shortened. Eight of the ten paragraphs on `issue list` are things
  a caller needs, and the reorder costs nothing precisely because the operative
  half is also in the flag usages printed above: `--sort` says the ordering is
  by issue key, `--label` says a comma is part of the label. `docs/commands.md`
  is generated from the same declaration and is generated in the new order too,
  so the two surfaces read the same way.

- **A value that meant the caller is answered with the word that works.**
  `--assignee me` is refused correctly, since no user is called "me", but the
  remedy offered near-miss display names or a search for a person who does not
  exist, and never named `currentUser`. Both branches now lead with the
  sentinel and keep the original suggestion after it.

### Changed

- **The README leads with an install and a first query.** It was 1057 lines
  whose Quickstart taught a source build at line 65 while `brew install
  kmoneil/tap/jr` waited at line 154, and whose table of links to every other
  document sat at line 869. Install is now at line 55, the table at 149, and
  the README is 539 lines. The tour it used to carry moves whole, unedited, to
  `docs/tour.md`, which is linked from the table and from the getting-started
  guide.

### Output contract

- No kind moved a schema version, no exit code changed meaning, and no error
  `code` changed.
- **The stability policy gains a row: changing an error's `remedy` or `detail`
  wording, with the `code` and the exit unchanged, is additive and moves the
  patch position.** It had no row, and the nearest one read both ways: a remedy
  is deterministic for a fixed input, which the stable-text row would call
  breaking. `code` is the field this contract tells a consumer to branch on and
  a remedy is guidance for a person, so the other reading would have frozen the
  part of the output most worth improving. Moving text *between* `remedy` and
  `detail` is a different change and stays breaking, as in 0.6.0.

## [0.13.0] - 2026-09-03

**If you run Data Center, take this one.** Two features shipped earlier today
did not work there at all, and both are fixed here.

`issue list --precondition`, from 0.11.0, handed out baselines that every write
refused. `issue edit --plan-out` and `--apply`, from 0.12.0, failed every row of
every plan with `STALE_WRITE`, against issues nobody had touched. Cloud was
unaffected by both.

The cause is one measurement. Data Center serves `updated` at second precision
from the search endpoint and millisecond precision from the issue endpoint, for
the same issue at the same moment:

    search:  2026-09-03T21:57:13.000+0000
    issue:   2026-09-03T21:57:13.679+0000

The search answers from the index, and the index keeps only the second. Every
baseline minted from a listing therefore carried `.000` while every comparison
read `.679`.

Both bugs in this release were found by running against a real Jira rather than
against the test fixtures, which were green throughout. The fixtures answered
both endpoints from one value, so the two halves of every round trip were
defined to be equal and nothing could observe them differing.

Minor: two refusals changed, and a baseline from a listing is now a different
string. **Output contract** has both.

### Fixed

- **A baseline is compared at the precision it was minted at.** The token now
  carries whether it knows the second or the millisecond, and the comparison
  reads the current value back at that precision. `issue get` mints
  milliseconds; `issue list --precondition` and a plan mint seconds, because
  both take their value from a search.

  One rule rather than a table of deployments: a listing's baseline is
  second-precise on Cloud too, where the search happens to return the
  millisecond. Which command handed you the token is explainable; which
  precision a given deployment's index keeps is not.

- **`issue move --comment` no longer reports success for a comment that was
  never added.** It worked on neither deployment. Cloud refused every transition
  comment this tool ever built, because the body was sent as a plain string and
  API v3 takes an Atlassian Document; `--comment` had therefore never once
  worked there. Data Center accepted the request with 204 and discarded the
  comment, because the transition's screen has no comment field, and reported
  success.

  The body is now encoded per deployment, and a comment the transition cannot
  accept is refused before anything is sent, from the field list the tool
  already had in hand.

### Output contract

- **A baseline from `issue list --precondition` or from a plan is now
  second-precise**, so the `precondition` attribute is a different string for
  the same issue than it was in 0.11.0 and 0.12.0. The value is opaque and
  nothing parses it, but a token held across this upgrade is refused as one this
  tool did not issue, and a write conditioned on a listing's baseline no longer
  detects an edit made inside the same second. That window belongs to the
  server. Baselines from `issue get` are unchanged and still millisecond-precise.

- **`TRANSITION_TAKES_NO_COMMENT`, exit 2**, is new. `--comment` given for a
  transition whose screen has no comment field is refused, and nothing is sent.
  On Data Center that invocation used to exit 0, apply the transition, and drop
  the comment, so a script relying on the transition happening will now see it
  refused. On Cloud the exit is unchanged, since it already failed; only the
  code and the round trip differ. `jr meta transitions` shows which transitions
  accept one.

- No kind moved a schema version.

### Internal

- `jiraStub` truncates its search the way Data Center does, which is what makes
  the regression test able to fail. The general shape is worth stating: a round
  trip whose two halves come from one source tests the round trip and not the
  halves.
- Five invariants added across the two fixes, each naming the test that holds it.

## [0.12.0] - 2026-09-03

**A bulk edit is a document you read before anything is sent.**

Nothing in this tool changed an arbitrary set of issues in one invocation.
`epic add` and `sprint add` take fifty keys, but those are one request to an API
that accepts a list; an edit is one request per row, so forty of them meant a
shell loop. A loop gives up every guarantee the rest of this project
establishes: when request twenty-three fails, the exit status says something
failed and nothing says which twenty-two succeeded, because each invocation was
a separate process with a separate result document and the shell kept none of
them.

```console
$ jr issue edit ENG-101 ENG-102 ENG-103 --add-label triaged --plan-out plan.xml
$ jr issue edit --apply plan.xml
```

The first command sends nothing. It writes a plan: one row per issue, each
carrying the baseline that issue was at and the key that makes applying it twice
a no-op, with the change written once. Read it, diff it, hand it to somebody for
approval. The second runs it and reports every row.

Minor, and for two error codes rather than for the feature. `jr issue edit` with
no key and `jr issue edit A B` both used to be refused with `INVALID_USAGE`, and
now carry codes that say what is actually wrong. If nothing you run branches on
that string, everything here is additive. **Output contract** has both.

### Added

- **`--plan-out <file>` and `--apply <file>` on `issue edit`.** More than one
  key goes through a plan, and only through a plan: the direct multi-key
  spelling is refused, because it would be the convenient one and then nobody
  writes a plan again.

  A plan costs **one** request whatever its row count. Every row needs the
  baseline `--if-unchanged` would take, and the obvious way to collect fifty is
  fifty `issue get` calls; `key IN (...)` returns them in one page.

  Fifty rows is the cap, and it is about how much a person reads rather than
  what the API can carry. A plan applies one change to many issues; a different
  change per row is a second plan.

- **Re-running an apply is the resume, and there is no flag for it.** A row that
  already landed is reported `skipped` and no request is sent, because that is
  what the idempotency key recorded on it means. An interrupted run is finished
  by running it again, and nothing is edited twice.

### Output contract

- **`issue.plan` v1 and `issue.apply` v1 are new kinds.** A plan carries intent
  and never requests: a row names an issue, a baseline and an idempotency key,
  and `--apply` rebuilds every request through the same builder the single-issue
  edit uses. Nothing in the file becomes a method, a path or a body. That is the
  whole reason for the shape, because a plan of recorded requests would make any
  file executable input carrying your credential.

- **A failing row does not stop an apply.** Every row is attempted and reported
  `applied`, `skipped` or `failed` with its own error `code`. This is the
  opposite of `epic add`, which stops at the first failure and reports the rest
  `not-attempted`, and the difference is deliberate: `epic add` moves a set into
  an epic as one operation, and a plan is a batch of independent edits that
  happen to share a change.

- **A partial apply writes its document and exits with the cause's own code**,
  not a new one: `7` for a stale row, `6` for permission, `8` for a rate limit.
  There is no "partial write" code, because `3` means a truncated *result set*,
  which a write does not have. Where several rows fail, the exit is the first
  that is not `STALE_WRITE`: a stale row is the ordinary outcome of two people
  touching one ticket, and a permission error or a rate limit is systemic.

- **Two refusals on `issue edit` changed their `code`, and this is the breaking
  line.** `jr issue edit` with no key was `INVALID_USAGE` and is now
  `NO_ISSUES`. `jr issue edit A B` was `INVALID_USAGE`, because the command
  accepted exactly one argument, and is now `BULK_NEEDS_A_PLAN`. Both stay exit
  2. A script branching on the exit sees no change; one branching on `code`
  does, and `code` is the field this contract tells people to branch on.

- Nine other new codes, all exit 2 except two, all listed under **Plans and
  applies** in `docs/output-contract.md`: `INVALID_PLAN`, `NO_BASELINE`,
  `PLAN_NOT_READ`, `PLAN_NOT_WRITTEN` (1), `PLAN_TAKES_NO_KEYS`,
  `PLAN_CARRIES_THE_CHANGE`, `PLAN_CARRIES_THE_BASELINE`,
  `CONFLICTING_PLAN_FLAGS`, `UNKNOWN_ISSUE` (5).

- No other kind moved, and no exit code changed meaning.

### Internal

- `ParsePlan` is the first document reader in this tree. Nothing here parsed a
  document before, in any format: `jr` had only ever written its contract. What
  that reader accepts becomes an edit sent with the caller's credential, so
  `FuzzParsePlanAcceptsOnlyWhatIsSafeToApply` asserts a postcondition rather
  than absence of panic: every accepted row names a key `ParseKey`
  canonicalizes, carries a key the ledger can record, and appears once.
- Four invariants added to `docs/invariants.md`, citing seven tests.

## [0.11.0] - 2026-09-03

**`jr issue list --precondition` puts the stale-write baseline on every row, so
editing what you listed stops costing a request per issue.**

`--if-unchanged` has been the answer to a lost write since the first release,
and getting a value to pass it has been the problem. `issue get` mints one every time, because
the decision to write comes after the read and nobody can ask in advance for a
safety value they do not yet know they need. A listing minted none, and the
argument for that was sound: a token is sixty-odd bytes on every row of every
listing, and no field appears in this tool's output unless it was requested.

The consequence was that the sequence people actually run paid for it. "List the
blocked issues, edit the three that matter" cost one request for the listing and
then one `issue get` per row, to fetch a baseline the listing already held: the
row carries Jira's own `updated`, which is all a token is minted from.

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

Minor, and for one line of it: `jr issue edit --if-unchanged ""` used to write
unconditionally and now exits 2. If nothing you run passes that flag an empty
value, everything here is additive and `issue.list` moving to v8 is the only
thing to read. **Output contract** has both.

### Added

- **`--precondition` on `issue list`.** Off by default. On, every row carries
  the same opaque token `jr issue get` reports, and a `precondition` column is
  appended to the TSV. It is derived from the `updated` the row already holds,
  so it costs no extra request; it is off by default because most listings are
  not read by somebody about to write, and it appends rather than inserts, so
  turning it on cannot move a column a script already counts. This is the same
  bargain `--url` and `--age` make.

  A row for an issue Jira reports no `updated` for carries no token, and the
  attribute is absent rather than empty. A baseline that matches anything is
  worse than no baseline, because it turns the check into a formality exactly
  when it is needed.

### Output contract

- **`issue.list` moves to v8**, gaining an optional `precondition` attribute on
  each row. It is present only with `--precondition` and absent otherwise, so a
  consumer that does not pass the flag parses byte-identical documents.
  `issue.get` is unchanged at v9 and has carried the attribute since v5.

- **`INVALID_PRECONDITION` now also covers an empty `--if-unchanged`.** Exit 2,
  as it already was for every other unusable value. The error `code` is
  unchanged and no new one appears; what widened is the set of inputs that
  reach it. See **Fixed**.

- No other kind moved, and no exit code changed meaning.

### Fixed

- **`--if-unchanged ""` wrote unconditionally.** A flag given an empty value and
  a flag nobody typed are the same string once they reach the command, and they
  are opposite requests: one caller asked for a stale-write check and has no
  baseline to make one from, the other asked for no check at all. Writing for
  both is the worse half in every case, because the caller who typed the flag
  believes a check ran, and a lost edit then looks exactly like a successful
  write.

  This is the breaking line, and it is in this release rather than a later one
  because `--precondition` is what makes the empty value easy to produce: a row
  with no `updated` has an empty cell, and a shell loop hands it straight to the
  flag. Omitting the flag still writes unconditionally, which is unchanged.

- **A `precondition` could be minted that `--if-unchanged` then refused.** An
  issue dated before year 1 UTC canonicalizes to a negative year, which the
  token's own layout cannot read back, so the write verbs reported
  `INVALID_PRECONDITION` about a value this tool had just handed the caller. No
  Jira serves such a date, so nobody hit this; it is fixed because "anything
  `jr` mints, `jr` accepts" should be a property rather than a coincidence.
  Found by a fuzz target that mints and then parses, added in this release.

### Internal

- The get-only schema is gone. It existed to declare what only a record could
  carry, and that set is now empty: the comment thread moved to the shared shape
  when `issue list --with-comments` shipped, and the precondition moves for the
  same reason now. One shape serves both kinds, which is what a row and a record
  parsing identically always meant.
- `FuzzAMintedBaselineIsAlwaysAcceptedBack` is the round trip in the direction
  the existing precondition target does not cover. It found the bug above in
  under a second.
- A test that asserted stamping refuses an unparseable timestamp was passing for
  the wrong reason: the decoder rejects the value first, so the branch it named
  is unreachable from the command. It now pins the mechanism that does the work,
  and a second test covers the branch where it can fire.

## [0.10.2] - 2026-09-03

**`jr` installs from Homebrew now, and that is the headline because it is the
one that unblocked somebody.** A user could not run the tool at all: macOS
reported that Apple could not verify the binary is free of malware and killed
it. Released binaries are cross-compiled on Linux runners with no Apple signing
identity, so they are not notarized, and Gatekeeper refuses a quarantined
executable that is not signed with a Developer ID. The attribute is attached by
whatever *fetched* the file, and `brew` fetches with `curl`, which does not
attach it.

```console
$ brew install kmoneil/tap/jr
```

The rest of the release is about answers that were narrower than they looked. An
empty collection now says what it was empty *about*, and `issue activity` gained
the two filters it needed to be asked a question about a person rather than
about one project.

Patch: everything here is additive. No kind moved a schema version. One new
warning `code` appears on stderr, which changes no exit code and reaches no
stdout, so read **Output contract** below only if something parses stderr.

### Added

- **`brew install kmoneil/tap/jr`.** The full profile, macOS and Linux, both
  architectures, from [kmoneil/homebrew-tap][tap]. It also sidesteps Gatekeeper
  entirely. `jr-agent`, `jr-reader` and `jr-ci` stay tarball-only: they exist for
  containers, and a container does not run Homebrew.
- **`--all-projects` on `issue activity`.** "What did I do today" is a question
  about a person, not about one project, and scoped to the context's project it
  answered the narrower one in bytes identical to the wider one. The flag lifts
  the scope in the query and in the envelope together.
- **`--changed-field` and `--not-changed-field` on `issue activity`**, and
  `--not-changed-field` on `issue history`. One day of one project can be 110
  events of which fifteen carry signal, and `--kind` cannot cut the rest because
  `Rank`, `Sprint` and `assignee` are all `kind=field`. An event that moves no
  field, which is every comment and every worklog, is never dropped by the
  negative and never matched by the positive. `Rank` is **not** excluded by
  default: a default that quietly withholds rows is the one thing this tool does
  not do.

### Output contract

- **`EMPTY_RESULT`, a new warning `code`,** on any collection that comes back
  complete and holding no rows. It carries the row count, the context scope, or
  `scope=none` where `--all-projects` lifted it, and any bound the command
  resolved rather than the caller typing it: the instant a bare `--since` became
  in the Jira account's timezone, the account `currentUser` resolved to.

      EMPTY_RESULT: 0 events, project=ENG, since=2026-09-02T05:00:00Z, user=<id>

  A populated collection describes its own frame, because the rows name their
  projects and their dates. Zero rows is the one result with no data left to
  infer one from, and it is byte-identical however narrow the question was.
  `SCOPE_MISMATCH` already covered the caller who typed the contradiction; this
  covers the caller who typed nothing. Exit stays 0 and stdout is unchanged.

- No kind moved a schema version, and no exit code changed meaning.

### Fixed

- **The exit-3 advice named a flag that `issue activity` does not have.** The
  skill's exit table said to resume with `--page-token`; that command declares
  exit 3 and has no such flag, because an event feed is merged from three
  projections and an offset into it names no place a request can start from. The
  per-error `remedy` was correct all along and the generic table was not.
- **`--user` on `issue activity` is documented as matching who Jira recorded**,
  which is not always who did the work. An integration writes as itself, so
  commit links and build results carry its service account and never match a
  person. Somebody who spent a day on an issue entirely through commits has no
  events, and that empty answer is correct.
- **The install docs said nothing about Gatekeeper.** `docs/troubleshooting.md`
  gains an *It will not start* section, placed first because every other section
  there presumes a binary that runs.

### Internal

- `registry.Command` gains `EmptyFrame`, so a command contributes the bounds it
  resolved to the warning above without `internal/cli` knowing what a query is.
- `TestEveryFlagChangesWhatTheCommandDoes` learned that a negative filter can
  only be observed removing something that is there, which its positive twin
  never needs, because keeping only a value nobody has empties the document and
  an emptied document is a change too.

## [0.10.1] - 2026-09-01

**`jr doctor` now reports what the connection did, not only what it was
configured to do.** The transport check used to describe the TLS chain that was
configured: the bundle path, the client certificate, and where each came from.
It could not say whether the chain that verified went through the bundle at
all, or which version was negotiated, because both are properties of a
connection rather than of a configuration. A bundle that was named, read, and
added to the pool is still one the site may never need, and "the system trust
store plus corporate-root.pem" read the same either way.

Patch: everything here is additive. One kind moved a schema version, and every
attribute it gained is optional, so read **Output contract** below only if you
parse `doctor`.

### Added

- **The transport check reports the connection a response arrived on.** Once
  one has, it carries `tls`, `tls-version`, and `verified-against`, and its
  summary says what happened rather than what was set:

      TLS 1.3, verified against the system trust store, no proxy
      TLS 1.3, verified against the system trust store (corporate-root.pem was not needed), no proxy
      plain HTTP, nothing to verify, no proxy

  `verified-against` is `system` or `bundle`. `bundle` means no chain verified
  without a certificate from your `--ca-bundle`; `system` with a bundle
  configured means the setting is doing nothing, and the summary names the
  file. The issuer is deliberately not reported: a root's subject can name an
  employer, and this document is what gets pasted into a bug report.

  A site that never answered, and a replayed fixture, both leave the three
  attributes absent and the summary ends `no connection observed`, because the
  alternative was a claim about a chain nobody verified. `tls="false"` is only
  ever a plain `http://` site that answered.

  Measured against a public Jira over TLS with the system roots, and again with
  an unrelated bundle on `--ca-bundle`: the second run names the bundle as not
  needed, which is the finding this exists for.

### Output contract

One kind moved. No `code` string was added, no exit code means anything
different, no default column set changed, and no kind was removed or renamed.

- **`doctor` v1 → v2.** Three new optional attributes on the `transport` check:
  `tls` (bool), `tls-version` (string, as `crypto/tls` names it), and
  `verified-against` (enum: `system`, `bundle`). Present only once a response
  has arrived. A consumer reading v1 reads v2 unchanged.

### Internal

Not user-visible, and here because two of them changed what a green run means.

- **The Data Center recording rig refuses a profile that names a Jira it is not
  serving.** `make dc-up` recreates the compose network and Docker hands it the
  first free subnet, `auth login` leaves an existing context alone by design,
  and for a fortnight the throwaway profile named yesterday's container: every
  command against it timed out in a way that read as a network failure. Every
  rig script now runs one guard first, which also refuses a binary this machine
  cannot exec, and `dc-up` runs it last as its own post-condition.
- **The weekly mutation sweep's verdict comes from its own log.** `make` exits 2
  for any failed recipe, so a moved baseline and a sweep that measured nothing
  reached the workflow as one number, and every moved baseline was filed as a
  run that could not produce a count. The sweep now writes `sweep: matched`,
  `moved`, or `broken` into the log it was already archiving and the workflow
  reads that line. `internal/render`'s baseline drops from 13 surviving mutants
  to 12.
- **The commit-msg hook refuses tool attribution**, after a session trailer
  reached ten commits on `main` unread and removing it cost a history rewrite.
  0.9.3 is recorded above as withdrawn for the same reason.
- **The README's authorship paragraph says authorship.** It stood next to the
  word liability and was quotable as a warranty by somebody who had not opened
  `LICENSE`, which is where Apache-2.0 sections 7 to 9 govern that.

## [0.10.0] - 2026-08-28

**`jr` now says what its answers were computed over.** An agent used 0.9.3 for
one ordinary read-only task against a Data Center site and summed the tool up in
a sentence: the refusals are excellent, the silences are dangerous, and on an
ordinary day it hit three silences for every refusal. Every change here is one
of those silences.

The one that cost it most: a query is combined with the context's project, so a
`--jql` naming issues in another project returns a complete, exit-0 result that
is missing them. Its 195-row pull was internally consistent and 23% short of the
answer, and nothing in the document said which project it was about.

Minor rather than patch on one count, and it is small: `--project ""` used to be
accepted and is now refused. Everything else is additive. If you parse output,
read **Output contract** below.

### Added

- **`<global-flags>` in `jr schema <command>`.** Thirteen flags are declared on
  the root and inherited by every command, and until now they appeared in
  `--help` and in no `jr schema` output anywhere. `jr schema issue.activity`
  reported seven flags and the binary took eight; the eighth was `--project`,
  which filters that command's results.

  Each entry carries an `affects` attribute **for that command**:

  | `affects` | Means |
  | --- | --- |
  | `result` | narrows what this command's rows are, and nothing in the result says so |
  | `provenance` | decides which Jira answers; the envelope's `site` reports which one did |
  | `invocation` | changes how it runs or prints, not what the answer is |

  It is per command-and-flag, not per flag: `--project` is `result` on
  `issue list` and `invocation` on `auth token`. `affects="result"` is the one
  to read before trusting a count, and today only `--project` and `--board` ever
  carry it.

- **`project` and `board` on the result envelope**, beside `site`:

      <result kind="issue.list" v="7" site="https://jira.example" project="ENG">

  They report the scope the command **read**, not the scope the context holds,
  so `--all-projects` emits neither and a document that named a project there
  would be describing a frame its rows did not come from. Absent means no scope
  was applied. TSV has no envelope and so carries neither, exactly as it carries
  no `site`.

- **`--changed-field` on `issue history`**, repeatable. A changelog carries
  every description edit as a full before-and-after body on one row, so one call
  could cost more to read than every other question about an issue put together.

      jr issue history ENG-101 --changed-field status

  It matches the name the changelog records, or the field's id where the server
  sends one, and deliberately does not resolve through the site's field
  catalogue: Jira 9.12 Data Center sends no field id in a changelog at all, so
  resolving a name to a `customfield_` id would match nothing there. It filters
  in this process, so it saves output and context rather than requests, and it
  cannot change whether a result is complete.

### Changed

- **`--project ""` and `--board ""` are refused** with `EMPTY_SCOPE` at exit 2.
  An empty scope never lifted the scope: it fell back to the context's, so the
  query ran against a project nobody named and returned a complete, empty,
  exit-0 result. It is the flag that is refused and never the environment — an
  exported-but-empty `JIRA_PROJECT` is a shell's configuration rather than a
  request. `context create` and `context edit` are unaffected: their `--project`
  is their own flag clearing a stored setting, and `--unset project` is still
  how you clear one.

  **This is the only reason this release takes the minor position.**

- **`jr schema` describes the global flags it inherits**, so `flags count` is no
  longer a count of some of them. A global a command shadows with a flag of its
  own is omitted, matching what `--help` already did.

- **`docs/commands.md` generates its global-flag table** instead of listing them
  in a hand-written sentence, which had twelve of the thirteen: `--ca-bundle`
  had been added to the root and never to the prose.

- **The shipped skill's one hand-written exception is gone.** It claimed
  `--limit` is unlisted on paginated commands, which was measurably false on all
  four. In its place is the caveat that is now true: a scoped query is complete
  within a frame the result document names.

### Fixed

- **An out-of-scope `--jql` is no longer silent.** `SCOPE_MISMATCH` on stderr,
  exit 0, rows unchanged:

      jr issue list --jql 'key = OPS-208'      # context project is ENG

  It reads the fragment as tokens, so a project key inside a string value is a
  value, and fires only on positive selection — `project != OPS` says nothing.
  Measured over the 22 distinct `--jql` fragments in this repository's docs and
  examples: exactly one warns, and it genuinely cannot match.

- **A mistyped `--changed-field` says what the issue does hold.**
  `UNKNOWN_CHANGED_FIELD` on stderr at exit 0, listing the fields that did
  change, because a mistyped field and a field nobody touched otherwise produce
  the same zero rows.

- **`internal/lint` no longer fails intermittently against a clean tree.** Six
  tests build or list the binary and `go test` runs them in parallel; each build
  of a main package shells out to git to stamp a revision, and that call
  intermittently failed at roughly two runs in five. Nothing user-visible, and
  it is here because it made the suite untrustworthy for as long as it went
  unnamed — the failure message was `exit status 1` and a blank line, because
  the helper read a field only `Output` populates and it was calling `Run`.

### Output contract

One kind moved, plus three new `code` strings and two new envelope attributes.
No default column set changed, no exit code means anything different, and no
kind was removed or renamed.

- **`schema.command` v1 → v2.** New `<global-flags>` element on every command
  record, listing the globals that command inherits, each with an `affects`
  attribute. It is always present rather than optional: a caller reading it to
  find out what can narrow their results has to be able to tell "nothing does"
  from "this build does not say". `schema.commands`, the list form, is
  unchanged.

- **`project` and `board` on `<result>`**, optional, beside `site`. **No kind's
  schema version moves for them.** The envelope is written outside every
  registered kind shape — `jr contract` describes payloads — which `make golden`
  confirms by not moving a byte of `testdata/kinds`.

- **One new error `code`: `EMPTY_SCOPE`**, exit 2, on `--project ""` and
  `--board ""`. This is the breaking change: an input that was accepted is now
  refused, which the stability policy puts in the minor position.

- **Two new warning `code` strings: `SCOPE_MISMATCH` and
  `UNKNOWN_CHANGED_FIELD`.** Both are stderr documents at exit 0 and neither
  bumps a kind version. A warning is a separate document, so no existing
  consumer is reading for one it has never seen.

Both are listed in [output-contract.md](docs/output-contract.md) and in
[troubleshooting.md](docs/troubleshooting.md), and the section of
troubleshooting that used to say an exit-0 empty result "is an honest 'nothing
matched'" now says to check the scope first, because that sentence was the one
that would have told this reviewer their short answer was fine.

## 0.9.3 - 2026-08-21 (withdrawn)

**This release was deleted on 2026-08-28 and its tag no longer exists.** It is
unlinked for that reason: there is nothing to link to. The section is kept
because a changelog records what happened, and 0.9.3 happened. Every change
below shipped, and all of it is in 0.10.0.

Nothing was wrong with the code. The tag pointed into a stretch of history that
was rewritten to strip a tool-attribution trailer from fifteen commit messages,
and a tag left pointing at the pre-rewrite commits was the last thing holding
them. No binary from it had ever been downloaded, which is what made deleting
it cheap enough to prefer over keeping it.

If you pinned 0.9.3, move to 0.10.0. If you already fetched it, your clone
still has the tag and the old commits under it; nothing here removes those.

**Any field on an issue can now be written.** `issue create` and `issue edit`
took a fixed set of fields and had no escape hatch, so every custom field on a
screen was unreachable and the only way to set story points was to leave this
tool for `curl`, losing the dry run, the precondition, and the validation on
the way out.

Additive on every count. Every invocation you make today still runs, means the
same thing, and produces the same document, with two exceptions that are both
new spellings rather than changed ones. Three kinds gained an optional element
and moved a schema version; if you parse output, read **Output contract**
below, because that list is the part with consequences.

Patch, and the first release here where a kind's version moves for an additive
change. See the new stability row for why that does not make it breaking.

### Added

- **`--field id=value` on `issue create` and `issue edit`.** The id or the name
  both work, and the value is typed from your site's own field catalogue, so a
  number field refuses a value that is not a number before anything is sent.
  Repeat one id to build an array; nothing is split on commas, because a comma
  is a character a value may contain.

      jr issue edit ENG-101 --field 'Story Points=5'
      jr issue create --type Story --summary Retry --field customfield_10140=5

  On a read `--field` selects a column and takes a bare name. The `=` is what
  separates the two senses, and a bare name on a write is refused rather than
  read as the other one.

- **`--field-json id=<json>` on the same two commands**, whose value is sent
  exactly as written. It is not a convenience. Jira reports Epic Link, Rank,
  Team, Parent Link and most plugin fields as schema type `any`, which says
  nothing about what to send, so `--field` refuses those by name and points
  here rather than guessing:

      jr issue edit ENG-101 --field-json customfield_11350='"ENG-42"'

- **`--header` on `auth token`**, which prints `Authorization: <value>` on one
  line and nothing else, so a shell can capture the whole output:

      curl -H "$(jr auth token --header)" ...

  Without it the command emits a document like every other command, and no
  format in this contract is safe to interpolate into a header. Capturing one
  whole and using it produced curl status `000`, which is what curl also
  reports for a network failure, so the mistake did not announce itself.
  `--header` with an explicit `--format` is refused with `HEADER_AND_FORMAT`:
  they name two different outputs.

- **Jira's own type key for a custom field**, as an optional `custom-type`
  element on `field list`, `meta createmeta` and `meta transitions`. It was
  being read off the wire and discarded. It is the only thing that says what
  JSON a value has to be: measured against a Data Center, thirteen custom
  fields all carry it and five of them report schema type `any`, which without
  the key makes those five one undifferentiated type.

### Fixed

- **A flag that is really a positional argument now says so.**
  `jr sprint add --sprint 128 ENG-1` was refused with an empty suggestion list,
  because the candidates were the command's flags and `sprint` is a declared
  argument. It now answers `sprint is an argument, not a flag`, with the usage
  line. Exact matches only, so a typo of a real flag still gets the flag
  suggestion it always did.

### Output contract

Three kinds moved, all for the same added optional element. Nothing was removed
or renamed, no default column set changed, no exit code or error `code` means
anything different, and no input that was accepted before is refused now.

- **`field.list` v1 → v2.** New optional `custom-type` element, carrying Jira's
  `schema.custom` key for a custom field and absent on a system field. **The
  default TSV columns are unchanged**, so a script splitting on tabs keeps the
  four cells it had; the element reaches `xml`, `json` and `yaml`.
- **`meta.createmeta` v1 → v2.** The same element on every field of a create
  screen, with the same default columns.
- **`meta.transitions` v2 → v3.** The same element, and this kind moved only
  because it shares its field shape with `meta.createmeta`. Nothing else about
  a transition changed.

Six new error `code` strings, all on inputs that were previously refused as an
unknown flag: `FIELD_NOT_KV`, `FIELD_HAS_A_FLAG`, `FIELD_TYPE_UNSUPPORTED`,
`FIELD_NOT_A_NUMBER`, `FIELD_NOT_JSON`, and `DUPLICATE_FIELD`, plus
`HEADER_AND_FORMAT` on `auth token`. Each exits 2 and each is listed in
[output-contract.md](docs/output-contract.md) and
[troubleshooting.md](docs/troubleshooting.md).

**The stability policy has two corrections**, and this release is what found
them. `v` was documented as moving "on breaking change", which was never what
the gate enforced: `make golden` refuses a changed shape at an unchanged
version, additive or not. And there was no row for a kind version moving on its
own. There is now, and it says what this release does: kind versions move
independently of the release, so price the release on the rows describing what
changed and list the kinds here.

## [0.9.2] - 2026-08-19

**Emphasis this tool refused to write, and could have written, now converts.**
The count of such documents in its own adversarial corpus went from 75 to zero.

Nothing about any document's shape moved. No kind's schema version moved, no
default column set changed, no exit code or error `code` means anything
different, and no input that converted before converts differently now. If your
bodies convert today, this release changes nothing you do.

Patch on every count, and it is the second patch of the day: 0.9.1 settled the
markdown a body converts to, and this one is about the bodies that never got
that far.

### Fixed

- **Emphasis with no spelling is no longer refused when a spelling exists.**
  Writing a run of emphasis means choosing three things at every position: which
  mark opens the span, how far it reaches, and which of `*` or `_` it is written
  with. The writer fixed all three at the moment it reached them, so a choice
  that was correct where it was made could leave the rest of the line with
  nothing, and the document was refused over a decision three nodes earlier.

  It searches the line now, in the same order it used to walk it, and only after
  the ordinary walk has refused. A body that converts today converts identically.

- **The writer asks the reader about a spelling its own rules refuse.** Two of
  those rules were approximations of how a reader pairs delimiters: one refused
  a bold span whose content held a stray `*`, which is only a collision when
  that `*` does not pair with another one inside. `**a*b*c**` is fine and
  `**a*bc**` is not, and only the reader can tell them apart.

  So the last thing the writer tries is dropping those rules, writing the
  candidate, reading it back, and comparing it with the document it started
  from. A candidate the reader does not agree with is not written. Together with
  the search above, this took the emphasis refusals to zero.

- **A code block whose language starts with its own fence character is no longer
  mangled.** The opening line of a fenced block is a run of the fence character
  and then the language, so a language of ``~`x`` after `~~~` read as a fence of
  four and a language of `` `x ``: a character of content gone, and a closing
  fence that no longer closed anything. The document came back as `a code fence
  that is never closed`, pointing at a line nobody wrote. A space separates them
  now, written only where it is needed.

### Output contract

No kind's schema version moved.

- `docs/output-contract.md` now says that the emphasis spelling is searched over
  the whole line rather than fixed one span at a time, and that a spelling the
  writer's own rules refuse is offered to the reader before it is given up on.
  Both describe behaviour a caller can observe only as fewer refusals.

## [0.9.1] - 2026-08-19

**Bodies this tool refused to convert, and could have converted, now convert.
And the markdown a body converts to is a fixed point: read it back, write it
again, and you get the same characters.**

Nothing about any document's shape moved. No kind's schema version moved, no
default column set changed, and no exit code or error `code` means anything
different. If `issue get` and `issue create` do what you need today, this
release changes nothing you do. It is for the bodies that exited 2 with
`MARKDOWN_UNSUPPORTED` and for anyone whose text came back different when they
piped it through twice.

Patch on every count. Sixty-three inputs move from refused to accepted, which
[the stability policy](docs/output-contract.md#stability-policy) calls additive
in as many words, and nothing moved the other way in either golden.

### Fixed

- **Three or more emphasis spans against each other are no longer refused.**
  Every emphasis span wrote itself expecting the next one to open with an
  asterisk, so a span with an emphasis neighbour took the underscore and left
  the asterisk for it. Two spans can both be satisfied that way and three
  cannot: the middle one has an underscore on its left and an asterisk expected
  on its right, and no character is left. `_a_**b**_c_` is a document Jira
  stores and CommonMark reads back as exactly the three spans it came from, and
  it was refused, along with every other document of that shape:

  ```console
  $ jr issue get ENG-1
  ADF_UNREPRESENTABLE: the document contains emphasis that markdown cannot
  spell unambiguously here, which markdown cannot represent (at doc > paragraph)
  ```

  62 inputs in the converter's own corpus were refused this way.

- **A span the writer could not follow is reconsidered rather than refused.**
  The writer took the first spelling that worked at each position and never went
  back, so a span that was correct on its own could leave the rest of the line
  with no spelling, and the document was refused over a choice made three nodes
  earlier. It searches the line now, in the same order, and only after the
  ordinary walk has already refused, so a body that converts today converts
  identically and no faster path pays for it.

- **The markdown a body converts to no longer keeps changing.** A mark on
  whitespace cannot be written down, so it is dropped when that whitespace lands
  at the edge of an emphasised span. Which span an edge belongs to is decided
  while writing, and only one marked space landed at an edge per conversion, so
  a body with two of them needed three conversions before its text stopped
  moving. Reading a body out of `issue get` and piping it back in did not give
  you the same document you started with, and nothing said which of the two
  answers was the real one. The conversion settles before it returns.

  It settles only through a document it is still carrying exactly. A text node
  holding a newline is written with the newline, and although reading that back
  joins the lines with a space the way a soft break does, the newline is a
  character and settling never buys stability with one.

### Output contract

No kind's schema version moved.

- The stability policy has a new row, for changing the text a command emits
  inside a field whose shape is unchanged. It is additive where that text was
  not stable and breaking where it was, and it exists because the settling
  change above is the first one that needed it and the policy answered by
  precedent rather than by rule three times before.
- `docs/output-contract.md` now states that a body's markdown is a fixed point,
  that the emphasis spelling is chosen over the whole line rather than one span
  at a time, and that a document needing a single delimiter run to close one
  mark and open another is still refused. The last of those was already the
  behaviour and was not written down.

## [0.9.0] - 2026-08-18

**A table row holding more cells than its header row is refused now, in both
directions, where it used to lose the extra cells and say nothing.**

That is the whole of what changed for a caller. If no table you read out of Jira
or send to it has a row wider than its header, this release changes nothing you
do, and you are upgrading for a silent loss you were not hitting.

Minor rather than a patch on one count and only one: an input that used to be
accepted is now refused. The rest of the release is additive or internal and
would not have moved the version by itself, which is the arithmetic
[the stability policy](docs/output-contract.md#stability-policy) now states in
each row rather than leaving to be assembled from two sections.

### Fixed

- **A table row wider than its header row no longer loses its extra cells.**
  `ToMarkdown` took its width from the header row and wrote exactly that many
  cells per row, so everything past that width was dropped, with no error and
  exit 0. A body row holding `KEPT`, `DROPPED`, and `ALSO-DROPPED` under a
  one-cell header came out as:

  ```
  | H |
  | --- |
  | KEPT |
  ```

  It is now `ADF_UNREPRESENTABLE` at exit 2, naming the row rather than the
  table, because the next question is always which one:

  ```console
  $ jr issue get ENG-1
  ADF_UNREPRESENTABLE: the document contains a table row of 3 cells under a
  header row of 1, which markdown cannot represent (at doc > table > tableRow 2)
  ```

  `--raw-body` emits the document exactly as Jira sent it, as it does for every
  other refusal, so nothing is unreachable.

  **The same refusal covers markdown you send.** `FromMarkdown` built each row
  from its own pipe count with no reference to the header, so a one-cell header
  over `| b | c |` built two cells under one. GFM ignores the excess cells of a
  long row by definition, so that markdown is a one-column table whose second
  cell does not exist, and this tool was turning it into content on its way to
  Jira. The two defects hid each other: the parser kept a cell GFM discards and
  the writer dropped a cell that existed, so the round trip came out looking
  clean.

  **A row with *fewer* cells than the header is still padded**, and the
  asymmetry is deliberate. The cells a short row gains are empty, so nothing a
  reader sees is invented; a cell dropped from a long row is content somebody
  wrote.

  Measured before it shipped: three of the 1852 inputs in this converter's
  markdown corpus build such a row, and **none of the 247 documents recorded
  from a real Jira**. If you have never seen a ragged table, that is why.

### Changed

- **Every rule in the stability policy now says which position of the release
  version it moves.** It classified a change as major or minor and left a
  demotion two sections down to be applied by the reader, which is a rule
  assembled from two places and it was assembled inconsistently: 0.6.0, 0.7.0
  and 0.8.0 each took the minor position for purely additive content and each
  should have been a patch. The document now lists where it was not followed.
  Nothing is re-tagged and no published release changes; what changes is how the
  next number is picked. The policy also gained the two rows whose absence
  caused it, for **adding a command** and **adding a kind**, both additive.

### Output contract

- **Nothing moved.** No kind changed shape, no kind version was bumped, no
  default column set changed, and no exit code or error `code` changed meaning.
  `ADF_UNREPRESENTABLE` is not new; it now covers one more construct, which is
  listed with the others in
  [output-contract.md](docs/output-contract.md).

### Internal

Not user-visible, and here because it is what found the bug above.

- **What the converter loses is pinned, not only what it refuses.** The
  round-trip fuzzer permits the first conversion to change the text, for a real
  reason: emphasis has two delimiter characters, so the same span written with
  underscores and with asterisks is one document written two ways. The allowance
  is not restricted to spelling, so a first pass that moved a mark, dropped a
  node, or changed a table's shape converged just as readily and the fuzzer was
  green on all of it. Sixty-five inputs in its own corpus lose something on that
  pass. They are a golden now, and the table defect was the first thing it
  caught.

## [0.8.0] - 2026-08-18

`jr doctor` explains why this tool will not work here, one check per layer
between the binary and an answer from Jira, and reports every one of them
whether it passed or not.

**It exits 0 whenever the checks ran, whatever they found.** A diagnostic that
exited non-zero on a finding would make "did the diagnostic run" and "is this
configuration healthy" the same signal, and telling those apart is the only
reason to run it. Branch on the document: `doctor/@status` for the roll-up, or
one check's `@status` for the layer you care about. A non-zero exit means the
command itself could not run.

The failures it exists for are the ones where the first request fails and the
reason is three layers below it. A 401 from a Data Center under a context path
is indistinguishable, from the error alone, from a 401 because the token
expired, a 401 because a proxy stripped the header, and a 401 because the site
URL lost its context path and the request reached a different application.
Each of those was answerable before, by running six commands and knowing which
six.

Minor rather than a patch on two counts, both additive: a new command and a new
kind. **No existing kind moved a schema version**, no default column set
changed, and no exit code or error `code` changed meaning.

### Added

- **`jr doctor`**, which reports eight checks in the order the layers stack:
  the configuration, the credential, the site URL and its context path, the
  proxy and TLS settings, the deployment probe, the clock, the account, and
  whatever the site discloses about rate limits. Each carries `ok`, `failed`,
  or `skipped`.

  ```console
  $ jr doctor --format tsv | grep -v $'\tok$'
  field           value
  @status         failed
  @failed         1
  account/@status failed
  account/@code   UNAUTHORIZED
  account/summary Jira rejected the credentials
  account/remedy  run `jr auth login`, or check that the token has not expired
  ```

  Every check is reported, including the ones that passed, because a diagnostic
  that prints only problems cannot be told apart from one whose checks never
  ran. A `failed` check carries the same `code`, `detail`, and `remedy` the
  failing layer would have produced on its own, so
  [troubleshooting.md](docs/troubleshooting.md) answers a code found here or
  anywhere else. A `skipped` check names the check it was waiting on: read down
  and act on the first failure, because the ones below it are usually the same
  cause counted again.

  It needs no credential and no reachable site, and it is in every profile
  including `reader` and `ci`. A site that answers the deployment probe
  anonymously is still probed when nothing is stored, so "this site is reachable
  and is Data Center 10.4" reaches somebody whose actual problem is that they
  never logged in.

  Three things it reports that no other command will: the URL a request really
  resolves to, built by the same code that builds a request, so a base and an
  endpoint that disagree about a context path are visible; the proxy in effect,
  which comes from `HTTPS_PROXY` and `NO_PROXY` and which nobody configured
  here; and whether the deployment came from the probe, from its cache, or from
  `--api-version`, since a stale cached answer and a fresh one are different
  claims. `--refresh` forces the probe. The clock is never cached, because a
  cached clock is not a clock.

- **`CLOCK_SKEW`**, the one error `code` only `jr doctor` produces. It compares
  this machine's clock against the site's own and fails the check at a minute or
  more apart, because a minute is the finest bound JQL has: no operator this
  tool can send bisects one, measured on both deployments. A machine a minute
  out asks Jira for a different window than the one it computed, and every
  `--since` cursor, relative date, and worklog window is affected silently.

- **What a site discloses about rate limiting**, reported verbatim by the
  `limits` check: Cloud states a policy on every response and a default Data
  Center sends none at all. A site that advertises nothing says so rather than
  reporting zeros.

### Output contract

- **`doctor` v1**, new. One roll-up plus one element per check, each with a
  closed `status` of `ok`, `failed`, or `skipped`, its own typed attributes, and
  a `summary`. `jr contract` prints the whole shape.

Nothing else moved. No existing kind changed shape, and every command that ran
before runs the same way.

## [0.7.1] - 2026-08-18

Emphasis this converter could spell is no longer refused, and a strike is never
written in two pieces.

**Nothing changed shape.** No kind moved a schema version, no default column set
gained a field, and no exit code or error `code` changed meaning.

A patch, and the row that decides it is [accepting an input that used to be
refused](docs/output-contract.md#stability-policy): fifteen markdown bodies that
exited 2 now convert, which is minor, cascading to the patch position the way
every minor does in `0.y.z`. Nothing moved the other way. No markdown input that
used to be accepted is refused, measured over the 2371 inputs in the converter's
verdict golden, which is the file that exists to see exactly that.

One class of Cloud *document* does move in the other direction, and it is the
third item below. It is not the row above read backwards: that row is about
input a caller sends, and this is a body Jira stores. The old answer for it was
text that said something the document did not, so there is nothing there that a
consumer could have been reading correctly.

### Fixed

- **A span whose text opens on an escaped delimiter is no longer refused.** The
  writer asks whether a live delimiter sits strictly inside a span and would
  close it early, and it read the escapes from one byte too far in, so the
  asterisk in `\*0` counted as live. `\*0` is what emphasis over the text `*0`
  renders to, so the asterisk spelling was refused over a collision that is not
  there, and the underscore cannot close in front of the digit that follows.

  ```console
  $ jr issue comment add ENG-101 '**\*0**0' --body-format markdown
  ```

  Fifteen inputs are affected, every one of them a span whose content opens on
  an escape. They are not new spellings: they are documents that always had one.

- **Emphasis in front of a link is no longer refused.** The writer asks what
  character its closing delimiter will sit against, and for a neighbour carrying
  a link the answer is the bracket that opens it, not the first character of the
  link's text. A bracket is punctuation and the text usually is not, and
  emphasis ending in punctuation can close in front of the first and not the
  second, so `*a.*` in front of a link exited 2. It asks the order the writer
  opens marks in now, so a link's bracket and a strike's tilde both come from
  the list that decides them.

- **A strike is never written in two pieces, and where that leaves no spelling
  the body is refused rather than written wrongly.** `~~` has no flanking rules
  in GFM, so nothing beside it can make it inert, and the only thing that
  changes what it means is another `~~` flush against it: four tildes are text
  to a reader. Writing a span narrower is how this converter answers a span it
  cannot spell, and for a strike that leaves the rest of the mark to open its
  own span at the cut with nothing in between, so the narrower spelling was the
  corruption. A strike over emphasised `a.` and a word came back as
  `~~*a.*~~~~b~~` in the `format="markdown"` body of `jr issue get`.

  Those four tildes came back as text on the next conversion, and the document
  no longer said what Jira stored. It is written the other way round now, with
  the emphasis outside, `*~~a.~~*~~b~~`, which says what it says. **Where the
  span opens on a node carrying nothing but the strike there is no other mark to
  put outside, and the body now exits 2** with `ADF_UNREPRESENTABLE` naming the
  construct, where before it produced the four tildes and exited 0. `--raw-body`
  emits the document exactly as Jira sent it, with `format="adf"`.

  None of the 247 real Cloud documents in this converter's corpus is in that
  class. It needs a strike over emphasis that markdown itself cannot spell,
  which is emphasis ending in punctuation with a word character after it.

- **One spelling changes.** Strong over two literal asterisks was written
  `__\*\*__` and is written `**\*\***` now, which is the asterisk form this
  writer prefers when nothing beside it merges. Both read back as the same
  document, and one document in the 247-document corpus is written this way.

### Output contract

- No kind moved. The refusals above are `ADF_UNREPRESENTABLE`, which is the code
  this conversion has always used for a document markdown cannot represent, and
  the newly accepted inputs answer with the documents they always would have.

## [0.7.0] - 2026-08-17

`jr issue changes` answers "what changed since last time" without gaps or
repeats. Every other Jira poller answers it by listing everything and diffing,
which cannot see a change that reverted, cannot say _what_ moved, is blind to
every field the columns do not project, and re-fetches five thousand issues to
discover that three moved.

**The cursor is a window, not a row, and that is the whole design.** The obvious
resume point is the last row's timestamp and key. It cannot be exact: JQL cannot
express a bound finer than a minute and neither comparison operator bisects one
— measured on both deployments — so a pair cursor has to be applied by this
client, comparing timestamps as this tool publishes them, to the second, against
the order the server walked at whatever precision it stores. Two rows inside one
second sort one way here and possibly the other way there, and the row on a page
boundary is then skipped or repeated. A poller built that way passes every test
anybody writes and drops a transition once a week under load.

So a poll reports `(previous bound, this walk's start]`. Both ends are instants
this tool chose rather than rows it saw, and the next poll compares against the
same instant with `>` where this one used `<=`. Two consecutive answers cover
every instant exactly once, and a bulk edit that stamps four hundred changes with
one timestamp falls entirely inside one or entirely inside the next.

Minor rather than a patch on three counts, all additive: a new command, a new
kind, and a new optional element on the envelope. **No existing kind moved a
schema version**, no default column set changed, and no exit code or error
`code` changed meaning.

### Added

- **`jr issue changes --since <cursor|date>`**, an incremental feed of recorded
  changes across every issue in scope, oldest first.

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

  Pass that token back as `--since` for the next poll. A date or an offset
  starts a new feed. `docs/recipes.md` has the shell loop.

- **`next-since-token`, a new envelope element, and it is not
  `next-page-token`.** A page token says the answer was cut short; a since token
  says it was whole and names where the next answer starts, so it appears on a
  **complete** result — the combination that is refused for a page token. A feed
  carrying its cursor in the existing field would tell every consumer the answer
  was truncated, and exit 3 forever.

- **A poll that was not whole issues no cursor at all.** Cut short by `--limit`,
  by `--max-requests`, or by a changelog the server would not send in full, the
  run exits 3 and carries no token, because advancing past a window that was only
  partly reported is how a feed loses a change silently. Poll again with the same
  `--since`.

### Fixed

- **`jr issue activity` no longer reports a clipped changelog as a complete
  feed.** Cloud's `expand=changelog` on the search is a paged bean bounded at
  forty entries and says so in every response; this tool read neither the bound
  nor the count. An issue with more than forty saves lost its oldest ones and the
  run exited 0 with `complete="true"`.

  It went unmet because the clip lands on the oldest saves — Cloud returns that
  projection newest-first, so a feed about the last week is _usually_ inside the
  newest forty.

  A clipped changelog now makes the run incomplete, exit 3, with the warning
  naming `event` as it already did for a clipped comment thread. **A run over a
  heavily edited Cloud issue that used to exit 0 will now exit 3**, which is the
  answer it should have been giving; a script branching on `$?` will see it.
  Fetching the rest is a further change and is not in this release.

### Output contract

- `issue.changes` v1 is new. No existing kind moved: every schema version is
  unchanged from 0.6.0.
- `next-since-token` is a new optional element on a collection envelope, present
  only on `issue.changes` and only when the poll covered its window. Adding an
  optional element is a minor change under the
  [stability policy](docs/output-contract.md#stability-policy), and no consumer
  that does not read it is affected. TSV carries it no more than it carries
  `site` or `complete`: it has no envelope.
- No new error `code` on an existing command. `issue changes` introduces
  `INVALID_SINCE_TOKEN`, `SINCE_AFTER_NOW`, and `NO_SERVER_TIME`, all on itself
  and all documented in `docs/troubleshooting.md`.
- **`issue.activity` v1 is unchanged in shape and changed in when it is
  complete.** Nothing about the document moved; a run that was silently missing
  changelog entries now says so. That is the truncation rule this contract
  already states, applied to a source that was not counted.

## [0.6.0] - 2026-08-17

A refusal now tells you what to do about it. It names the record it refused, it
names the flag or the verb you probably meant, and when a streamed collection
fails partway it says how many rows are already on stdout.

**Nothing changed shape.** No kind moved a schema version, no default column set
gained a field, no exit code or error `code` changed meaning, and no input that
used to be accepted is refused now.

Minor rather than a patch, and the row that decides it is
[adding a new optional element](docs/output-contract.md#stability-policy):
`INVALID_USAGE` and `UNKNOWN_COMMAND` carry a `detail` they never carried
before. The near misses for two of those paths also moved out of `remedy`,
where a consumer may have learned to read them, into `detail`, which is the
field this contract tells you candidates live in.

### Added

- **A mistyped flag, verb, or command name comes back with the near miss.**

  ```console
  $ jr issue list --assignne ada
  # before: unknown flag: --assignne, and nothing else
  # now:    detail: did you mean: --assignee
  ```

  Mistyping a field name and mistyping a flag name are the same mistake, and
  only the first was answered. The second has the cheapest candidate set in the
  tool: a field costs a request and a catalogue, and a flag is the command's own
  declaration, already in memory and a few dozen strings long.

  Four refusals of a mistyped name existed and three of them ranked candidates
  differently. `jr schema list` matched on substring, so it offered every command
  containing the word; an unknown subcommand used cobra's own suggester; a field
  used edit distance. They are one rule now, `internal/nearest`, and a caller
  gets the same idea of "close" wherever they mistype something.

  **Nothing close still means nothing said.** A refusal listing three unrelated
  candidates reads as an answer and costs a turn to rule out, which is what the
  substring rule was doing. Shorthand flags are not ranked at all: `-q` is one
  character and every other shorthand is one edit from it.

  The candidates go in `detail` and the remedy stays put. Both command paths
  used to return the guess *as* the remedy, so a caller offered a wrong
  suggestion lost the pointer to the command that lists everything.

### Fixed

- **A refusal names the record it refused.** A value that no output format can
  carry is still refused, and the refusal now says which record holds it:

  ```console
  $ jr issue comment list ENG-101
  # message stays: the text of issue.comment.list/comments/comment/body holds
  #                a character no output format can carry
  # before: detail: U+001B at byte 5
  # now:    detail: U+001B at byte 5; in comment id=10234
  ```

  Reported from a Data Center site where one raw `U+001B` in one comment made
  every comment-reading command against a whole project exit 1. The refusal was
  correct and named a schema path, which is the same string for every comment in
  the thread, so finding the offending record meant bisecting `--limit` across a
  few hundred issues. The identity was on the record the whole time.

  It works one layer in as well: a comment inlined by `issue get
  --with-comments` names the comment and the issue both. Where a kind's records
  carry no `key`, `id`, or `name`, every attribute is named instead, which is
  what an activity event needs, since it is identified by the issue it happened
  on together with what kind of event it was.

- **A streamed collection that fails partway says what it left on stdout.**

  ```console
  $ jr issue comment list ENG-101 > out.tsv
  # remedy: ... 2 rows of this collection reached stdout before it failed: TSV
  # streams, so a row is bytes the moment it is written. What is there is the
  # answer up to the failure and not a complete one.
  ```

  `--format tsv` emits each row as it arrives, which is what makes a long list
  pipeable, so a failure on the fortieth row cannot unwrite the thirty-nine
  before it. The same collection refused for the same reason writes nothing at
  all under `xml`, `json`, and `yaml`, which buffer until the last page lands.
  That split is stated now rather than left to be discovered: closing it would
  mean buffering every format, and a collection that has to be complete before
  it is emitted cannot be piped into anything while it runs.

  It applies to any mid-stream failure, not only a refused value. A transport
  error on page three leaves the same partial feed.

### Output contract

- No kind moved. Every schema version is unchanged from 0.5.0.
- No new error `code`, and none changed meaning. `INVALID_USAGE` and
  `UNKNOWN_COMMAND` gain a `detail` where they had none, and
  `UNRENDERABLE_VALUE`'s `detail` gains the record's identity after the byte
  offset. Both are prose in a field this contract already declared optional and
  already told you not to branch on.
- **"A failing command writes nothing at all to stdout" now has two exceptions
  written down where it had one.** The half-applied mutation was always there.
  The second is the streamed collection above, which is not new behaviour: it is
  behaviour that was true for as long as TSV has streamed and was described
  nowhere. A consumer that treats a zero exit as the condition for reading
  stdout is unaffected by either.

## [0.5.0] - 2026-08-17

`--jql` asks Jira what a raw fragment means before sending it, rather than
passing on an empty answer to a question the server did not understand.

**Nothing changed shape.** No kind moved a schema version, no default column set
gained a field, and no exit code or error `code` changed meaning. One error
`code` is new, `JQL_NOT_UNDERSTOOD`, and a consumer that has never seen it was
never being sent it.

A minor rather than a patch, and the row that decides it is
[refusing an input that used to be accepted](docs/output-contract.md#stability-policy).
A `--jql` fragment naming a field that does not exist used to be sent and
answered with zero rows and exit 0; it now exits 2. Nothing about the output's
shape moves, so a script still parses every document identically, and the
invocation it was built around now refuses. That row is major, and major moves
the minor position while the version starts with a zero.

One of the changes below goes the other way, and it is that row read backwards:
a link on inline code is
[accepted where it used to be refused](docs/output-contract.md#stability-policy),
which is minor. The remaining two move no verdict in either direction. The
whitespace fix was measured across a 2,197-entry corpus and every accept and
refuse is identical to the release before it; what changed is which characters
survive. The retry change is diagnostic output only. Minor cascades to the patch
position and cannot move the minor one while a refusal is doing so, or the two
would be indistinguishable in the only place a consumer looks.

### Changed

- **A raw `--jql` fragment is checked before it is sent.** Cloud's search
  endpoint answers a query it knows is meaningless with HTTP 200 and no rows,
  which is indistinguishable from an honest "nothing matched":

  ```console
  $ jr issue list --jql 'nosuchfield = 1'
  # before: exit 0, complete="true", zero rows
  # now:    exit 2, JQL_NOT_UNDERSTOOD, carrying Jira's own message
  ```

  Everything reached through a typed flag already had a floor: `--field`
  resolves against the catalogue and every user-valued flag goes through user
  resolution. `--jql` had none, and it is what a caller reaches for when a flag
  will not express the question.

  **A warning refuses as firmly as an error.** The warning is where Jira reports
  a value that does not exist for a field, so `assignee = "nobody-xyz"` is valid
  JQL naming nobody, and answering it with an empty result is the same wrong
  answer as a misspelled field. It also makes `--jql` agree with `--assignee`,
  which already refuses a user it cannot resolve.

  Both deployments, one path. Cloud uses its parse endpoint; Data Center uses a
  search bounded to zero rows, which is the closest thing it has. Measured on a
  local Data Center rather than assumed: its search refuses three classes on its
  own and answers the unknown-user class with the same confident empty Cloud
  does.

  The check costs one request, about 0.2s, and only when `--jql` is present. It
  runs before a streaming command has written its header, because a verdict
  arriving later could only be a warning on stderr, which is invisible to an MCP
  caller and would split the contract by format for one input.

  **One consequence worth knowing before you upgrade:** `--max-requests 1` with
  `--jql` now fails, because the check and the search are two requests.

  What it does not close, documented rather than implied shut: on Cloud the
  operand of a `WAS`, `CHANGED TO`, or `CHANGED FROM` predicate is validated by
  neither endpoint, so `status was "NoSuchStatusXYZ"` is still answered empty
  there. Data Center refuses it. That gap is Atlassian's.

### Fixed

- **A link on inline code is accepted, because Jira stores it.** `jr issue get`
  writes a link whose text is inline code, and feeding that back was refused.
  Two of the 247 documents in the corpus are exactly that shape, and they were
  the only ones this tool could write and could not read.

  The rule is that `code` takes no formatting, and a link is not formatting: it
  is where the text points rather than how it looks. A mark nobody has tested
  against `code` is still refused rather than sent and answered with a 400 that
  names neither.

  The error message also names the mark that clashed. It read `emphasis on
  inline code` for every case, which is wrong for `strike` and is how this went
  unnoticed for a day: a link was refused by an error describing a construct the
  document did not contain.

- **The reader keeps the whitespace markdown does not count.** The block parser
  decided structure with Unicode's whitespace set, which includes the vertical
  tab, the form feed, NEL, and the non-breaking space. Markdown's set is a space
  and a tab. Deciding a block with the wider one ate those characters at a line
  edge, with no refusal and no warning:

  ```
  # x<NBSP>          came back as the heading text "x"
  | a<VT> |          came back as the cell "a"
  0\n<NBSP>\n0       read as blank, splitting one paragraph into two
  ```

  Jira keeps the character, which is what decides the direction: a heading and a
  paragraph each ending in U+00A0 went to a real site and came back with the
  U+00A0 intact. A non-breaking space at a line edge is not exotic. It is what a
  paste out of a word processor leaves.

  Measured over a 2,197-entry corpus: the accept and refuse verdicts are
  identical in both directions, and 5 documents build differently. All five are
  Unicode spaces, which is exactly the class this changes and nothing else.

- **`--debug` says why a request was not retried.** The retry policy made two
  decisions and reported neither.

  A POST that got a 5xx is deliberately not replayed, because it may have been
  processed before the failure and retrying it is how one `issue create` becomes
  two issues. That decision left a trace identical to a run where the policy was
  never consulted: one attempt, a 503, and nothing to say the count was on
  purpose. It now says so, on both paths that can end an exchange, a status that
  will not be replayed and a connection that dropped.

  A `Retry-After` is capped at 30 seconds so one command cannot become an
  hour-long hang. The trace now carries what the server asked for beside what
  was waited, and only when the two differ:

  ```
  [http] retry attempt=1 GET … status=429 wait=30s asked=1h0m0s reason="rate limited"
  ```

  Measured afterwards against both deployments: Cloud advertises a one-second
  burst window on every response, so the cap is roughly two orders of magnitude
  from firing there, and a default Data Center sends no rate-limit header at
  all. Raising `--retries` remains the right answer to a Cloud 429.

### Output contract

- No kind moved. Every schema version is unchanged from 0.4.0.
- `JQL_NOT_UNDERSTOOD` is a new error `code`, at exit 2, and the only addition
  to the error table. It is raised by `issue list` and `issue activity`, the two
  commands that take a raw `--jql` and then act on it.

  `jql validate` and `jql explain` also take `--jql` and do **not** raise it.
  Reporting the server's opinion is their whole job, so they answer with
  `valid` and any warnings rather than refusing, and that has not changed.

## [0.4.0] - 2026-08-16

`jr` reads emphasis the way CommonMark does, and refuses markdown it cannot
write back rather than writing something else.

**Nothing changed shape.** No kind moved a schema version, no default column set
gained a field, and no exit code or error `code` changed meaning. Every document
in the 247-entry corpus of bodies Jira Cloud actually stored converts to exactly
the markdown 0.3.3 produced: `internal/adf/testdata/corpus.golden` is unchanged
across this release.

**What did change is that some bodies now refuse.** A minor rather than a patch,
because refusing an input that used to be accepted is major under the stability
policy, and major moves the minor position while the version starts with a zero.
The bodies affected are ones whose document has no markdown spelling at all, and
they used to be written as markdown that reads back as something else. That is
the trade this release makes in one sentence: a refusal you can see, in place of
a body that quietly said something different. `--raw-body` emits the document
untouched and is the way through.

### Fixed

- **Emphasis is CommonMark's delimiter-run algorithm rather than an
  approximation of it.** The scanner it replaces looked for a closing run of
  exactly the length it had opened with, which cannot express a nested span
  ending flush against its parent. `**bold *and italic***` came back as one text
  node with the asterisks still in it: both marks dropped, no refusal, exit 0, on
  markdown anybody would write. The rule of three, the flanking rules, and the
  openers-bottom table are all in now, and about thirty-five cases from the
  specification are a table in the tests.

- **A delimiter is written only where a reader can flank it.** A run against
  punctuation cannot close in front of a word character, so emphasis over a
  struck word wrote `*0~~0~~*0`, whose closing asterisk opens a second span and
  closes nothing. Both asterisks read back as text and the emphasis was gone.
  Where one spelling does not work the writer now tries the others before
  refusing, so documents that used to be refused outright are written.

- **A link title is escaped like every other piece of text.** It escaped the
  backslash and the quote and nothing else, which is every character that can end
  the title early and none of the ones that can end the paragraph early. A title
  spanning lines put a block quote, a heading or a list marker at the start of a
  line, and the paragraph came apart before the link was built. Jira Cloud does
  store a newline in a title, so this is a body the server hands back.

- **A control character inside a span is punctuation, not the end of the text.**
  Emphasis over content beginning or ending with one was refused, because the
  check that classifies it read "no character" and "the character NUL" as the
  same thing, and whitespace is the one class that can neither open nor close.

- **A line start survives the whitespace in front of it.** A vertical tab, a form
  feed or a non-breaking space before a `=` on the line under a paragraph reached
  the reader as a setext heading underline, because the two halves disagreed
  about which characters are whitespace.

- **The mark reaching furthest along a run opens first.** Opening the narrower
  one cut the wider into pieces, and each piece shed the mark from the whitespace
  at its edge, so `*__0__ __0__ __0__*` lost one space of emphasis per
  conversion until there were none left.

### Changed

- **Emphasis with no unambiguous spelling is refused** with `ADF_UNREPRESENTABLE`
  at exit 2, rather than written as something a reader takes differently.
  Emphasis that ends in punctuation and is followed by a word character has no
  spelling in either character at any width, which is a limit of markdown and not
  of this tool.

- **A link title holding a blank line is refused** the same way. Escaping cannot
  reach it: a blank line ends the paragraph, and there is no character to put a
  backslash in front of.

### Performance

- A paragraph of many inline nodes no longer rebuilds the output buffer once per
  span to ask two questions about its last byte. A run of 1600 nodes spent 982MB
  of 1.01GB on that one line and took 393 times as long as one of 50. Output is
  byte-identical.

## [0.3.3] - 2026-08-14

`jr jql validate` stops calling a query clean when Jira said something about it.

**Nothing changed shape, and nothing that worked stops working.** No kind moved
a schema version, no default column set gained a field, no exit code or error
`code` changed meaning, and no input that used to be accepted is refused. A
query that was valid is still valid. What changed is that a warning Jira was
already sending now reaches you.

A patch rather than a minor, and the row that decides it did not exist before
this release, which is the fourth time in four releases that picking the number
found a missing rule. The policy is written around a kind's *shape*, and here the
shape is exactly what did not move: `warning` has been an optional repeated child
of `jql.validate` since v1, published in `jr contract` and in the output
contract. What moved is how often it is filled in. That is now
[a row of its own](docs/output-contract.md#stability-policy), minor, cascading to
the patch position the way every minor does in `0.y.z`.

### Fixed

- **A value that does not exist is reported on Cloud, not only on Data Center.**
  `jr jql validate` asked Cloud's parse endpoint in a mode that withholds this
  class of diagnostic, so a query naming a user who does not exist came back
  valid and silent:

  ```console
  $ jr jql validate --jql 'assignee = "someone-who-left"'
  <query valid="true" method="parse">
    <jql>assignee = "someone-who-left"</jql>
    <warning>The value 'someone-who-left' does not exist for the field 'assignee'.</warning>
  </query>
  ```

  The `<warning>` line is the new one. Data Center reported this all along,
  because it answers this question with a zero-row search and reads the
  `warningMessages` that come back; the two deployments now answer identically.

  Five spellings were affected, all of them naming a person: `assignee`,
  `reporter`, `creator`, `watcher`, and a value inside an `IN` list. Errors were
  never affected, on either deployment.

  **`valid` does not move.** A warning means Jira will run the query, so
  promoting it to `valid="false"` would refuse queries the server answers, in the
  one command whose job is to report the server's opinion rather than hold one.
  If you branch on the attribute alone you will see no change at all; if you want
  to know whether a clause matches nothing because nothing matches it or because
  the value was typed wrong, read the warnings.

  The replacement mode was swept against the old one over 25 queries before the
  change. It returns identical errors on every one, adds the five warnings above,
  and stays clean over twelve queries that legitimately match nothing, including
  an unused label, a text search for a string nothing contains, `IS EMPTY`,
  `currentUser()`, and `startOfWeek()`.

### Output contract

- No kind moved. `jql.validate` stays at **v1**: `warning` was always in its
  schema, and this release fills it in where Cloud used to leave it out.

## [0.3.2] - 2026-08-14

`jr` stops refusing relative periods that Jira accepts.

**Nothing changed shape, and nothing that worked stops working.** No kind moved
a schema version, no default column set gained a field, no exit code or error
`code` changed meaning, and every date form 0.3.1 accepted is still accepted and
still means the same thing. What changed is that four forms which exited 2 now
answer.

A patch rather than a minor because accepting an input that used to be refused
is minor under the stability policy, and the demotion this project uses in
`0.y.z` cascades: a change the policy calls minor moves the patch position. That
policy row did not exist before this release, which is the third time in three
releases that picking the number found a missing rule.

### Added

- **The relative periods Jira accepts on a date field.** Its units are
  case-insensitive for every unit and it takes a compound period, and `jr` took
  neither. All four of these used to be `INVALID_DATE` at exit 2, and all four
  are answered by Cloud and by Data Center 10.4:

  ```console
  $ jr issue list --updated-after -7D
  $ jr issue list --updated-after -2H
  $ jr issue list --updated-after -1W
  $ jr issue list --updated-after "-4w 2d"
  ```

  A compound carries its sign once, on the front, and its components sum, so
  `-1w 7d` selects exactly what `-14d` selects. It resolves in this process as
  well as at the server, which means `jr issue activity --since "-4w 2d"` bounds
  the events and not only the search.

- **`y` in a date function's duration argument.** `--updated-after 'endOfDay(-1y)'`
  was refused here and accepted by both deployments.

### Fixed

- **A date function's argument is a different grammar, and was being checked
  against the wrong one.** A period on a date field and a duration argument to a
  date function disagree about case, about which units exist, and about `M`:

  |          | `--updated-after -1M`  | `--updated-after 'endOfDay(-1M)'` |
  | -------- | ---------------------- | --------------------------------- |
  | units    | `m` `h` `d` `w` `M`    | `y` `M` `w` `d` `h` `m`           |
  | case     | insensitive            | **sensitive**                     |
  | `M`      | **minutes**            | **months**                        |
  | compound | accepted               | refused                           |

  One pattern was validating both, which is what refused `endOfDay(-1y)` above.
  There are two now, each generated from the table of units that gives those
  characters their meaning, so a unit cannot be accepted by a pattern and unknown
  to the code that reads it. `docs/output-contract.md` carries the comparison.

  **`--updated-after -1M` is still one minute**, and `endOfDay(-1M)` is still one
  month. Both were already true; neither is a change.

- **A relative offset too large for a `time.Duration` is refused rather than
  wrapped.** `-1000000d` is a legal query and 2739 years, and multiplying it into
  an `int64` of nanoseconds wrapped to a negative, so a bound written as the past
  named an instant in the future. Only `issue activity --since` resolves an
  offset locally, so only it could be affected.

### Output contract

- **Nothing moved.** `jr contract` reports the same versions 0.3.1 did for every
  kind.
- `docs/output-contract.md` gains the two-grammar comparison, the compound
  period's arithmetic, and a stability policy row for **accepting an input that
  used to be refused**: minor, because every invocation a script already makes
  still runs and still means the same thing.

## [0.3.1] - 2026-08-14

A document now names the Jira it came from.

**Nothing changed shape.** No kind moved a schema version, no default column set
gained a field, no exit code or error `code` changed meaning, and no input that
worked in 0.3.0 stops working. A script written against 0.3.0 parses 0.3.1
identically and behaves identically.

A patch rather than a minor because an added optional attribute is minor under
the stability policy, and the demotion this project uses in `0.y.z` cascades: a
change the policy calls minor moves the patch position.

### Added

- **`site` on the envelope**, naming the instance an answer came from. It is the
  base URL the request was actually sent to, including any context path, and not
  the one configured; the two differ under a context path, and differing is the
  case worth reporting.

  ```xml
  <result kind="issue.list" v="7" site="https://acme.atlassian.net">
  ```

  ```json
  { "kind": "issue.list", "v": 7, "site": "https://acme.atlassian.net", ... }
  ```

  **Absent, not empty**, on a command that reached no Jira. `jr version` and
  `jr context list` name no instance rather than an empty one.

  It exists because two answers from two Jiras were byte-identical once both were
  on disk. The case that prompted it was a command run against the wrong instance
  returning a well-formed, `complete="true"`, exit-0 document about it, with
  nothing anywhere in the output to say so. Nothing had misbehaved; the answer
  simply did not say what it was an answer about.

  **TSV carries none**, because TSV has no envelope. That is the same limit
  truncation has in that format, where `complete="false"` becomes a structured
  stderr warning plus exit 3. A column was considered and rejected: it would
  change a default column set, which is breaking, and repeat one value on every
  row. A caller who needs provenance in a pipeline asks for `--format json`.

### Output contract

- **Nothing moved.** `jr contract` reports the same versions 0.3.0 did for every
  kind. The per-kind shapes describe the payload, and `site` is on the envelope
  every kind shares, so `make golden` rewrote no shape file.
- The envelope section of `docs/output-contract.md` documents `site`, what it is
  precisely, and why TSV does not carry it.

## [0.3.0] - 2026-08-14

Three date defects, all of them found in one transcript of somebody using 0.2.1
to ask what they had worked on that week. They got the answer, and they got it
by routing around the tool twice.

**Nothing changed shape.** No kind moved a schema version, no default column set
gained a field, and no exit code changed meaning, so a script written against
0.2.1 parses 0.3.0 identically.

**It is still a minor-position bump**, because three forms that used to be
accepted are now refused, and one refusal moved from Jira to here and changed
the `code` it carries. A script parses every document the same way and may stop
working all the same. The stability policy had no row for that and now has two.

### Fixed

- **`issue activity --since` bounds the events, not only the search.**
  `--since "2026-08-10 00:00"` returned events from before the bound, at exit 0,
  `complete="true"`, with nothing on stderr. `--since` does two jobs: it goes to
  the server as `updated >=`, which bounds the *issues*, and it is resolved here
  into the instant each *event* is compared against. An issue updated yesterday
  holds comments from years ago, so a bound that reaches only the first answers a
  question about issues while claiming to answer one about events.

  The two halves disagreed about what a date is. Four of the seven forms
  `--since` accepted resolved to "no bound at all". They are one enumeration now,
  read by the query builder and the event filter alike.

- **An absolute `--since` is read in the Jira account's timezone.** It was read
  in UTC, so even the two forms that did work were wrong by the account's
  offset: five hours of over-reporting on `America/Chicago`, and nine hours of
  silently dropped events on `Asia/Tokyo`. This costs one `GET /myself`, and only
  for an absolute date; a relative offset names an instant and still costs
  nothing.

- **`M` is minutes, not months.** `relativeOffset` read it as thirty days. Jira's
  period units are case-insensitive, so `M` and `m` are one unit and this was out
  by a factor of 43,200: `--updated-after -1M` asked the server for the last
  minute and told the local filter it meant the last month. Measured against both
  deployments, where `-60M`, `-60m` and `-1h` return the same rows and `-43200M`
  returns what `-30d` returns.

  **This changes no query.** The string was always sent verbatim and Jira always
  read it as minutes; what was wrong was what `jr` believed it meant, which only
  `issue activity` acted on.

- **`--worklog-after` and `--worklog-before` refuse a time of day on Data
  Center**, where Jira refuses it, instead of spending a request to be told. They
  still accept one on Cloud, where Jira accepts it. The rule is the field and the
  deployment together — `updated` takes a minute on both — so a blanket refusal
  would have invented a limit half the installed base does not have.

### Changed

- **A date function on `issue activity --since` is refused** with
  `UNBOUNDABLE_DATE`, rather than bounding the issues and comparing the events
  against nothing. Computing `startOfWeek()` here means choosing the day a week
  starts on, and that choice is Jira's. Use an absolute date or a relative
  offset; every other date flag still passes a function straight through.

- **The zone database is compiled in.** `time.LoadLocation` otherwise reads a
  host copy that a Windows binary and a scratch container do not have. About
  450 KB, against roughly 4 MB of headroom under the reader binary's size budget.

### Output contract

- **Nothing moved.** `jr contract` reports the same versions 0.2.1 did for every
  kind.
- Three new error codes, all exit 2: `UNBOUNDABLE_DATE`,
  `NO_ACCOUNT_TIMEZONE`, and `UNKNOWN_ACCOUNT_TIMEZONE`. The last two are a site
  that did not report the account's zone, or reported one no database has; both
  deployments send one, so neither is expected in practice.
- **`INVALID_DATE` now fires where `BAD_REQUEST` did**, for a worklog date
  carrying a time of day on Data Center. Same exit, different `code`, because the
  refusal happens here now instead of at the far end.
- The stability policy gained the two rules this release needed and did not have.
  **Refusing an input that used to be accepted is major**, and so is **moving a
  refusal earlier so the same input carries a different `code`**. Neither moves a
  kind's shape, which is what the rest of the policy is written around, and both
  break a caller's working command. Fixing a wrong answer does not spare the
  version: the caller has to change what they send either way, and the version
  number is the only place they find that out before it happens.

## [0.2.1] - 2026-08-13

One new check and one thing removed. **Nothing changed shape**: no kind moved a
schema version, no default column set gained a field, and no exit code or error
`code` changed meaning, so a script written against 0.2.0 parses 0.2.1
identically.

A patch rather than a minor because the demotion this project uses in `0.y.z`
cascades. A breaking change moves the minor position, so a feature that breaks
nothing cannot also move it. `docs/output-contract.md` now says that; it had
said only the first half, and this is the first release that had to choose.

### Added

- **`issue list` says so when a label filter names a label nothing carries.**
  `--label retyr` returned a header, no rows, `complete="true"`, and exit 0, and
  so did `--label retry` on a day nothing carried it: a typo and a fact were
  indistinguishable. A label no issue on the site carries now produces the
  warning `UNKNOWN_LABEL` on stderr. **The query still runs and still exits 0**,
  because asking about a label nobody uses is a legal question with a correct
  answer, and stdout is byte-identical to what 0.2.0 emitted. `--not-label` is
  checked too, where an unknown value widens the result set instead of emptying
  it.

  It costs one request per distinct label, and one more only when it is about to
  warn. Those count against `--max-requests` like any other. Nothing is cached,
  because a label exists exactly as long as an issue carries it.

  It stays quiet rather than guessing where it cannot tell: a site that reports
  no labels at all, a result set filled to the server's cap, any failed request,
  and an MCP tool call, which discards stderr and so does not spend the requests
  either. Silence is never a claim that a label will match, because the check
  is site-wide and a query may be scoped to one project.

### Removed

- **The `tui`, `browser`, and `clipboard` build tags.** They came from the
  spec's tag table, written before any code was, and no build ever carried a
  feature behind them. `jr version` prints a shorter tag list as a result: the
  full profile now reports `tags=prompt,render,mcp,write,admin`. No command,
  flag, or output changed, because there was nothing behind them to remove.

### Output contract

- **Nothing moved.** `jr contract` reports the same versions 0.2.0 did for every
  kind.
- The stability policy gained two rules it needed and did not have. **Adding a
  warning `code` is minor and bumps no kind version**, because a warning is a
  separate document on stderr and a command that gains one emits the same result
  it did before; changing what an existing warning code means is major, for the
  reason an error code is. And **the pre-1.0 demotion cascades**, so a minor
  change moves the patch position.
- The warnings this tool emits are now documented as one set, namely
  `RESULT_TRUNCATED`, `POSSIBLE_DUPLICATE`, and `UNKNOWN_LABEL`, rather than
  each being described where it happens to arise.

### Documentation

- **`jr auth token --help` documented a pipeline that cannot work.** Its example
  was `curl -H "Authorization: $(jr auth token)"`, and the value is one field of
  a record, so curl received an XML document and failed with an argument error
  that reads like a curl problem. The help now shows the form that works, and a
  test runs it.
- **The `jr version` example in `docs/getting-started.md` named 0.1.0** at
  0.2.0, and carried a tag set three tags out of date. It shows the untagged
  form a clone prints instead, which cannot go stale, and two gates now hold it
  there: one refusing a release string in any hand-written document, and the
  existing worked-version-banner check, which had been reading four files and
  not that one.

## [0.2.0] - 2026-08-13

One breaking change, and it is a small one with a wide blast radius: an
attribute that was always present may now be absent. **A consumer that reads
`total` on a comment container has to handle it not being there.** Nothing else
in the output moved.

A minor rather than a major because this project is in `0.y.z`, where semver
puts the public API outside its stability guarantee. Tagging 1.0.0 would be a
claim about how stable this tool intends to be from then on, which is a decision
to make on its own rather than as a side effect of one change. `docs/output-contract.md`
now says so, because it did not.

### Output contract

- **`total` is optional on the `comments` container.** `issue.list` v6 → v7 and
  `issue.get` v8 → v9. It is written only when the server reported a count, and
  its absence means this tool does not know how long the thread is. **An absent
  `total` always comes with `complete="false"`** and exit 3, exactly as a thread
  known to be clipped does, so a consumer already branching on `complete` needs
  no new branch. One reading it as an integer does: the attribute may not be
  there, and a missing one is not `0`. In TSV the `comments-total` cell is empty
  rather than zero.
- No other kind moved. `jr contract` reports the same versions 0.1.1 did for
  everything else.

### Fixed

- **An embedded thread reported a clipped result as complete.** `total` was
  required on the container and built from an integer that decoded to zero when
  the server sent no count, so `count >= total` held for every thread and one
  holding two comments of an unknown number was published as `total="0"
  complete="true"` at exit 0. Neither path that fills that container can page to
  settle it: `issue get --with-comments` fetches one bounded page by design, and
  `issue list --with-comments` receives the thread as a projection inside a
  search response. A required attribute left no way to say "unknown", which is
  why the fix is a shape change rather than a better default.
- **0.1.1 said this was already fixed for three paths and had fixed one.** Its
  entry named `issue get --with-comments`, the projections behind `issue list
  --with-comments`, and the worklog top-up in `issue activity`. Only the first
  was true: the other two decided completeness in a different function, on an
  integer nobody had converted, and shipped unchanged. The claim is corrected
  here rather than quietly superseded.
- **`issue activity` built its feed from worklogs it never refetched.** The
  command tops up any issue whose worklog projection was clipped, because both
  deployments inline the oldest twenty and a feed about recent work wants the
  newest. Deciding whether to top up read the same absent count as zero,
  concluded the projection was whole, and made no request, so the feed silently
  omitted recent entries and called itself complete. This half had no attribute
  to get wrong, which is why it outlived the release that claimed it.

### Documentation

- The stability policy gained the rule this release needed and did not have:
  **making a required element or attribute optional is major.** It reads like
  "adding a new optional element or attribute", which is minor, and is its
  opposite: an addition is something no existing consumer looks for, and this is
  something an existing consumer already reads.
- It also says what major means before 1.0.0, which nothing did. The document
  opened with "breaking it requires a major bump" while the project sat at
  0.1.1, so read literally it demanded 1.0.0 for any breaking change.
- `docs/releasing.md` gained a "Which number to bump" section pointing at that
  policy. It described the shape of a version and what to do about a wrong one,
  and never said how to choose the next.

## [0.1.1] - 2026-08-13

A code sweep of every package, and seven changes out of it. Six are places
where this tool said something that was not so; the seventh is the fuzzer that
should have been guarding the escaping rules all along.

Nothing changed shape. No kind moved a schema version, no default column set
gained a field, and no exit code or error `code` changed meaning, so a script
written against 0.1.0 parses 0.1.1 identically. What changes is that three
conditions which used to report success now report the failure they always
were.

### Fixed

- **A paged sub-resource reported a clipped result as complete** when the
  server sent no `total`. It decoded to zero, and the first non-empty page
  satisfied the loop's `startAt >= total`, so `jr issue comment list` on a
  three-comment thread emitted two rows, `complete="true"`, and exit 0. The
  same arithmetic governed `issue worklog list` and `issue history`. An absent
  count is not a count of nothing: the listing keeps asking, and the empty page
  it gets is the answer.
- **The same absent `total` decided completeness** for `issue get
  --with-comments`, for the projections behind `issue list --with-comments`,
  and for the worklog top-up in `issue activity`. None of those can page to
  resolve it, so an unknown thread length is now `complete="false"` and exit 3
  rather than a claim.
- **A buffered response larger than 64 MiB was truncated silently.** The read
  stopped at the cap and returned no error, so the caller was handed part of an
  answer presented as the whole of one. In practice it surfaced as `Jira
  returned a search result this tool cannot read`, blaming the server for
  something this client did. It is refused now, and the recorder refuses rather
  than writing a cassette that lost its tail.
- **Two differently named elements in one page were emitted as TSV and refused
  as XML.** The check compared against counters the same function advanced
  afterwards, so a whole batch went unexamined and the same document was
  accepted or rejected by `--format`.
- **A refused collection still emitted a closing document**: a bare TSV header,
  or an envelope reading `count="0" complete="true"` for a result that had just
  been rejected. No command reached it, because the CLI returns the error
  first, but a refusal now latches in the stream rather than depending on every
  caller remembering to.
- **The progress line counted "issues" whatever it was counting**, so `jr
  project list` reported "12 issues" on a terminal, and nine listings reported
  a ratio of `n / n` at the moment `--limit` had cut the result short and exit
  3 was about to say otherwise. Both are stderr on a terminal only, and neither
  is visible to a script.

### Output contract

- **`RESPONSE_TOO_LARGE` is new.** Exit 1, not retryable: a response too large
  once is too large again, so advertising a retry would spend a caller's budget
  on a certainty. It replaces a decode failure blamed on Jira, and it fires
  only where this tool previously truncated in silence.
- No kind moved. `jr contract` reports the same schema versions 0.1.0 did.

### Internal

- The output contract's own escapers have fuzz targets: the TSV cell round
  trip; its composition with `JoinList`, which is the rule that keeps a status
  named `Ready, Set` from becoming two statuses; and the refusal of anything
  XML 1.0 cannot carry, held to a definition written independently of the one
  it guards. 20 targets to 23.
- `internal/adf`'s recursion is bounded by `encoding/json` and now has a test
  saying so, because it is a bound this package depends on and does not own.

## [0.1.0] - 2026-08-13

First release, and the first build anybody can pin.

Everything to date is collapsed into this one entry rather than enumerated.
Nothing below was ever published, so no consumer pinned any of it, and the
kinds that moved through eight schema versions in a private tree moved with
nobody downstream. What a first-time reader needs is what the tool does, which
is the README, not how it got here.

From here the sections mean what they say: a change listed under **Output
contract** is a change somebody's script can see.

The entries below are the last of the private tree, kept because they are
recent enough to be worth reading.

### Added

- `jr issue history` — who changed what on an issue, and when.
- `jr issue activity` — comments, transitions, field changes, and worklogs
  merged into one time-ordered feed.
- `jr issue list --with-comments` — every row's comment thread, in the request
  the page already cost.
- An interactive token prompt on `jr auth login` in builds carrying the
  `prompt` tag, so logging in no longer requires a shell pipeline.

### Changed

- The MCP server no longer publishes the commands that reconfigure it or reveal
  its credential: `auth_login`, `auth_logout`, `auth_token`, and the four
  `context` writers are off the wire and refused by name.

### Output contract

- `issue.list` v5 → v6, and `issue.get` v7 → v8. The comment container moved
  onto the shape both kinds share, and gained `total` beside `count` plus an
  optional `start-at`. A consumer reading `complete` on that container should
  now also read `total`, and on Cloud `start-at`, or it will treat the newest
  twenty comments as the whole thread.
- `issue.activity` v1 and `issue.history` v1 are new.

[unreleased]: https://github.com/kmoneil/jr/compare/v0.27.4...main
[0.27.4]: https://github.com/kmoneil/jr/releases/tag/v0.27.4
[0.27.3]: https://github.com/kmoneil/jr/releases/tag/v0.27.3
[0.27.2]: https://github.com/kmoneil/jr/releases/tag/v0.27.2
[0.27.1]: https://github.com/kmoneil/jr/releases/tag/v0.27.1
[0.27.0]: https://github.com/kmoneil/jr/releases/tag/v0.27.0
[0.26.0]: https://github.com/kmoneil/jr/releases/tag/v0.26.0
[0.25.1]: https://github.com/kmoneil/jr/releases/tag/v0.25.1
[0.25.0]: https://github.com/kmoneil/jr/releases/tag/v0.25.0
[0.24.2]: https://github.com/kmoneil/jr/releases/tag/v0.24.2
[0.24.1]: https://github.com/kmoneil/jr/releases/tag/v0.24.1
[0.24.0]: https://github.com/kmoneil/jr/releases/tag/v0.24.0
[0.23.1]: https://github.com/kmoneil/jr/releases/tag/v0.23.1
[0.23.0]: https://github.com/kmoneil/jr/releases/tag/v0.23.0
[0.22.2]: https://github.com/kmoneil/jr/releases/tag/v0.22.2
[0.22.1]: https://github.com/kmoneil/jr/releases/tag/v0.22.1
[0.22.0]: https://github.com/kmoneil/jr/releases/tag/v0.22.0
[0.21.0]: https://github.com/kmoneil/jr/releases/tag/v0.21.0
[0.20.4]: https://github.com/kmoneil/jr/releases/tag/v0.20.4
[0.20.3]: https://github.com/kmoneil/jr/releases/tag/v0.20.3
[0.20.2]: https://github.com/kmoneil/jr/releases/tag/v0.20.2
[0.20.1]: https://github.com/kmoneil/jr/releases/tag/v0.20.1
[0.20.0]: https://github.com/kmoneil/jr/releases/tag/v0.20.0
[0.19.8]: https://github.com/kmoneil/jr/releases/tag/v0.19.8
[0.19.7]: https://github.com/kmoneil/jr/releases/tag/v0.19.7
[0.19.6]: https://github.com/kmoneil/jr/releases/tag/v0.19.6
[0.19.5]: https://github.com/kmoneil/jr/releases/tag/v0.19.5
[0.19.4]: https://github.com/kmoneil/jr/releases/tag/v0.19.4
[0.19.3]: https://github.com/kmoneil/jr/releases/tag/v0.19.3
[0.19.2]: https://github.com/kmoneil/jr/releases/tag/v0.19.2
[0.19.1]: https://github.com/kmoneil/jr/releases/tag/v0.19.1
[0.19.0]: https://github.com/kmoneil/jr/releases/tag/v0.19.0
[0.18.0]: https://github.com/kmoneil/jr/releases/tag/v0.18.0
[0.17.3]: https://github.com/kmoneil/jr/releases/tag/v0.17.3
[0.17.2]: https://github.com/kmoneil/jr/releases/tag/v0.17.2
[0.17.1]: https://github.com/kmoneil/jr/releases/tag/v0.17.1
[0.17.0]: https://github.com/kmoneil/jr/releases/tag/v0.17.0
[0.16.0]: https://github.com/kmoneil/jr/releases/tag/v0.16.0
[0.15.0]: https://github.com/kmoneil/jr/releases/tag/v0.15.0
[0.14.0]: https://github.com/kmoneil/jr/releases/tag/v0.14.0
[0.13.4]: https://github.com/kmoneil/jr/releases/tag/v0.13.4
[0.13.3]: https://github.com/kmoneil/jr/releases/tag/v0.13.3
[0.13.2]: https://github.com/kmoneil/jr/releases/tag/v0.13.2
[0.13.1]: https://github.com/kmoneil/jr/releases/tag/v0.13.1
[0.13.0]: https://github.com/kmoneil/jr/releases/tag/v0.13.0
[0.12.0]: https://github.com/kmoneil/jr/releases/tag/v0.12.0
[0.11.0]: https://github.com/kmoneil/jr/releases/tag/v0.11.0
[0.10.2]: https://github.com/kmoneil/jr/releases/tag/v0.10.2
[0.10.1]: https://github.com/kmoneil/jr/releases/tag/v0.10.1
[0.10.0]: https://github.com/kmoneil/jr/releases/tag/v0.10.0
[0.9.2]: https://github.com/kmoneil/jr/releases/tag/v0.9.2
[0.9.1]: https://github.com/kmoneil/jr/releases/tag/v0.9.1
[0.9.0]: https://github.com/kmoneil/jr/releases/tag/v0.9.0
[0.8.0]: https://github.com/kmoneil/jr/releases/tag/v0.8.0
[0.7.1]: https://github.com/kmoneil/jr/releases/tag/v0.7.1
[0.7.0]: https://github.com/kmoneil/jr/releases/tag/v0.7.0
[0.6.0]: https://github.com/kmoneil/jr/releases/tag/v0.6.0
[0.5.0]: https://github.com/kmoneil/jr/releases/tag/v0.5.0
[0.4.0]: https://github.com/kmoneil/jr/releases/tag/v0.4.0
[0.3.3]: https://github.com/kmoneil/jr/releases/tag/v0.3.3
[0.3.2]: https://github.com/kmoneil/jr/releases/tag/v0.3.2
[0.3.1]: https://github.com/kmoneil/jr/releases/tag/v0.3.1
[0.3.0]: https://github.com/kmoneil/jr/releases/tag/v0.3.0
[0.2.1]: https://github.com/kmoneil/jr/releases/tag/v0.2.1
[0.2.0]: https://github.com/kmoneil/jr/releases/tag/v0.2.0
[0.1.1]: https://github.com/kmoneil/jr/releases/tag/v0.1.1
[0.1.0]: https://github.com/kmoneil/jr/releases/tag/v0.1.0
[tap]: https://github.com/kmoneil/homebrew-tap
