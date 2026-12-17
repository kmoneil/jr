# Invariants

These are the rules `jr` cannot break without breaking a test. Each one states
what must be true, why it exists, and names the test that enforces it.

The naming is the point. An invariant that no test names is a rule enforced by
whoever remembers it, and this project has now watched that fail twice: once
where `--order` was declared, bound, documented, and dropped by a branch that
only read `--sort`, and once where `--reporter` skipped the user resolution
every other filter did. Both passed every gate, because every gate read a
declaration rather than running the thing.

So `internal/lint/invariants_test.go` reads this document and requires every
invariant below to name a test function that exists in the tree. An invariant
with nothing behind it goes in that test's `unenforced` ledger with the reason,
and the ledger only shrinks: an entry naming an invariant that has since grown a
test fails, so paying the debt forces the ledger to be updated rather than
leaving a row that reads as outstanding forever.

Breaking one should fail `make test`. If you find a way to break one that tests
do not catch, add the test in the same change and cite it here.

## Output and the contract

- **The output shape is a public API.** Golden files in
  `internal/render/testdata/` and `internal/cli/testdata/` are the contract. A
  diff in a golden file requires a schema version bump for that kind in the same
  commit, which `make golden` enforces rather than asking you to remember: it
  refuses to overwrite `testdata/kinds/<kind>.v<N>.xml` with a different shape.
  Regenerate with `make golden`, never by hand.
  **Enforced by:** `TestEveryKindHasAShapeGolden`, `TestGoldenOutput`.
- **Every build's output is goldened, not one reference build's.** A kind's
  shape is pinned once per version under `internal/cli/testdata/kinds/`; what
  differs between profiles, the command surface, the tag list, and the kinds a
  build emits, is recorded once per profile under
  `internal/cli/testdata/<profile>/`. A golden assertion that skips is an
  assertion that ran nothing.
  **Enforced by:** `TestEveryShippedProfileHasAGoldenSet`,
  `TestEveryKindEveryProfileEmitsHasAShapeGolden`.
- **`complete="false"` or exit 3.** A truncated result set is never reported as
  complete, in any format. TSV has no envelope, so truncation there is a
  structured stderr warning plus exit 3.
  **Enforced by:** `TestOnlyOnePlaceDecidesWhetherAResultIsComplete`,
  `TestStreamedTruncationStillExitsPartial`.
- **A feed issues no cursor for an answer that was not whole.** `issue changes`
  reports a window and hands back the boundary the next poll starts from, so a
  cursor issued after a run cut short by `--limit`, by the request budget, or by
  a changelog the server would not send in full would move the next poll past
  changes this one never reported. Truncation is already visible three ways; this
  is the fourth thing it has to do, and it is the one that would lose data rather
  than merely understate it.
  **Enforced by:** `TestTheFeedIssuesNoCursorWhenItWasCutShort`,
  `TestTheFeedIssuesNoCursorWhenTheChangelogWasClipped`.
- **A Cloud feed reports a change its search was late with, once.** Cloud's
  search returns an edit seconds after it is written, so a window can be read
  before a change inside it is searchable, and a cursor past that window never
  asks for it again (issue 322). Each Cloud poll reads `FeedLookback` before its
  window again and reports the saves there whose ids its cursor does not carry.
  The bound is stated, not closed: a change later than the lookback is missed.
  **Enforced by:** `TestACloudFeedReportsASaveTheSearchWasLateWith`,
  `TestALateSaveIsAdmittedOnceAndOnlyInsideTheLookback`.
- **Exit codes never change meaning.** New conditions get new codes. The table
  is frozen in `internal/exitcode/`.
  **Enforced by:** `TestCodesAreFrozen`.
- **A diagnostic exits on whether it ran, never on what it found.** `jr doctor`
  reports eight checks and exits 0 whenever all of them were reached, however
  many failed. Making a finding non-zero would collapse "the diagnostic ran" and
  "this configuration is healthy" into one signal, which is the distinction the
  command exists to draw, and it would suppress the document that carries the
  verdicts. Every check is present in every run for the same reason: a
  diagnostic that printed only problems could not be told apart from one whose
  checks never ran.
  **Enforced by:** `TestDoctorAlwaysExitsZeroAndReportsEveryCheck`.
- **stdout is data only.** Never a spinner, a warning, or a progress line. A
  failing command writes nothing at all to stdout, and there are exactly two
  exceptions, both where the alternative is a caller misled about something that
  already happened. A half-applied mutation writes its result document and then
  exits non-zero, because "nothing happened" is the dangerous assumption to leave
  somebody with. A streamed TSV collection that fails after its first row keeps
  the rows it had already written, because TSV puts a row on the wire the moment
  it arrives and no failure can unwrite it; the error on stderr says how many are
  out there. Both are named in `docs/output-contract.md`. The second is a split
  along `--format`, because the same collection refused for the same reason
  writes nothing at all under XML, JSON, and YAML, and it is stated rather than
  closed: closing it means buffering every format, which is what streaming exists
  not to do. "After its first row" is exact: the TSV header goes out with the
  first row and not with the first page, so a command that read an empty page
  and then refused the answer has written nothing.
  **Enforced by:** `TestErrorsGoToStderrAndLeaveStdoutClean`,
  `TestStdoutOwnersEmitNothingElse`,
  `TestAStreamedFailureLeavesTheRowsItAlreadyWroteAndSaysSo`,
  `TestAFailureBeforeTheFirstRowStillWritesNothing`,
  `TestAFailureAfterAnEmptyPageStillWritesNothing`,
  `TestABatchOfNothingWritesNothing`,
  `TestAHalfAppliedWriteReachesStdoutAndStillFails`,
  `TestAnOrdinaryFailureStillWritesNothingToStdout`.
- **A refusal of a name the caller typed names the near misses, from one rule.**
  A mistyped field, flag, verb, and command name are the same mistake, and this
  tool had three different ideas of "close" plus one refusal that offered
  nothing: edit distance for a field, substring for a command name, cobra's
  suggester for a subcommand, and silence for a flag. `internal/nearest` is the
  rule now, the candidates go in `detail` beside the remedy rather than
  replacing it, and a refusal with nothing close says nothing rather than
  guessing.
  **Enforced by:** `TestARefusalOfANameTheCallerTypedNamesTheNearMisses`,
  `TestARefusalSaysNothingRatherThanGuessing`,
  `TestSuggestionsComeFromThisCommandsOwnFlags`.
- **A refusal names the record it refused.** A validation path is built from
  element names, so it is the same string for every row in a collection: without
  this a caller is told which field was refused and has to bisect `--limit` to
  find which of a few hundred records holds it. The identity goes in the error's
  `detail`, from the item's `key`, `id`, or `name`, and from every attribute it
  carries where a kind has none of those.
  **Enforced by:** `TestARefusalNamesTheRecordItRefused`,
  `TestAnIdentityNoFormatCanCarryIsNotCopiedIntoTheError`,
  `TestEveryCollectionKindCanNameItsRows`.
- **Collections stream in TSV and buffer in everything else.** A streamed result
  is byte-identical to a buffered one. A command writes rows to a
  `render.Stream` and never branches on format. Declare `CollectionName` and
  `Columns` on the command, because the header goes out before the first page
  arrives.
  **Enforced by:** `TestStreamedTSVIsByteIdenticalToBuffered`,
  `TestStructuredFormatsMatchBuffered`.
- **Progress only when stderr is a terminal.** On a pipe, nothing. That is what
  keeps "stderr is always structured" true while still telling a human that a
  hundred-request run is moving.
  **Enforced by:** `TestProgressIsSilentOnAPipe`.
- **A command that owns stdout emits no result document.** `OwnsStdout` marks a
  protocol server; rendering a document alongside its stream puts a frame on the
  wire the peer cannot parse.
  **Enforced by:** `TestStdoutOwnerEmitsNoDocument`,
  `TestACommandThatOwnsStdoutIsNotATool`.
- **A data column never carries an escape sequence.** `--url` emits a bare URL
  and not an OSC 8 terminal hyperlink, because stdout is data only and `cut -f6`
  has to yield something a browser can open. Terminals linkify a bare URL
  anyway, so the clickable string and the parseable string are the same string.
  **Enforced by:** `TestTheURLColumnIsABareURL`.
- **Every error code in `docs/output-contract.md` produces the exit documented
  beside it, and only that one.** A code with two exits gets split, because
  `retryable` on a refusal advertises a retry that cannot work.
  **Enforced by:** `TestTheDocumentedErrorCodesAreTheOnesTheBinaryProduces`.
- **Every schema version printed in the docs is the one the binary emits.** A
  document whose first instruction is "branch on `v`" cannot print a `v` no
  build ever emitted.
  **Enforced by:** `TestTheDocumentedSchemaVersionsAreCurrent`.
- **The profile counts and the "Gates today" column in `docs/build-profiles.md`
  are asserted.** A number in a document that nothing checks is a number that
  was true once.
  **Enforced by:** `TestTheProfileTableMatchesTheBinaries`,
  `TestTheGatesTodayColumnMatchesTheBinaries`.
- **Every command and flag in a worked example is one the build has.** The
  generated documents are regenerated and compared; the hand-written on-ramp is
  1,890 lines of commands somebody will paste, and `CLAUDE.md` asked for it to
  be grepped by hand on every change that alters what an invocation does. That
  is a rule with a half-life, and it had expired: the README illustrated date
  validation with `--created 2020-13-45`, which is not a flag. The real ones are
  `--created-after` and `--created-before`, so the line a reader pastes answers
  `unknown flag: --created` rather than the `month 13 is out of range` the
  sentence beside it promises. It demonstrated the opposite of its own point.
  Flags in prose are checked as a union across every command, because a flag
  named in prose often belongs to a different command than the example beside
  it. A `jr` invocation in a fenced block is unambiguous about its command, so
  its flags are held to that command's own set and the global ones: the union
  alone passed issue 122, the skill telling an agent to resume `issue activity`
  with `--page-token`, which only `issue list` has. A command is checked where
  it is invoked. Another tool's flag, and one of this tool's deliberate
  absences, go in `notAJrFlag` with the reason.
  **Enforced by:** `TestEveryFlagInAWorkedExampleExists`,
  `TestEveryFlagInAPastedInvocationIsItsCommands`,
  `TestEveryCommandInAWorkedExampleExists`.
- **Every example a command publishes parses as that command.** An example is
  the one piece of documentation the binary prints itself, and `make docs`
  copies it into docs/commands.md. Each is run with `--describe`, which
  resolves the path and parses every flag without running anything, and the
  document it prints has to name the command that published the example. It
  used `--help` until 2026-10-01, and cobra answers a path it cannot resolve
  with the nearest parent's help at exit 0, so a mistyped subcommand passed.
  **Enforced by:** `TestEveryExampleParses`, `TestTheExampleSweepCanFail`.
- **Every pair of mode flags on a command has been decided.** A mode flag
  changes what a command does rather than what it acts on (`--dry-run`,
  `--plan-out`, `--apply`, `--if-unchanged`, `--idempotency-key`, `--yes`,
  `--raw-field`, ...), and the failure two of them invite is one silently
  overruling the other: `--apply` beside `--dry-run` applied the plan. Each
  pair is refused, which the sweep runs and checks against each flag alone;
  asserted by a named test that has to exist; or open on a card, in a ledger
  whose ceiling only falls. A new mode flag, or a command with two, fails until
  somebody decides each pair.
  **Enforced by:** `TestEveryModePairIsDecided`, `TestTheModePairSweepCanFail`.
- **`--if-unchanged` is compared in every mode that takes it.** A single write,
  a `--dry-run` and a `--plan-out` all read the issue and refuse a stale token
  with `STALE_WRITE` before anything is sent or written. The preview and the
  plan accepted the token and never compared it until 2026-10-01, so a preview
  said "would send" for a write the run refused, and a plan was built over a
  change the caller never saw. A plan's token may name any issue the plan holds.
  **Enforced by:** `TestADryRunComparesTheBaseline`,
  `TestAPlanComparesTheCallersBaseline`.
- **The guard and the read-back come as a pair.** A write that takes
  `--if-unchanged` takes `--precondition`, and the reverse. Without the second,
  a chain of guarded writes to one issue costs an `issue get` between every two
  (issue 266). Without the first, the chain is unguarded at its first step: the
  token read after that write includes whatever changed between the caller's
  read and the write, and the next guarded write is checked against a version
  nobody looked at (issue 270, where an upload had neither).
  **Enforced by:** `TestEveryGuardedVerbCanReadBack`,
  `TestEveryReadBackIsGuarded`.
- **Paging is invisible.** Every paginated command answers with the same
  document whether the server sends a collection in one page or one row per
  page, with `total` and `isLast` saying there is more. Jira caps pages and an
  admin can lower the cap, so the second is a server a client meets. The
  page-boundary bugs that reached users, a keyset walk that dropped every
  project but the first and a feed sorted one page at a time, were in code
  whose fixtures fit on one page; paging is implemented once per resource, and
  one sweep holds all of them. A difference that is known and carded sits in a
  ledger whose ceiling only falls.
  **Enforced by:** `TestPagingIsInvisible`, `TestThePagingSweepCanFail`.

## Queries and pagination

- **A count is exact, or it is not written.** `--count` answers "how many",
  and a number from this tool is worth asking for only because it can be
  trusted. Cloud's only server-side count is an estimate, so a Cloud count is a
  walk of every match; a walk `--max-requests` cuts short exits 3 with nothing
  on stdout, because part of a count is a smaller number that looks exactly
  like the whole one. The number is asserted against the rows the same query
  lists, on both deployments, and so is what it cost, so routing Cloud to its
  estimate fails on the method and the requests even if the estimate happens to
  be right.
  **Enforced by:** `TestACountIsTheNumberOfRowsTheListWrites`,
  `TestACountTheBudgetCutsShortIsNoNumber`,
  `TestCountOverAnUnknownProjectIsNotZero`.

- **A plan costs one request however many rows it has.** Every row needs the
  baseline `--if-unchanged` would take, and the obvious way to collect fifty is
  fifty `issue get` calls. `key IN (...)` returns `updated` for the whole set in
  one page. A regression to a get per row would still work and would quietly
  cost fifty times what it should, which is why the request count is asserted
  and not the result.
  **Enforced by:** `TestAPlanCostsOneRequestHoweverManyRows`.

- **No offset flag.** `--limit`, `--page-size`, `--page-token`. Never
  `--paginate`, `--offset`, `--start-at`. The page token is opaque and carries
  the deployment it was minted against; a token from one is refused against the
  other rather than read as offset zero.
  **Enforced by:** `TestNoBannedFlags`.
- **Every query carries an `ORDER BY`.** Default `issuekey DESC`; a caller's
  `--sort` keeps the key as a tiebreaker. An unordered query depends on the
  server's undocumented default, which is not guaranteed stable between two
  requests, so a paged result could interleave two orderings unnoticed.
  **Enforced by:** `TestEveryQueryCarriesAnOrderBy`.
- **Prefer keyset pagination over offsets, inside one project.** Data Center
  resumes with `issuekey < <last>`, not `startAt`. An offset shifts when a row
  is inserted above it, so a long run silently skips or repeats while reporting
  itself complete. Keyset needs the key ordering and a query already confined to
  one project; anything else falls back, and `ListResult.Keyset` records which
  was used. It records it for the tests and not for the caller: no output
  attribute reports the paging mode.
  **Enforced by:** `TestSortsByKeyIsTheKeysetPrecondition`,
  `TestAWalkAcrossProjectsPagesToExhaustion`.
- **A truncation warning names a bound the caller can act on.** `--limit` and
  `--max-requests` cut a result short in ways that look identical by the time
  the warning is written, so the command that paged says which, and the remedy
  offers `--limit` only where raising it would change the answer. A budget cut
  on a `--limit all` sweep used to be answered with "raise --limit", on a
  command that also has no `--page-token`, so nothing in the remedy could be
  followed.
  **Enforced by:** `TestABudgetCutNamesTheBudgetAndNotTheLimit`,
  `TestALimitCutStillNamesTheLimit`.
- **An offset page has to start where the page before it ended.** An offset is a
  count of rows to skip, so it points at a different row as soon as anything
  above it joins or leaves the set, and every stop condition a walk has stays
  true while that happens. Each offset page after the first is therefore fetched
  one row early and must arrive holding the previous page's last row; a page
  that does not is `PAGINATION_SHIFTED`, because the rows it holds are an
  unknown distance from the rows the walk is owed. Measured on Jira 10.4.0,
  2026-09-17: a row leaving above the walk and a row joining below it cancel in
  the count, so the reconciliation above sees nothing, and six rows came back at
  `complete="true"` and exit 0 over a row that was never fetched. A change below
  the walk moves nothing it has read and is not refused.
  **Enforced by:** `TestAPageThatDoesNotStartWhereTheLastOneEndedIsRefused`,
  `TestAnOffsetWalkEmitsEveryRowExactlyOnce`,
  `TestAWalkDoesNotRefuseAChangeBelowItsCursor`.
- **`ORDER BY issuekey` orders across projects and `issuekey <` does not.**
  Measured on Jira 10.4.0 Data Center and on Cloud, 2026-09-04: with projects
  ABC and ENG, `ORDER BY issuekey DESC` runs ENG-1 straight into ABC-6, and
  `issuekey < "ENG-1"` returns nothing at all. A bound is not the ordering it
  looks like, which is why the one above is scoped to a project and why nothing
  may reason from `Key.Compare` to what a `<` selects.
  **Enforced by:** `TestAWalkAcrossProjectsPagesToExhaustion`.
- **A walk may not report itself complete on fewer rows than the server
  counted.** Every other stop condition (a short page, an offset past the
  total, an empty page) is the server answering about the bounded query it was
  just sent, so a bound that excludes too much makes all of them true at once.
  The count on a walk's first response is the only number about the whole query,
  and reconciling against it is what turns a quietly short result into
  `PAGINATION_SHORT`. Cloud sends no count, and there the check is inert.
  **Enforced by:** `TestAWalkShortOfTheServersCountIsRefused`.
- **A feed merged from many issues is ordered across the whole walk, and
  `--limit` cuts it after the sort.** Candidates arrive in issue-key order,
  which says nothing about when anything happened on them, so a feed sorted one
  page at a time is in time order inside each page and key order between them.
  `issue activity` and `issue changes` both did this until 2026-09-27, and a
  `--limit` that stopped the walk early kept whatever page one held: exit 3 and
  `complete="false"`, correctly, over rows that were not the newest (or the
  oldest) the command claimed. Neither is visible on a single page, which is all
  any earlier test read.
  **Enforced by:** `TestActivityIsNewestFirstAcrossPages`,
  `TestALimitedActivityFeedKeepsTheNewest`, `TestTheFeedIsOldestFirstAcrossPages`,
  `TestALimitedFeedKeepsTheOldest`.
- **A truncation warning states a `total` wherever it is known, and nowhere
  else.** A command that held its whole answer before a bound cut it knows how
  many rows it held, and a server that counted the walk's own query has said;
  either goes beside the `count`. Nothing else may: a budget cut left a feed's
  candidates unread, Cloud's search counts nothing and its approximate count is
  an estimate, Cloud's changelog counts saves rather than rows, and a `total` of
  zero beside two rows would be a number somebody believes. A clipped element's
  warning keeps `total` for the element, so one name never carries two numbers.
  Until 2026-10-01 only `issue activity` and `issue changes` wrote one, and
  every other list that knew its total dropped it, twelve of them while holding
  the slice (issue 217). The sweep cuts every paginated command to one row on
  both deployments, and a command that cannot know names why in its ledger.
  **Enforced by:** `TestATruncationSaysWhatItWasCutFrom`,
  `TestACutListKnowsWhatItWasCutFrom`, `TestALimitCutWarningStatesTheTotal`,
  `TestAnUnknownTotalIsNotWritten`, `TestABudgetCutFeedStatesNoTotal`,
  `TestAClippedElementKeepsItsTotal`.
- **A cut sorted list names where it stopped only where it read it.** `sort`,
  `order` and `reached` go in the warning together, from the sort field's value
  on the last row written, fetched for the purpose and not added to the rows. A
  list-valued field, a sort the catalogue cannot name, and a last row with no
  value write none, because a joined list or a guessed id reads like a bound
  and is not one. Both surfaces build the warning from one conversion,
  `StreamResult.Truncation`: the MCP server kept its own copy, and when `total`
  was added on 2026-10-01 only the CLI's copy learned it, so a model was told
  nothing a terminal was told.
  **Enforced by:** `TestACutSortedListSaysWhereItStopped`,
  `TestASortedBoundaryReadsAFieldTheRowsDoNotShow`,
  `TestNoBoundaryIsWrittenWhereNoneIsKnown`,
  `TestTruncationSurvivesIntoTheReply`.
- **A change to a list is the elements that moved, and a split is made only
  where it is exact.** Jira records Component and Fix Version one element per
  item and labels and Sprint as both whole lists, so one save of a long-lived
  issue's sprints repeated every sprint it had been through, twice (issue 120).
  labels split on a space, which a label cannot hold, and Sprint on its numeric
  ids, pairing names by position only when both lists are the same length. Any
  other case keeps the row whole, because a delta that might be wrong is worse
  than the verbose row that is right.
  **Enforced by:** `TestALabelsChangeIsTheLabelsThatMoved`,
  `TestASprintChangeIsTheSprintsThatMoved`, `TestAComponentWasAlreadyTheDelta`,
  `TestAListThatCannotBeSplitExactlyStaysWhole`.
- **An activity sweep is sized before it starts, and a missing count is never
  read as a free one.** `issue activity` downloads every candidate before any
  filter but the query applies, so it costs everybody's updates in the window,
  and a sweep cut short cannot be resumed. One count in `Validate` sizes it in
  the pages the walk will really send, which for an offset walk at the largest
  page size is one row fewer per page. Past ten of them, or past what
  `--max-requests` leaves, it is `SWEEP_TOO_LARGE` before a page is sent, and the
  `--max-requests` the remedy names buys the whole walk. A response with no count
  is `MALFORMED_COUNT`, because zero is the cheapest sweep there is. Raised by
  issue 149: a week across a Data Center instance, about sixty pages, killed
  after five minutes with nothing on stdout.
  **Enforced by:** `TestTheReportedSweepIsRefusedBeforeAPage`,
  `TestTheNumberTheRefusalNamesIsEnough`,
  `TestTheCeilingIsTenPagesOfTheWalkTheSweepWillMake`,
  `TestAnAbsentCountIsNotZero`.
- **Issue keys never sort as text.** `IDO-999` is below `IDO-1000` as an issue
  and above it as a string. Use `issue.ParseKey` and `Key.Compare`, and keep the
  check that verifies the server agrees, because the failure mode otherwise is a
  silently short result.
  **Enforced by:** `TestKeyCompareIsTotalAndNumeric`, `FuzzKeyCompareIsATotalOrder`.
- **The deployment is detected, never declared.** Probe
  `/rest/api/2/serverInfo` and cache it. An unrecognized `deploymentType` is
  refused, because guessing Cloud sends v3 to a v2 server and guessing Data
  Center uses offset pagination against a cursor API.
  **Enforced by:** `TestProbeIdentifiesBothDeployments`, `TestUnknownDeploymentIsRefused`.
- **JQL is built, never concatenated.** `internal/jql` owns the only place a
  string is quoted, `quote()` in `render.go`, and nothing else. `Raw()` output is
  always parenthesized. JQL is never inspected with a regex: use `jql.Fields` or
  `jql.ReferencesField`, which tokenize. The quoting is tested exhaustively; that
  no other package quotes is held by the import graph and by review.
  **Enforced by:** `TestQuoteEscapesEveryControlCharacter`, `TestTheFullyCoveredPackagesAre`.
- **Wrapping a fragment contains it only if the fragment balances.** `a) OR (1=1`
  escapes the parentheses `Raw()` puts around it and drops the surrounding
  scope. Every command declaring a `--jql` flag calls `jql.Validate` in
  `Command.Validate`, never in the builder, which for a streaming command runs
  after the header is on stdout. An exemption needs its reason written into
  `jqlReportsRatherThanRefuses`.
  **Enforced by:** `TestRawJQLIsRefusedWhereverItIsAccepted`.
- **A `WAS` or `CHANGED` predicate is built, never written.** `Clause.Predicates`
  carries `BY`, `AFTER`, `BEFORE` and the rest as a closed keyword set, with the
  values going through the same `quote()` as any other value. Never `Raw()`.
  **Enforced by:** `TestPredicatesRender`, `TestPredicateValuesAreQuotedLikeAnyOther`.
- **`internal/jql` stays at 100% statement coverage** and keeps its fuzzers
  green. Run `make fuzz` after touching anything that quotes, escapes, or
  parses. When a fuzzer finds a crasher, add the input as an `f.Add` seed
  alongside the fix, so the regression is visible in the test source rather than
  only in a corpus file.
  **Enforced by:** `TestTheFullyCoveredPackagesAre`.
- **Every flag on a query command narrows the result set or says why it does
  not.** `constrainingFlags` offers the way out of a sweep refusal and
  `QueryOptions.Constrained` decides; a filter in the first but not the second
  turns `--watcher x --limit all` into a full-instance sweep. A flag that is not
  a filter goes in `notAFilter` with its reason.
  **Enforced by:** `TestEveryFlagIsAFilterOrIsNot`, `TestAnyFilterSatisfiesTheGuard`.
- **A filter that names a person resolves that person.** All nine user-valued
  flags on `issue list` go through `site.Metadata.ResolveUser`, spelled
  `meta.ResolveUser` at the call sites: `--assignee`, `--reporter`, `--creator`,
  `--involving`, `--watcher`, `--voter`, `--worklog-author`, `--was-assignee`,
  and `--changed-by`. An unresolved display name matches nothing on Cloud and
  returns complete, empty, exit 0, which is indistinguishable from an honest
  answer. The sentinels `unassigned` and `empty` are honoured on `--assignee`
  only, because `creator IS EMPTY` matches nothing and `CHANGED BY EMPTY` is not
  JQL. The sweep takes its subjects from `userFilterFlags`, the list the command
  itself loops over, so a tenth user-valued flag is covered the day it is added.
  **Enforced by:** `TestEveryUserFilterResolvesThePersonItNames`,
  `TestOnlyTheAssigneeTakesTheSentinelWords`.
- **Retries count against `--max-requests`.** A retry is another request from
  the server's side; a budget that ignored them would bound nothing.
  **Enforced by:** `TestRetriesCountAgainstTheBudget`.
- **A stated cost is what the run spends.** The `requests` an `--explain-cost`
  answer states is the number of requests the same invocation makes, and as a
  `--max-requests` it buys the run while one fewer cuts it short, on a Cloud
  cursor walk, a Data Center keyset walk and a Data Center offset walk, with a
  limit above and below the count, and with nothing to find. The walk's part is
  computed through the walk's own `freshPerPage`, so a change to how a walk
  pages moves both or fails here: dividing by the page size, which is wrong
  for an offset page at the largest size, fails
  `TestAnOffsetPageAtTheLargestSizeBringsOneFewer`.
  **Enforced by:** `TestTheStatedCostIsWhatTheRunSpends`,
  `TestAnOffsetPageAtTheLargestSizeBringsOneFewer`,
  `TestExplainCostSpendsOneCountAndNoPage`.
- **No accepted date form reaches a query in a shape JQL refuses.** Every date
  flag takes an RFC 3339 instant, which is what this tool prints, and Jira
  refuses RFC 3339 on both deployments, so an instant is the one form whose
  text cannot be passed on. A command that forgot to convert it would send a
  query the server rejects, or, with a raw `--jql` beside it, one whose meaning
  nobody checked. What reaches the query is classified, so a new form that is
  accepted and not converted fails here.
  **Enforced by:** `TestEveryDateFormIsSentAsSomethingJQLReads`.
- **Planning a sequence sends nothing but reads.** `issue sequence --plan-out`
  runs every step as its own command with `--dry-run` set, and the steps'
  commands are the ones that write. A sequence that lost the flag on its way
  into a step would apply the steps while claiming to plan them. The test
  plans every step type against a fake that records each request, and refuses
  any that is not a GET; with the flag dropped it sees the comment POST first.
  **Enforced by:** `TestAPlanSendsNothingAndHoldsWhatEachStepWouldSend`.
- **Nothing is sent from a sequence plan file.** The plan records each step's
  requests for the reader; `--apply` rebuilds every one through the step's own
  command and refuses the plan if any rebuilt request differs from the
  recorded one. A plan whose requests were sent as written would make any file
  executable input carrying the caller's credential. The test edits a recorded
  request to another path and requires the refusal and no write; a transition
  whose id moved since planning is refused the same way.
  **Enforced by:** `TestNothingIsSentFromThePlanFile`.
- **A sequence stops at its first failure, and a re-run resumes.** The steps
  are one change to one issue in an order the plan chose, so nothing after a
  failed step is sent; the same file applied again sends only the steps not
  done. A step whose outcome is unknown keeps its claim, so the resume refuses
  it rather than doing it twice.
  **Enforced by:** `TestAnApplyStopsAtTheFirstFailure`, `TestReapplyingThePlanResumes`,
  `TestAStepJiraMayHaveAppliedIsNotSentTwice`.
- **A date bound JQL cannot carry exactly moves outward, never inward, and never
  to a minute that names two instants.** JQL bounds a date to a minute of the
  account's clock. Rounding the start of a window up, or its end down, drops
  part of the window with nothing in the rows to say so; sending a minute from
  the hour the clocks repeat leaves the server to pick one of two instants an
  hour apart, which `ChangeWindow.Floor` did until 2026-10-02. The sweep checks
  a year of instants in eight zones, densely around every transition, against
  a reading of the literal that does not use the code under test.
  **Enforced by:** `TestEveryMinuteBoundHoldsTheInstantAndNamesOneReading`,
  `TestAWindowFloorNeverNamesAMinuteThatHappensTwice`.
- **A timestamp Jira sends is written as RFC 3339 in UTC or refused as
  `MALFORMED_TIMESTAMP`, never as the server spelled it and never as a year RFC
  3339 cannot write.** Both deployments send an offset with no colon, which no
  RFC 3339 parser reads, and an instant within an offset of either end of 0000
  to 9999 lands outside those years in UTC. The nightly fuzz found the second on
  2026-12-07 (issue 307): `9999-12-31T0:01:00-2359` came out as
  `10000-01-01T00:00:00Z`. One function in `internal/site` does it for every
  resource, so the check cannot reach one and miss another, which the sprint
  resource's own copy of the layouts would have.
  **Enforced by:** `FuzzNormalizeTimeIsExactOrRefuses`,
  `TestATimestampOutsideRFC3339sYearsIsRefusedAsJirasValue`,
  `TestTheEndsOfRFC3339sYearsAreStillWritten`.
- **A zone changes how a timestamp is spelled, never which instant it names,
  and never the document.** `--tz` is applied by the writer, to the values a
  kind's schema declares a `timestamp`, on a copy. What a resource builds is
  UTC and stays UTC, because a cursor, a precondition, `--age`, the feed's
  window and a plan read back by `apply` all compare that text. A string or a
  date that looks like a timestamp is left alone, since nothing declared it
  one, and with no zone nothing is walked, so the default is the bytes it
  always was. The one value no schema can declare is a field requested with
  `--field`, whose element an open shape admits by an id nobody knows until the
  request; one the catalogue types `datetime` is marked an instant on the node,
  held to UTC like a declared one, and respelled like one (issue 277).
  **Enforced by:** `TestAZoneRespellsEveryDeclaredTimestampAndNothingElse`,
  `TestAZoneMovesAnInstantAnOpenShapeAdmits`,
  `TestAnInstantAnOpenShapeAdmitsIsHeldToUTC`,
  `TestARequestedDatetimeFieldIsWrittenAsATimestamp`,
  `TestARequestedDatetimeFieldFollowsTheZone`,
  `TestARespelledTimestampNamesTheSameInstant`,
  `TestNoZoneWritesTheDocumentAsBuilt`,
  `TestAStreamedCollectionIsWrittenInItsZone`,
  `TestTimestampsAreWrittenInTheZoneAskedFor`,
  `TestACollectionIsWrittenInItsZoneInEveryFormat`,
  `TestAHalfAppliedWriteIsWrittenInTheZoneToo`,
  `TestAToolCallIsWrittenInTheServersZoneUnlessItNamesOne`.
- **Under a zone, no timestamp a command writes is left in UTC.** The writer
  respells what a schema declares. An instant built into a field declared a
  string would pass every other check, because a string may hold anything, and
  would be the one value still in UTC beside neighbours that had moved. Every
  command the sweep can answer is driven under a zone on both deployments, and
  what it wrote may hold none. The writer does not look inside an open shape,
  so no kind may declare a timestamp in one; an element there is moved only
  when it marks itself an instant, as a requested `datetime` field does.
  **Enforced by:** `TestUnderAZoneNoTimestampIsLeftInUTC`,
  `TestNoOpenShapeDeclaresATimestamp`.
- **The zone is settled before the command runs.** `--tz account` is a request
  to the site and can fail. Resolved when the result is written, a command that
  had changed Jira would then fail to say so, and a caller told it failed
  would send the write again. It is resolved after the gates and the command's
  own validation and before anything else, and a command that takes no zone
  resolves none, whatever the environment and the context ask for.
  **Enforced by:** `TestAWriteIsAnsweredInTheZone`,
  `TestTheZoneIsSettledBeforeTheCommandRuns`,
  `TestACommandThatTakesNoZoneSettlesNone`,
  `TestTheAccountsZoneIsAskedOfTheSite`.

## Flags and commands

- **`--tz` exists only on a command that writes a timestamp.** It is derived
  from the kinds a command emits and declared by nobody, so the parser, `jr
  schema`, the generated reference and the MCP tool list cannot disagree about
  which commands have it, and on any other it is an unknown flag rather than
  one that is accepted and ignored. `doctor` declares a timestamp and declines
  the flag: it has to answer when the account cannot be asked. A command that
  has the flag also has a session, so `account` always has somebody to ask.
  **Enforced by:** `TestACommandHasTheZoneFlagOnlyWhereItWritesATimestamp`,
  `TestTheZoneFlagExistsOnlyWhereThereIsATimestamp`,
  `TestOnlyAToolThatWritesATimestampTakesAZone`,
  `TestEveryCommandThatTakesAZoneCanAskTheAccount`,
  `TestTheGateRefusesATypedZoneThatNamesNothing`,
  `TestAZoneThatNamesNothingIsRefused`.
- **An argv means the same thing however it arrives.** `Command.ParseArgv` reads
  a command's own argv for a caller with no shell, and the command line reads
  the same words through cobra; both go through `registry.DeclareFlags`, and the
  sweep holds the two to one answer for every registered command, with every
  declared flag given, long and short spellings alternating, repeatable flags
  given twice, and positional arguments before and after the flags. A parser
  that stopped reading flags at the first argument fails it on seventeen
  commands.
  **Enforced by:** `TestEveryCommandParsesAnArgvAsTheCommandLineDoes`,
  `TestParseArgvRefusesWhatTheCommandLineRefuses`.

- **No `--reverse`.** Sorting is `--sort <field>` plus `--order asc|desc`.
  **Enforced by:** `TestNoBannedFlags`.
- **No single-letter flag whose letter is not in its own name**, and no letter
  reused across commands with a different meaning.
  **Enforced by:** `TestShortFlagLettersAppearInTheirNames`,
  `TestShortFlagsAreNotReusedWithDifferentMeanings`.
- **A flag that cannot do what it says is not shipped.** `--field` fetched a
  field and then discarded it, and replacing the default set made every row
  render as unassigned with an unknown status. A flag either affects the output
  or does not exist.
  **Enforced by:** `TestFieldNamesResolveThroughTheCommand`, `TestFieldsResolveByIdAndName`.
- **One field has one spelling on a write.** `--field` reaches any field a typed
  flag does not, and refuses every field one does, naming that flag. Two
  spellings of one write is a last-one-wins whose winner depends on map
  iteration order. The list of owned fields cannot be derived, because only the
  request builders know that `--priority` writes `priority`. So the guard builds
  a request with every typed flag set and requires each field id it produces to
  be on the list.
  **Enforced by:** `TestEveryTypedFlagOwnsItsField`, `TestFieldWriteRefusesBeforeAnythingIsSent`.
- **A write refuses a type rather than guessing at it.** `--field` encodes from
  the schema type the site reported. A type it cannot encode unambiguously is
  refused by name, pointing at `--field-json`, which sends the value verbatim.
  Jira reports `any` for Epic Link, Rank, Team, Parent Link, and most plugin
  fields. That is five of the thirteen custom fields on a stock Data Center, so
  it is the common path and not the edge.
  **Enforced by:** `TestFieldWriteEncodesFromTheSitesOwnTypes`, `TestFieldJSONIsSentAsWritten`.
- **A flag's effect is asserted, not reviewed.** The sweep drives every flag on
  and off, each deployment, and the requests, the columns, the document, or the
  error has to differ. An exemption goes in `flagWithNoObservableEffect` or
  `commandNotSwept`, with its reason.
  **Enforced by:** `TestEveryFlagChangesWhatTheCommandDoes`,
  `TestTheFlagSweepAccountsForEveryFlag`.
- **Every flag the binary accepts is described by the registry, inherited ones
  included.** A command's own flags and the `Global Flags:` section of its
  `--help` are both compared against the declaration, in both directions. The
  second half was missing until 2026-08-28 and its absence was written down as a
  design note rather than noticed as a gap: the parser skipped that section
  because the sweep had been built against `--limit`, a per-command flag, and
  the exclusion drawn to make that sweep pass left thirteen inherited flags
  unchecked. `--project` was one of them, it filters `issue activity`, and it
  appeared in no `jr schema` output anywhere.
  **Enforced by:** `TestEveryBoundFlagIsDeclared`, `TestTheFlagSurfaceSweepCanFail`.
- **A command's `ScopedBy` is what it actually reads.** `jr schema` reports each
  inherited global with an `affects` attribute, and `affects="result"` comes
  from `Command.ScopedBy`. Every command is driven against a recording session
  and what it asks for is compared against what it declares, both ways round, so
  a command that reads the context's project without declaring it fails and so
  does one that declares a scope it never reads. The declaration is not derived
  from which files mention `inv.Jira.Project()`: a helper shared by four
  commands is one call site and four different answers.
  **Enforced by:** `TestScopedByMatchesWhatTheCommandReads`, `TestTheScopeSweepCanFail`.
- **The envelope names the scope the answer was computed over, and it is the
  scope the command read.** `complete="true"` says no bound cut the result
  short; it has never said "this is the answer", and until the `project` and
  `board` attributes existed there was no field in which the difference could be
  stated. They report what the command asked the session for, through
  `registry.ScopeWatcher`, rather than a second read of the context: a second
  read answers for `--all-projects`, which consults the context for nothing and
  would be stamped with a scope its rows did not come from.
  **Enforced by:** `TestTheEnvelopeNamesTheScopeTheAnswerWasComputedOver`,
  `TestTheScopeAttributeMatchesTheQueryThatWasSent`.
- **A repeated `--project` is the union of its keys or a refusal, and never one
  of them.** The flag is global and bound once, so the parser takes a second
  one on every command, and through 0.19.8 the last key won silently on all of
  them (issue 216). Only a command declaring `SeveralProjects` answers for the
  set, as `project IN (...)` with every key quoted; `registry.Gate` refuses a
  repeat on the rest as `PROJECT_REPEATED`, before Validate and before any
  request, which is what covers a tool call, and the command line refuses it
  once more ahead of `--explain` and for a command with no session. The gate
  asks how many projects were given from under the scope watcher, so the
  question is not a read and stamps no scope on an answer. `jr schema` reports
  `--project` repeatable per command from the same declaration, and each
  declaration is held to the accessor the command calls: one that declared the
  set and read one project would be handed nothing and answer for the whole
  site.
  **Enforced by:** `TestGateRefusesARepeatedProjectWhereOneIsRead`,
  `TestGateAsksAboutTheScopeWithoutReadingIt`,
  `TestARepeatedProjectIsRefusedByEveryCommandThatReadsOne`,
  `TestAToolCallRefusesAScopeOfSeveralProjectsWhereOneIsRead`,
  `TestSeveralProjectsMatchesWhatTheCommandReads`,
  `TestTheSeveralProjectsSweepCanFail`,
  `TestRepeatableIsWhatTheCommandDoesWithASecondProject`,
  `TestARepeatedProjectIsASetAndOneKeyIsAProject`.
- **One project and a set of projects are spelled apart, everywhere a scope is
  written.** The envelope's `project` holds one key and is absent for a set,
  which is `projects`; `jql.explain` follows the same rule with a leaf and a
  list; `EMPTY_RESULT` says `project=` or `projects=`. A consumer written when
  the attribute could only hold a key reads a set as an absent attribute,
  which it already handles, rather than as a key with spaces in it. A member of
  a set has to be a project key, which is what lets the attribute be split one
  way.
  **Enforced by:** `TestTheEnvelopeSpellsASetOfProjectsUnderItsOwnName`,
  `TestTheWatcherReportsOneProjectAndASetApart`,
  `TestASetOfProjectsIsOneScopeFromTheFlagToTheEnvelope`,
  `TestExplanationNodeNamesASetOfProjectsApartFromOne`,
  `TestASetOfProjectsHoldsOnlyProjectKeys`,
  `TestASetOfProjectsIsHeldToProjectKeysBeforeExplain`.
- **A set of projects is never paged by issue key.** `issuekey <` does not
  compare across projects, so a keyset bound taken from the last row of a page
  selects inside that row's project and the walk reports the first project
  alone as complete. The query options carry one project and a set in two
  fields, and the walk pages by key only when the single one is set.
  **Enforced by:** `TestASetOfProjectsIsNeverPagedByKey`,
  `TestTheRecordedSetOfProjectsIsCheckedAndThenPagedToTheEnd`.
- **A set holding a project Jira does not know is refused, not searched.**
  Cloud's search drops the unknown key and answers with the rest at HTTP 200
  (measured 2026-10-12), so the union would be short by a project and say
  nothing. The scope clause is checked first, on `issue list`, `issue
  activity` and `issue changes`, and refused as `UNKNOWN_PROJECT` in Jira's
  own words. Data Center 10.4.0 refuses the search itself with a 400, and the
  check is what gives the two deployments one code for one mistake. One
  project pays nothing for it before the search: see the next rule.
  **Enforced by:** `TestAnUnknownProjectInASetIsRefused`,
  `TestTheRecordedUnknownProjectIsRefusedInJirasWords`.
- **No rows over one project is asked about before it is called empty.**
  Cloud's search answers `project = "NOPE"` with HTTP 200 and no rows, the same
  bytes it sends for a real project with nothing in it (measured and recorded
  2026-10-12), and both went out complete, empty, and exit 0. `issue list`,
  `issue activity` and `issue changes` ask Jira about the scope when the walk
  finished having read no issue, and refuse as `UNKNOWN_PROJECT` before
  anything reaches stdout, wherever the key came from. It is one request and
  only then: a project that sent an issue back is not asked about, nor a walk
  that did not finish, nor a set, which was asked about first. It is Cloud
  only, because Data Center 10.4.0 refuses the search itself and can only ask
  by searching again. The question lives in each command's own stream
  function, which the command line and the MCP server both call, so neither
  can report the empty answer without it.
  **Enforced by:** `TestNoRowsOverAProjectJiraDoesNotKnowIsRefused`,
  `TestNoRowsOverAProjectJiraKnowsIsStillAnAnswer`,
  `TestAProjectThatAnsweredIsNotAskedAbout`,
  `TestAWalkThatDidNotFinishIsNotAskedAbout`,
  `TestTheFloorIsAskedOnlyWhereItCanAnswer`,
  `TestTheRecordedEmptyAnswersAreToldApart`,
  `TestAnUnknownProjectIsNotAnEmptyResult`.
- **A query whose `--jql` names a project the scope excludes says so.** The
  fragment and the context scope are ANDed into a query that cannot match by
  construction, and the answer is a complete, empty, exit-0 result that is the
  same bytes as an honest "nothing matched". It fires only on positive
  selection, reads the fragment as tokens so a project key inside a string
  value is a value, and leaves the exit code alone.
  **Enforced by:** `TestAnOutOfScopeJQLSaysSo`,
  `TestTheScopeWarningStaysQuietOnQueriesThatAreFine`,
  `TestProjectsSelectedIsNotAFieldScan`.
- **A complete collection with no rows names the frame it was computed over.**
  The invariant above covers the caller who typed the contradiction; this covers
  the caller who typed nothing, so there was nothing to compare and nothing was
  said. A populated collection describes its own frame because the rows name
  their projects and their dates; zero rows is the one result with no data left
  to infer one from. `EMPTY_RESULT` carries the count, the scope read through
  the same `registry.ScopeWatcher` the envelope uses, `scope=none` where
  `--all-projects` lifted it, and the bounds a command resolved rather than the
  caller typing them. It never reports a flag the caller typed literally, it
  never fires on a populated or a truncated result, and it leaves the exit code
  alone.
  **Enforced by:** `TestAnEmptyCollectionNamesTheFrameItWasEmptyIn`,
  `TestAPopulatedCollectionIsNotFramed`.
- **An event that moves no field is never dropped by `--not-changed-field` and
  never matched by `--changed-field`.** A comment and a worklog reach the filter
  with an empty field name, and they survive because the filter's list cannot
  contain the empty string: `lowerFields` drops a blank value, so the comparison
  can never hit. This is stated rather than guarded on purpose. The guard it
  replaced read `name != "" && slices.Contains(...)`, looked like the thing
  keeping the conversation in the feed, and could not fire, because the only
  value that would have reached it had already been dropped one call earlier.
  Staging a red is what exposed it: removing that guard changed no behaviour and
  every assertion stayed green.
  **Enforced by:** `TestAFieldlessEventSurvivesBecauseTheFilterCannotHoldAnEmptyName`,
  `TestTheFieldFilterCutsEventsAndNotKinds`.
- **`issue activity` searches the context's project unless `--all-projects`
  lifts it, in the query and in the envelope together.** It is the command
  somebody points at "what did I do today", and a question about a person that
  silently answers about one project returns the narrow answer in bytes
  identical to the wide one. Lifting the scope drops the clause from the
  candidate query *and* reports no scope, because either half alone is a claim
  about the answer that the other half contradicts.
  **Enforced by:** `TestActivitySearchesEveryProjectWithAllProjects`.
- **`issue history --changed-field` matches the changelog's own names, and says
  so when it matches nothing.** It compares against the field name and id the
  changelog carries, never through the site's field catalogue: Jira 9.12 Data
  Center sends no field id in a changelog at all, so resolving a friendly name
  to a `customfield_` id would match nothing on that deployment. A filter that
  removed every row on an issue that has changes warns and names what the issue
  does hold, because a mistyped field and a field nobody touched otherwise
  produce the same zero rows at exit 0. Filtering never changes completeness:
  that is computed from the saves the server sent, not from the rows written.
  **Enforced by:** `TestHistoryFiltersByChangedField`,
  `TestHistoryFilterMatchesTheChangelogsOwnNames`,
  `TestAnUnmatchedChangedFieldSaysWhatTheIssueHolds`,
  `TestAMatchedChangedFieldIsSilent`.
- **An empty scope is refused, not reinterpreted.** `--project ""` falls back to
  the context's project rather than lifting the scope, so accepting it means
  running a query against a project the caller did not name and returning a
  complete, empty, exit-0 result.
  **Enforced by:** `TestAnEmptyScopeIsRefused`.
- **A command validates its own flags in `Command.Validate`.** A streaming
  command writes its header before its body runs, so a rejection from inside the
  command arrives after bytes are on stdout.
  **Enforced by:** `TestValidateRunsBeforeAnyOutput`.
- **Every command declares what it emits.** A command that returns a kind it did
  not declare is rejected at runtime and by the contract tests.
  **Enforced by:** `TestCommandsDeclareTheirOutput`, `TestEveryKindDeclaresItsShape`.
- **Every mutating command** declares the `write` tag, accepts `--dry-run`, and
  declares exit 10. Every destructive one requires `--yes`.
  **Enforced by:** `TestMutatingCommandsAreSafeByConstruction`.
- **`LocalState` is not `Mutating`.** `Mutating` means "changes Jira" and pulls
  in the write tag, `--dry-run`, exit 10, and the read-only gate. `LocalState`
  means "writes local config or credentials" and must work in every build,
  because a reader binary that could not create a context could not be
  configured at all.
  **Enforced by:** `TestLocalStateCommandsExistInEveryBuild`, `TestReaderBuildCannotMutate`.
- **A leaf's `--help` prints its detail after its flags, never before them.** A
  caller opens `--help` already holding the command name, to find a flag.
  Cobra's default puts the long description first, and these are prose: `jr
  issue list --help` was 119 lines with the first of its 38 flags on line 66,
  two 80x24 screens below the top. The prose is not shortened, because the
  operative half of it is also in the flag usages printed above, so moving it
  below the reference costs a reader nothing. `docs/commands.md` is generated
  in the same order for the same reason.
  **Enforced by:** `TestHelpLeadsWithTheReference`, `TestTheCommandReferenceIsCurrent`.

## Data fidelity

- **A value is never silently altered to make it representable.** Invalid UTF-8
  is refused with `INVALID_ENCODING`, not replaced with U+FFFD. The same rule
  applies anywhere else a lossy conversion is possible.
  **Enforced by:** `TestInvalidUTF8IsRefusedNotReplaced`, `TestInvalidUTF8IsRefusedNotSubstituted`.
- **A body cut to a bound the caller chose says so, in every format, and is
  cut at a character.** `issue activity --body-chars N` keeps a comment's or a
  worklog note's first N code points; a cut body carries `truncated="true"`
  and the whole `length`, and TSV, which has no attributes, a `body-length`
  column. A byte bound would split a character and emit a body that is not
  UTF-8. A body within the bound carries neither mark, and one exactly at it
  is not cut. Cutting an ADF document is refused, because the result is not
  one.
  **Enforced by:** `TestBodyCharsCutsALongBodyAndSaysSo`,
  `TestBodyCharsCountsCharacters`, `TestBodyCharsLeavesAShortBodyWhole`,
  `TestBodyCharsAddsALengthColumnInTSV`, `TestBodyCharsRefusesWhatItCannotHonor`,
  `TestTheFeedRefusesOnlyWhereABodyCannotBeWritten`.
- **A Cloud body markdown cannot hold is the document, labelled, or nothing.**
  It is reported exactly as Jira sent it, with `format="adf"` on its element and
  a `BODY_KEPT_AS_ADF` warning naming it, and the rest of the record is
  untouched: issue 305 lost an `issue get`'s summary, status and precondition to
  one coloured heading. Where nothing beside the body could say it is a
  document, a TSV column, it is refused with `ADF_UNREPRESENTABLE` rather than
  written where it would be read as markdown. The warning is written for a body
  that reaches the output and for no other, since `issue activity` decodes
  bodies its filters then discard.
  **Enforced by:** `TestAColouredHeadingNoLongerCostsTheRecord`,
  `TestATSVColumnStillRefusesADocument`, `TestAStructuredListCarriesTheDocument`,
  `TestTheFeedWarnsOnlyAboutBodiesItWrites`.
- **A lossy body is asked for by name and says it is lossy.** Only
  `--lossy-body` drops anything from a body, and only the marks markdown has no
  spelling for that this tool knows by name; an unknown mark, a merged cell or a
  layout is treated as it is without the flag. A body something was dropped from
  carries `lossy="true"` and a `BODY_MARKS_DROPPED` warning naming the marks; one
  nothing was dropped from carries neither, so the attribute's absence still
  means the markdown is the whole document (issue 315). A mark markdown can
  write is never dropped: since issue 337 a colour is written, flag or no flag.
  **Enforced by:** `TestEveryMarkMarkdownCannotHoldIsDroppedAndCounted`,
  `TestOnlyMarksAreDropped`, `TestABodyWithNothingToDropIsNotCalledLossy`,
  `TestLossyBodyReadsAColouredHeadingAsMarkdown`, `TestLossyBodyOnAListRow`,
  `TestAColourIsWrittenNotDropped`.
- **A colour is written, and a malformed one is refused rather than sent.**
  Coloured text is `{color:#rrggbb}text{color}` in both directions, so a
  coloured body round-trips through markdown. Either token outside a code span
  is the colour and never text, and text holding one is written `\{color}`, so
  a typo is refused naming its line instead of reaching Jira as its characters,
  which is what both obvious spellings did before (issue 337). A colour inside a
  colour is refused because Jira, given two on one character, keeps the first
  and answers 204.
  **Enforced by:** `TestColouredMarkdownSurvivesTheRoundTrip`,
  `TestTheTokensAsTextAreEscaped`, `TestAColourJiraCannotStoreIsRefused`,
  `TestAColourMarkdownCannotSpellIsKeptAsTheDocument`.
- **A field the server did not send is absent, not defaulted.** A `bool` cannot
  hold "not said", so `hasScreen` and `isPrivate` are `*bool` and the attribute
  is written only when the server sent one. An absence needs a documented
  meaning that is true on both deployments. Nothing compiles a comment.
  **Enforced by:** `TestAnUnsentHasScreenStaysUnsent`.
- **Anything a parser accepts is safe as a URL path segment, unescaped.**
  `issue.ParseKey` once let `../../admin-1` through as a project. Escaping is the
  second layer, never the only one, and a parser whose output reaches a path
  carries a fuzz target seeded with the inputs that used to get through.
  **Enforced by:** `FuzzParseKeyProducesASafePathSegment`.
- **A fuzz target behind a build tag is a target the sweep cannot see.** `make
  fuzz` builds with the full tag set, because `go test -list` under no tags
  reported no targets in `internal/workflow` and swept happily over code it could
  not compile. A green sweep that ran nothing is worse than no sweep.
  **Enforced by:** `TestTheDocumentedFuzzCountsAreTheOnesInTheTree`.
- **The set of markdown this converter refuses does not move unnoticed.**
  `FuzzMarkdownRoundTrips` returns early on a refusal, so refusing more always
  looks greener and a converter that refused everything would leave it
  permanently, silently happy. Two refusal regressions have shipped under it:
  `flanks` once refused 25 inputs the converter had written correctly the day
  before, through two 600-second sweeps that said nothing, and a three-line
  change to `after` moved 95 verdicts with the whole suite green. The verdict for
  every corpus input is a golden, so a refusal moving in either direction is a
  reviewable line in a pull request rather than a number nobody computed.
  **Enforced by:** `TestTheRefusalSetIsPinned`.
- **A document the converter writes reads back as the document it came from.**
  `FuzzMarkdownRoundTrips` permits the first conversion to change the text, for
  a real reason: emphasis has two spellings, so `_**x**_` and `***x***` are one
  document written two ways. The allowance is not restricted to spelling, and a
  first pass that moves a mark across a boundary, drops a node, or changes a
  table's shape converges exactly as readily. Sixty-five inputs already in that
  fuzzer's own corpus lose something on the first pass and it is green on all of
  them. The comparison is a projection, which marks each non-whitespace
  character carries inside which blocks, because mark order and a mark on
  whitespace are not content. Losses are a golden over the adversarial corpus
  and a named list with a reason over the documents Jira really stored.
  **Enforced by:** `TestTheDocumentSurvivesTheWriter`,
  `TestEveryRealDocumentSurvivesTheWriter`.
- **A table row is never written narrower than it is.** `table` takes its width
  from the header row and `tableLine` writes exactly that many cells, so a body
  row holding more had everything past the width dropped, with `err` nil and
  exit 0: three cells of content under a one-cell header came out as one.
  `tableLine`'s own doc comment reasons about the short row, which it pads; the
  long row went through the same loop and fell off the end of it. The parse side
  was the same rule from the other direction and hid it, because `FromMarkdown`
  builds each row from its own pipe count with no reference to the header, so it
  kept a cell GFM discards and the writer dropped it again on the way out. One
  refusal covers both, through the self-check `FromMarkdown` already ends with.
  The short row is still padded: empty cells invent nothing a reader sees.
  **Enforced by:** `TestARowWiderThanItsHeaderIsRefusedRatherThanTruncated`.
- **A strike span is never written narrower than the mark it came from.** `~~`
  has no flanking rules, so nothing beside it can make it inert and the only
  thing that changes what it means is another `~~` flush against it, which a
  reader takes for four literal tildes. A cut leaves the rest of the mark to
  open its own span at the cut with nothing in between, so for this mark the
  cut is not a retry, it is the corruption. Refusing it is not refusing the
  document: `renderChoices` opens the span with the next mark instead, and only
  a span whose first node carries nothing else is refused. Three fuzz finds in
  two days ended in those tildes, two of them the writer wrong about a
  collision that was not there and one with nothing wrong upstream at all. No
  markdown produces the documents that reach it, so `FuzzMarkdownRoundTrips`
  cannot see the class and the guard is asserted from ADF instead. That was one
  hand-written shape until 2026-08-20; `FuzzMarkedParagraphConverts` now fuzzes
  the class it belongs to, building paragraphs from mark sets rather than from
  markdown, which is the only input space in which these documents exist.
  **Enforced by:** `TestAStrikeSpanIsNeverCut`, `FuzzMarkedParagraphConverts`.
- **A run of emphasis spans is spelled as a run, not one span at a time.** Each
  span writes itself expecting the next to open with an asterisk, because
  `opensWith` names one on the neighbour's behalf before the neighbour has
  chosen anything, so a span with an emphasis neighbour takes the underscore and
  leaves the asterisk for it. That is worth doing: an underscore is inert
  between word characters, so a neighbour closing in front of one has only the
  asterisk. It is also unsatisfiable at three spans against each other, where the
  middle one has an underscore on its left and a predicted asterisk on its right
  and may take neither. Every document of that shape was refused, `_a_**b**_c_`
  among them, which CommonMark reads back as exactly the three spans it came
  from. So the prediction is treated as the preference it is and given up:
  `inlineList` writes the run a second time without it, and only after the first
  attempt found no spelling for some span in it, which is why nothing written
  today is written differently and 62 corpus inputs that were refused now
  convert. The nightly sweep of 2026-08-19 found it as this package being unable
  to read ``0 ~~*0*~~__\!__*\!*``, which it had written itself one conversion
  earlier.
  **Enforced by:** `TestTheAsteriskIsYieldedUntilThereIsNoRoom`.
- **The markdown a document converts to is a fixed point.** Reading it back and
  writing it again gives the same characters. One conversion was not: a mark on
  whitespace is dropped when that whitespace lands at the edge of a span, which
  is deliberate, but which span an edge belongs to is decided while writing.
  Two mark runs that overlap without nesting force a cut, the cut can leave a
  marked space at the head of what is left, and only one such space lands there
  per conversion, so a document with two of them took three conversions to stop
  moving and `FuzzMarkdownRoundTrips` allows two. Widening that allowance is not
  the answer, because n marked spaces need n conversions. `ToMarkdown` settles
  instead, and only through a document it reads back as the one it was given:
  settling looked free on every corpus here, all of which are markdown-shaped,
  and a text node holding a newline is not. The reader joins the lines with a
  space the way a soft break does, and an unanchored settle adopted the join and
  lost the newline. `contentKey` is the definition of "the same document" that
  the anchor needs, and it is the same function the survival golden projects
  through, so the writer's judgement and the golden's cannot drift apart.
  **Enforced by:** `TestTheTextIsAFixedPoint`.
- **A span the writer cannot follow is reconsidered, not refused.**
  `renderChoices` lists the ways to open the span at one position and takes the
  first that can be written, and nothing went back, so a locally correct span
  could leave the rest of the run with no spelling and the document was refused
  over a choice made three nodes earlier. The strong span over the last two
  nodes of one fuzz find has no spelling, is cut to one and written `***0***`,
  and that leaves an asterisk where the next span needs one: `**` merges into a
  run of three and `__` cannot close between two word characters. Opening the
  `em` instead writes `_**0**_` and the next span takes `**`, which is the text
  this converter's own reader had just built the document from. The run is
  searched rather than walked, in the same order, so a document that converts
  today is unaffected: the walk makes 1.00 attempts per span position at the
  median of both corpora and 1.55 at the worst, and the search is only reached
  when the walk has refused. `searchBudget` bounds it, because a backtracking
  walk is exponential in the worst case and the linear guarantee above is not
  negotiable.

  Three things are chosen while writing a run and all three are searched: which
  mark opens a span, how far it reaches, and which of the two characters an
  emphasis span is written with. The third hides, because it is correct about
  the span that makes it and wrong about the span around it: writing the strong
  in `*_00_0 __0__*` as `**0**` is right, and it leaves the em's content ending
  in a live asterisk where neither of the em's spellings can be read back. So
  the search yields every way of writing a span's content rather than the first,
  and it does that in a second pass, because reaching for a second character
  before another position has tried its first returns a different member of the
  same set and moves text that was stable.

  **Enforced by:** `TestASpanIsReconsideredWhenTheRestOfTheRunCannotBeWritten`,
  `TestANestedSpanTakesTheCharacterItsParentNeedsToLeave`.
- **A spelling the writer's own rules refuse is offered to the reader before it
  is given up on.** `merges` holds two checks that are approximations rather
  than rules: `insideLive` refuses a `**` span whose content holds a live
  asterisk, and the flush test refuses one whose content starts or ends with the
  delimiter on one side only. Both are right about a span delimited by a single
  character and conservative about one delimited by two, because a live asterisk
  inside is only a collision when it does not pair with something else inside.
  `**a*b*c**` is fine and `**a*bc**` is not, and what decides is the reader's
  delimiter pairing. There is no rule to add that is not that algorithm written
  a second time, so the last pass of the search drops both checks and reads
  every candidate it then generates back, comparing it against the nodes it was
  written from through `contentKey`. A candidate the reader does not agree with
  is not written. This took the emphasis refusals to **zero** across the corpus,
  from 75 before 2026-08-19, and it is affordable only because of where it sits:
  the greedy walk answers almost every document, the search runs when the walk
  refused, and this pass runs when every strict spelling in the search has been
  tried. Relaxing the generator without the check would emit spellings nothing
  verifies, and adding the check without relaxing would never see a candidate;
  they are one change.
  **Enforced by:** `TestTheWriterAsksTheReaderWhenItsOwnRulesRefuse`.
- **A scheduled sweep reports what it measured, not what it was built to
  find.** `if: failure()` fires for a finding, for a tool that could not run,
  and for a runner that was reclaimed. The weekly mutation sweep's first
  scheduled run was the third of those, and it filed an issue saying the
  baseline had moved against a run that compared nothing to anything. Its sweep
  step also piped `make mutate` into `tee` under a shell with no `pipefail`, so
  a real finding would have gone green. `scripts/mutate.sh` now gives a moved
  count and an unmeasurable one different exit codes, and the workflow titles
  the issue from the verdict the sweep recorded rather than from the fact that
  the job went red. Different exit codes were not enough by themselves: CI runs
  `make mutate`, and make exits 2 for any failed recipe whatever the recipe
  returned, so the 1 and the 2 reached the workflow as one number and every
  moved baseline was filed as a sweep that could not produce a count. Issue 110
  is one of them, filed on 2026-08-31 against a run that measured all three
  packages and found `internal/render` improved. The verdict is therefore a line
  the sweep prints into the log it is already piping and archiving, and the
  workflow reads that line. The nightly fuzz sweep had the same shape and could not use
  the same answer: `fuzz` is a matrix, and every leg writes to one job-output
  namespace, so it reads the run's own jobs back and reports which legs failed
  at their `fuzz` step and which never reached it.
  **Enforced by:** `TestTheMutationSweepExitCodesSayWhichFailureItWas`,
  `TestTheMutationWorkflowKeepsTheSweepsOwnStatus`,
  `TestTheMutationVerdictSurvivesTheMakefile`,
  `TestTheMutationReportNamesWhatActuallyFailed`,
  `TestAScheduledSweepReportsWhatItMeasured`.
- **A mutant runs under a memory bound, because some of them do not
  terminate.** Four mutants of `internal/jql/token.go` turn its scan loop into
  an unbounded append, and gremlins' per-mutant timeout is the coefficient times
  a measured suite time that includes a cold build: 1.74s on a runner against
  79.77ms locally, so the same mutant gets 104 seconds there rather than 4.8 and
  takes the machine. `scripts/mutate.sh` caps the address space of `go` through
  a PATH shim, not of its own shell, because capping the shell caps gremlins,
  which sizes itself from `NumCPU` and then dies copying the source tree per
  worker. The bound is on the children that run away.
  **Enforced by:** `TestTheMutationSweepBoundsARunawayMutant`.
- **A recording script refuses a profile that names a Jira the rig is not
  serving.** `make dc-up` recreates the compose network and Docker hands it the
  first free subnet, so the container's address depends on what else is running
  that day, and `auth login` leaves an existing context alone by design. For a
  fortnight the throwaway profile named yesterday's container, `auth status`
  reported authenticated for it without contacting Jira, and the first command
  timed out in a way that read as a network failure. `require_rig` in
  `scripts/dc/common.sh` compares the current context's site with the address
  that answers `/status` and refuses with both values side by side, and `up.sh`
  recreates the context on every run and runs the same guard last as its
  post-condition. It also asks the binary to run rather than checking its mode,
  because a build made on the host is executable by mode and cannot exec in
  the container.
  **Enforced by:** `TestTheRigRefusesAProfileThatNamesAnotherAddress`.
- **Every preflight step can fail, and each runs against what changed.**
  `scripts/preflight` exists because the gates that bite were found late: the
  complexity limit by a three-minute `make test`, gofumpt by a twenty-minute
  `make ci`. A preflight step that cannot fail reads exactly like a clean tree,
  and so does one handed an empty package list, so both halves are driven: a
  red staged for each of the six steps is reported by that step alone, and the
  packages it selects are the ones a fixture, an untracked file or `go.mod`
  says changed. A tool that is not installed fails its step rather than
  skipping it. Each tag set checks the changed packages it compiles: one it
  constrains out entirely is passed over, as `./...` passes over it, rather
  than named and refused, which failed three steps on every change to
  `internal/mcp`. The filter keeps a package of nothing but test files, and a
  tagged package's findings under the sets that build it.
  **Enforced by:** `TestEveryPreflightStepCanFail`,
  `TestPreflightChecksThePackagesThatChanged`,
  `TestPreflightChecksATaggedPackageWhereItBuilds`.
- **`scripts/land` merges exactly the commit it waited on, and moves no branch
  it did not switch to.** It asked GitHub for the pull request's head straight
  after pushing a rebase, before GitHub had registered the push, so it waited on
  the head the push replaced, found it green, and handed the merge a head whose
  checks had not started; the ruleset refused it on PRs 197 and 228. It now
  waits on the commit its checkout holds, refuses a checkout holding commits
  origin does not, and merges with `--match-head-commit`, so the server refuses
  any other head. Run from a worktree while the base was checked out in another,
  it discarded the failed switch and pulled the base into the pull request's own
  branch (PR 230); it now says where the base is and leaves both alone.
  **Enforced by:** `TestLandWaitsOnTheHeadItPushed`,
  `TestLandFromAWorktreeLeavesTheBaseWhereItIs`,
  `TestLandRefusesAHeadOriginHasNotSeen`.
- **`scripts/ci-wait` reads a request GitHub failed as no answer, neither red
  nor green.** On 2026-11-05 the check-runs endpoint answered one commit with
  a 500 and an empty body for over ten minutes. gh ran the filter over the
  empty body, ci-wait exited 1, its code for a failed check, with "unexpected
  end of JSON input" and no request or status, and `scripts/land` gave up on
  a green pull request twice. A failed read is now named on stderr with the
  status GitHub answered, the same check runs are read through GraphQL, and
  when both fail the next poll tries again, so an outage that outlasts the
  wait exits 2, the timeout, and never 1. The GraphQL reading is the check
  suites' latest runs, which matched the REST endpoint run for run on four
  commits; the status rollup did not, and leaves out checks a tag starts.
  **Enforced by:** `TestCIWaitReadsAFailedRequestAsNoAnswer`,
  `TestCIWaitTimesOutWhenGitHubNeverAnswers`,
  `TestCIWaitReadsTheRecordedChecks`.
- **A commit on the default branch is refused before it exists.** `main` is
  protected, so the push is refused anyway, but by then the commit has to be
  moved; it happened twice before the guard. The pre-commit hook runs
  `scripts/guard branch` first, the default is read from `origin/HEAD` rather
  than assumed, and a detached HEAD passes, because that is a rebase replaying
  commits.
  **Enforced by:** `TestACommitOnTheDefaultBranchIsRefused`,
  `TestTheDefaultBranchIsTheRemotesNotAName`,
  `TestTheHooksAndTheBuildTargetsCallTheGuards`.
- **No em dash is added to prose, and none already there blocks an edit.**
  CLAUDE.md forbids them in docs, code comments and commit messages, and says
  the hundreds already present stay until their line is edited for another
  reason. So the guard reads added lines only, and only prose: every line of
  a hand-written markdown file and the comment lines of code, never a string
  literal, a generated file or testdata. The commit-msg hook reads the
  message the same way.
  **Enforced by:** `TestAnEmDashIsRefusedOnlyInAddedProse`,
  `TestAnExistingEmDashDoesNotBlockAnEdit`,
  `TestAnEmDashInACommitMessageIsRefused`.
- **A build never replaces a binary made for another machine unless told
  where to build.** In the Linux dev container `bin/` holds the macOS host's
  build, and `make ci` ends in build-all, which replaced all four binaries on
  2026-09-23. Every build target depends on `bin-guard`, which asks the
  existing `bin/jr` to run and refuses on 126, "found but cannot execute"; a
  `BIN` given on the command line is a decision and goes through.
  **Enforced by:** `TestABinaryBuiltElsewhereIsNotReplaced`,
  `TestTheBuildGuardRunsFromMake`.

## Credentials and safety

- **A baseline is compared at the precision it was minted at.** Jira Data
  Center serves `updated` at second precision from the search and millisecond
  precision from the issue endpoint, so a baseline from a listing compared at
  the millisecond can never match and refused every write on that deployment for
  two releases. The token carries its precision and the comparison uses it. The
  test that holds this is only able to fail because the stub truncates its
  search the way the server does: a harness answering both endpoints from one
  value cannot observe them disagreeing, which is how this shipped twice.
  **Enforced by:** `TestABaselineFromASearchStillMatchesTheIssueItDescribes`,
  `TestAListingBaselineWritesAgainstTheIssueEndpoint`,
  `TestAListingBaselineStillRefusesAWriteToAMovedIssue`,
  `TestAnIssueThatMovedAcrossTheSecondIsStillRefused`.

- **A probe's credential reaches the server it belongs to and nothing else.**
  `scripts/probe` replaced a curl wrapper rebuilt by hand in every measuring
  session, one of which put the sandbox token on curl's command line, where
  `ps` shows it to anyone on the machine. The header now reaches curl on
  stdin and never appears in its arguments, the output or `PROBE_LOG`. A path
  with a scheme or a leading `//` names a host and is refused before curl is
  called. The sandbox is a jr context whose host must be an Atlassian Cloud
  one, checked on the host rather than the URL, so no context naming another
  site, production included, gets a request.
  **Enforced by:** `TestAProbeOfTheRigSendsItsTokenOnlyToTheRig`,
  `TestAProbeRefusesAPathThatLeavesTheSite`,
  `TestTheSandboxIsOnlyEverACloudSite`.
- **A write never reports success for something the server discarded.** Jira
  takes a transition that has no screen, carrying a comment, answers 204, and
  drops the comment. Measured on Data Center 10.4.0, where the comment count
  went 0 to 0 across two accepted POSTs while a control comment through
  `issue comment add` landed on the same issue, and on Cloud, 0 to 0 for a
  well-formed document. The transition is refused before it is sent, from the
  field list `expand=transitions.fields` already returns, because a caller who
  asked for a comment and got exit 0 has no way to learn there is no comment. A
  warning would not do: it still exits 0. The refusal is held to what was
  measured in the other direction too: a Data Center transition with a screen
  keeps a comment its field list does not name, and refusing it there was a
  limit the server does not have.
  **Enforced by:** `TestACommentIsRefusedWhereTheTransitionCannotTakeOne`,
  `TestACommentIsAcceptedWhereTheScreenTakesOne`,
  `TestADataCenterScreenKeepsACommentItDoesNotList`.
- **`--dry-run` sends no write, in any mode.** Declaring the flag is not the
  promise. `TestMutatingCommandsAreSafeByConstruction` checks the declaration,
  and on 2026-10-01 `issue edit`, `issue move` and `issue assign` all declared
  it and, beside `--apply`, ran the plan and wrote every row at exit 0, because
  each dispatched the apply before anything read the flag. The pair is refused
  now. Every mutating command the flag sweep can drive is run under `--dry-run`
  with each of its flags at every probe value, on both deployments, and fails on
  any request that writes. An apply needs a real plan, which no probe value is,
  so a command declaring `--apply` has to name the test that drives one, and a
  command the sweep cannot drive names the test that covers it instead.
  **Enforced by:** `TestADryRunSendsNoWrite`, `TestTheDryRunSweepCanFail`,
  `TestADryRunOfAnApplySendsNothing`, `TestUploadDryRunPrintsNoFileContents`,
  `TestDryRunSendsNothing`.
- **Every body this tool sends is encoded for the deployment it is going to.**
  Cloud stores documents and refuses a string where a comment body belongs;
  Data Center stores wiki markup and refuses a document. `bodyValue` is the one
  place that decides, and a request builder that bypassed it shipped a string to
  Cloud for the life of `issue move --comment`, which therefore never once
  worked there.
  **Enforced by:** `TestATransitionCommentIsADocumentOnCloudAndAStringOnDataCenter`.

- **A plan carries intent, and never a request.** `--apply` reads a key, a
  baseline and an idempotency key, then rebuilds every request through the same
  builder the single-issue edit uses. Nothing in the file becomes a method, a
  path or a body, so the worst a hostile or corrupt plan achieves is a
  `jr`-shaped edit to an issue whose key `ParseKey` accepted. This is the first
  document reader in the tree, and what it accepts becomes a write sent with the
  caller's credential, which is why the bound is asserted rather than assumed.
  **Enforced by:** `TestAPlanCannotNameSomethingThatIsNotAnIssue`,
  `FuzzParsePlanAcceptsOnlyWhatIsSafeToApply`, `TestAPlanThisToolDidNotWriteIsRefused`.
- **Re-running an apply sends nothing for a row that already landed.** Each row
  claims the ledger under the idempotency key the plan recorded, so a resume
  needs no flag: an idempotency key means "do this at most once", and honouring
  it only when asked would make the default the duplicate. The second half of
  the pair matters as much as the first, because a skip that happened for any
  other reason would look identical: the same plan against a *fresh* ledger
  re-applies every row.
  **Enforced by:** `TestReapplyingAPlanSkipsWhatAlreadyLanded`,
  `TestAFreshLedgerReappliesEverything`.
- **A failing row does not stop an apply, and every row is attempted.** A stale
  row is refused with nothing sent and the rest still apply, which is what lets
  a forty-row sweep survive one person touching one ticket. The document reports
  each row's outcome and the exit is the cause's own. Deliberately the opposite
  of `epic add`, which stops at the first failure: that moves a set into an epic
  as one operation, and a plan is a batch of independent edits.
  **Enforced by:** `TestAStaleRowFailsAndTheRunGoesOn`,
  `TestASystemicFailureDecidesTheExitOverAStaleRow`.

- **A baseline from a listing is the baseline a fetch would have minted.**
  `issue get` always reports a `precondition`, and `issue list --precondition`
  reports one per row; both are minted from the `updated` the server sent, so
  the two are the same value for the same version of the same issue. If they
  diverged, the flag would cost bytes and still leave a caller fetching per row
  to get a token the write verbs accept, and a token refused for the wrong
  reason reads exactly like an issue somebody else changed.
  **Enforced by:** `TestAListedBaselineIsTheOneGetWouldHaveMinted`,
  `TestABaselineFromAListingWrites`, `TestABaselineFromAListingRefusesAStaleWrite`.
- **An empty `--if-unchanged` is refused, not read as an absent flag.** The two
  are the same string once the value reaches the command and they are opposite
  requests: one caller asked for a guarantee and has no baseline to check
  against, the other asked for no guarantee. A row for an issue with no
  `updated` carries no token, so a shell loop over
  `issue list --precondition` produces the empty value without anybody typing
  it, and writing unconditionally there means the caller believes a check ran
  when none did.
  **Enforced by:** `TestAnEmptyPreconditionIsRefusedRatherThanIgnored`,
  `TestOmittingThePreconditionStillWrites`.

- **Certificate verification cannot be turned off, by any surface.** A private
  CA is trusted with `--ca-bundle` and mTLS is answered with a client
  certificate; skipping verification is not one of the legitimate needs, and
  every tool that has shipped an `--insecure` has it in a wiki page somewhere as
  the standard fix for a certificate problem. None of the header redaction, the
  off-site URL refusal, or the relative-path rule survives a connection nobody
  verified. Checked three ways, because there are three ways to reintroduce it:
  a flag, an environment variable, and one line in a `tls.Config` literal.
  **Enforced by:** `TestNothingCanDisableCertificateVerification`.
- **A TLS setting that was named is used or refused, never ignored.** A CA
  bundle that cannot be read fails the invocation rather than falling back to
  the system roots, because the fallback produces the same verification error
  the caller was trying to fix with nothing saying the file was never read. The
  same holds for the recorder, which is built before the site's TLS settings are
  known and is re-pointed at the configured chain rather than dialling around
  it.
  **Enforced by:** `TestABundleThatCannotBeReadIsRefusedRatherThanIgnored`,
  `TestARecordingRunStillGoesThroughTheConfiguredChain`.
- **Never log an Authorization, Cookie, or Proxy-Authorization header.**
  Redaction happens when a `transport.Event` is built, not when it is formatted,
  so a credential never reaches a Tracer and no future formatter can leak one.
  URLs count: userinfo and credential-shaped query params are redacted too, and a
  `*url.Error` is never printed raw.
  **Enforced by:** `TestTokenNeverReachesDebugOutput`.
- **A write is not sent again after an upstream error, key or no key.** A POST
  that got a 503 may have been processed before the failure, and resending it is
  how one `issue create` becomes two issues. Only a 429, refused before
  processing, or a request marked `Idempotent` because a second sending has the
  effect of one (a query sent as a POST), is resent. Holding an idempotency key
  was an exemption until 2026-10-01, when one keyed create answered 503 after
  Jira made the issue made a second: the ledger guards a second run of the
  command, and a retry inside one never asks it. Every test that drove a keyed
  write ran with retries off, so a sweep now drives every mutating command at
  the default budget against a server that applies a write and then answers 503.
  **Enforced by:** `TestPostIsNotReplayedAfterAnUpstreamError`,
  `TestPostIsReplayedAfterRateLimiting`, `TestAnIdempotentPostIsRetried`,
  `TestAWriteJiraMayHaveAppliedIsNotSentTwice`, `TestTheReplaySweepCanFail`,
  `TestAKeyedCreateJiraMayHaveMadeIsNotSentAgain`,
  `TestAKeyedMoveJiraMayHaveAppliedIsNotSentAgain`,
  `TestAnApplyRowJiraMayHaveAppliedIsNotSentTwice`.
- **A request the transport may resend changes nothing the second time.** A PUT
  is resent after a 5xx, and so is anything marked `Idempotent`, and the sweep
  above allows it because HTTP does. That holds only while the body is
  set-semantic. A PUT's `fields` replace values outright, which a second sending
  repeats exactly; its `update` block is operations Jira applies one by one,
  and one that appends, `comment: [{add: ...}]`, posts a second comment and
  reports one success. Measured 2026-09-03: a server that applied an edit and
  answered 503 saw it 4 times, exit 0. Every `update` operation a PUT can carry
  is listed with the reason applying it twice lands where once does (today a
  label's `add` and `remove`, labels being a set); the one appending operation
  in the tree, a transition's comment, travels by POST. Every PUT builder is
  driven with every option it has set, filled by reflection so a new option is
  walked without being listed, and the source is read for every function that
  builds a PUT or marks a request `Idempotent`, so a new one is a decision and
  not an accident.
  **Enforced by:** `TestNoReplayedRequestCarriesAnAppendingUpdate`,
  `TestTheUpdateCheckFindsAnAppendingOperation`,
  `TestEveryReplayedRequestIsWalked`.
- **A write whose outcome is unknown is never reported as retryable.** A 5xx, a
  dropped connection or a passed deadline on a write leaves nobody knowing
  whether it happened, and `retryable` true told an agent to send it again. It
  is `OUTCOME_UNKNOWN` at exit 9 with `retryable` false; a read, or a write that
  provably never left this process, keeps its ordinary code.
  **Enforced by:** `TestAWriteAnsweredWithA5xxHasAnUnknownOutcome`,
  `TestAWriteWhoseConnectionDroppedHasAnUnknownOutcome`.
- **An answer that cannot be read to a write Jira accepted is never
  retryable.** Every exit 9 starts retryable, and the writes that decode their
  answer (issue create, comment and worklog add, attachment upload, every
  sprint write) returned the decode error as it came: `MALFORMED_SPRINT` said
  "the write succeeded" with `retryable` true, and a `MALFORMED_TIMESTAMP` on a
  created comment said to correct the date in Jira. Each now goes through
  `errs.Landed`, which clears `retryable`, leads the message with what was done
  and replaces the remedy with where to read it. An unkeyed create still notes
  the ledger, so the retry most likely to follow hears `POSSIBLE_DUPLICATE`.
  **Enforced by:** `TestAnAnswerAfterAnAcceptedWriteIsNeverRetryable`,
  `TestACreateWhoseAnswerNamesNoIssueIsNotRetryable`,
  `TestASprintWriteWhoseAnswerCannotBeReadIsNotRetryable`.
- **A delete whose resend finds nothing is not reported as missing.** The
  transport sends a DELETE again after a 5xx or a dropped connection, as HTTP
  allows, and Cloud answers a second delete of an issue, a comment, a worklog
  or a link with 404 (measured 2026-11-05). So a delete Jira did behind a proxy
  that answered 503 was `NOT_FOUND`, exit 5, telling the caller that what they
  named did not exist, from the run that removed it. A 404 on a DELETE after
  an attempt Jira may have carried out is `OUTCOME_UNKNOWN`; after a 429 or a
  failed dial, which prove nothing was done, and on a PUT, which removes
  nothing, it is still `NOT_FOUND`. The replay sweep's fake answered every
  resend 200, which no resent delete gets, so the path could not run in it; it
  now answers a resent delete the way Cloud did.
  **Enforced by:** `TestADeleteFoundGoneOnItsResendHasAnUnknownOutcome`,
  `TestADeleteWhoseDialFailedReadsItsNotFound`,
  `TestAWriteJiraMayHaveAppliedIsNotSentTwice`.
- **A retry this client declines to make is traced as a decision.** The rule
  above was enforced by a test that counts requests, which passes whether or not
  anything says why the count is one. It was one: `shouldRetry` built the reason
  on every non-idempotent 5xx and `settle` traced it only when the request was
  still retryable, which is exactly when that reason is not the one. So the
  decision that stops one `issue create` becoming two left a `--debug` trace
  identical to a run where the policy was never consulted. It holds on both
  paths that end an exchange, a status that will not be replayed and a
  connection that dropped, because `traceNotRetried` is one function and two
  copies of it would be two places for the rule to stop being true. A plain 4xx
  and a cancelled context still trace nothing, because neither is a decision
  this client made.
  **Enforced by:** `TestTheRefusalToReplayAPostIsTraced`,
  `TestTheRefusalToReplayAPostAfterADroppedConnectionIsTraced`,
  `TestAPlain4xxTracesNoRetryReason`.
- **A wait this client shortens says what it was asked for.** `Retry-After` is
  capped at 30 seconds so one command cannot become an hour-long hang, which
  means a server asking for an hour is retried 120 times sooner than it
  instructed, which keeps a throttle alive and spends `--max-requests` doing it.
  The cap stays; being silent about it does not. The trace carries the server's
  number beside the honoured one whenever the two differ, and only then.
  **Enforced by:** `TestACappedRetryAfterSaysWhatTheServerAsked`,
  `TestAnHonouredRetryAfterIsNotReportedTwice`, `TestRetryAfterIsCapped`.
- **A request path is relative, never absolute.** An absolute path would let a
  server-supplied value redirect the request, and the credential, to another
  host.
  **Enforced by:** `TestAbsolutePathIsRefused`, `TestRelativeDoesNotEchoTheURL`.
- **A credential never reaches the config file.** `config.toml` holds a
  credential reference; the store is a separate file under the state directory
  at mode 0600, and is refused on read if it is wider. On Windows, where a mode
  means nothing, it is written with a DACL granting the current user alone and
  refused on read if it lets in anybody but the user, SYSTEM or Administrators.
  The config is meant to be hand-edited and kept in a dotfiles repository.
  **Enforced by:** `TestConfigNeverHoldsACredential`, `TestConfigFileNeverContainsACredential`,
  `TestOverlyOpenStoreIsRefused`, `TestTheStoreIsPrivateToItsUserOnWindows`,
  `TestAStoreOthersCanOpenIsRefusedOnWindows`.
- **A context's credential goes to the context's site and nowhere else.**
  `context create --credential` names the stored entry a context sends, and
  until it was read (it was stored, shown back, and ignored) every request
  went out with the site's own entry. A site named by `--site` or `JIRA_SITE`
  that is not the context's gets its own host's entry or `NO_CREDENTIALS`,
  never the one the context names: an entry stored for one Jira is not sent to
  another because the context naming it was selected while pointing
  elsewhere. `auth status`, `auth token` and `doctor` read the same key a
  request does.
  **Enforced by:** `TestAContextSendsTheCredentialItNames`.
- **`auth.Secret` does not stringify.** It has `String` and `Format` methods so
  `%v`, `%s`, and `%q` all print `REDACTED`. `Reveal()` is the only way out, and
  it is greppable, so every place a credential can escape is one search away.
  **Enforced by:** `TestSecretDoesNotPrintItself`, `TestAuthStatusNeverRevealsTheToken`.
- **A token is read from stdin or a file, never a flag value.** An argument
  lands in the shell history and the process list. `JIRA_API_TOKEN` and `.netrc`
  work with no login step at all.
  **Enforced by:** `TestLoginRejectsEmptyStdin`, `TestEnvProvider`, `TestNetrcFormats`.
- **Nothing ever blocks on input silently, and nothing blocks in a build with no
  human.** Only the `prompt` tag may ask, with echo off; the agent, reader, and
  ci builds have no prompt compiled in and refuse with the alternatives.
  `--token-stdin`, `--token-file`, and the environment always work.
  **Enforced by:** `TestLoginPromptsOnATerminal`, `TestTokenStdinAtATerminalAlsoPrompts`.
- **Input a command accepted is never quietly forgotten.** `auth login --site X`
  makes a context for a site no context names, because storing a credential for
  a site and then answering "no site configured", or `UNKNOWN_CONTEXT`, is the
  tool ignoring what it was told. Until issue 206 that was zero contexts only,
  and a login to a second site reported `authenticated="true"` and made
  nothing a `--context` could reach. It never changes the current context and
  never replaces one: a derived name another site's context holds makes nothing
  and warns `CONTEXT_NOT_CREATED`, and a `--context-name` another site's
  context holds is refused before anything is checked or stored.
  **Enforced by:** `TestLoginCreatesTheFirstContext`,
  `TestLoginGivesANewSiteItsOwnContext`, `TestLoginSaysWhenTheNameIsTaken`,
  `TestLoginRefusesAContextNameThatCannotBeHonored`.
- **Read-only is a one-way latch, within an invocation.** `jctx.Resolve` ORs
  `--readonly`, `JIRA_READONLY`, and the context's own flag, so
  `JIRA_READONLY=0` does not clear it; to write, use a context that permits it.
  `context edit --unset readonly` is the deliberate edit that does.
  **Enforced by:** `TestReadOnlyIsAOneWayLatch`, `TestReadOnlyEnvIsGenerous`.
- **A refusal the declaration drives lives with the declaration.**
  `registry.Gate` is the only place `Destructive` becomes "needs `--yes`" and
  `Mutating` becomes "refused in read-only", and every caller of `Command.Run`
  calls it, the CLI and `internal/mcp` alike.
  **Enforced by:** `TestEveryCallerOfACommandGatesIt`, `TestAToolCallHonoursTheReadOnlyLatch`.
- **A gate test asserts the request that must not happen, not the code that says
  it did not.** A refusal arriving after the DELETE carries the same `READ_ONLY`
  as one arriving before it, so the MCP gate tests count `Session.Connect`,
  require zero, and require `Validate` never ran.
  **Enforced by:** `TestAToolCallHonoursTheConfirmationGate`,
  `TestReadOnlyIsNotRelaxedForADryRunOverMCP`.

## Package structure

- **Only `internal/render` encodes output.** Nothing else imports
  `encoding/xml`, `encoding/csv`, or a YAML package.
  **Enforced by:** `TestRenderIsTheOnlyWriterOfOutput`.
- **Only `internal/transport` speaks HTTP.** Nothing else imports `net/http`,
  including for a method constant. Use `transport.MethodGet` and friends.
  **Enforced by:** `TestTransportOwnsHTTP`.
- **Nothing imports `internal/resource/*`** except `cmd`, `internal/mcp`,
  `internal/workflow`, and `internal/commands`, which exists only to
  blank-import resources so their init functions run. Resources never import
  each other.
  **Enforced by:** `TestOnlyTheEdgesImportResources`, `TestResourcesDoNotImportEachOther`.
- **A resource reaches Jira through `registry.Session`**, never by building a
  client. That is what lets it be tested against a recorded fixture with no
  auth, no config, and no network.
  **Enforced by:** `TestEveryPackageThatReachesJiraHasAConversation`.
- **A file no full-tags build compiles imports nothing outside `internal/`.**
  `make vuln` scans once, at `TAGS_FULL`, and the comment justifying that said
  there are no negated build constraints in the tree. There are four, three of
  them shipped, so one pass is not four. The scan is still right, because those
  three are a const, a refusal, and a no-op that reach no dependency and no
  standard-library package, and that is the property this asserts rather than
  the sentence that was wrong. The check also fails if the set empties, because
  then the corrected comment is stale in the other direction.
  **Enforced by:** `TestWhatAFullTagsScanCannotSeeImportsNothing`.

## Keeping this current

Update this document in the same change whenever you:

- add an invariant, which means adding the test that enforces it and citing the
  test here;
- rename a test this document cites, because the gate resolves every name
  against the tree and a rename is what it is built to catch;
- retire an invariant, which means deleting the bullet rather than leaving a
  rule nothing enforces;
- pay off an entry in `unenforced`, which means deleting that entry in the same
  commit as the new citation.

`internal/lint/invariants_test.go` is the gate. It does not check that an
invariant is worth having, or that the test it names is a good one.
