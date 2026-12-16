# Troubleshooting

When something fails, `jr` tells you what happened in a structured error with a
machine-stable `code` and, where there is anything useful to say, a `remedy`.
**Read that first.** This page is for when it is not enough, or when you want to
know why the tool is refusing something it could have guessed at.

- [It will not start](#it-will-not-start)
- [How to read an error](#how-to-read-an-error)
- [Start with `jr doctor`](#start-with-jr-doctor)
- [Nothing works yet](#nothing-works-yet)
- [Authentication](#authentication)
- ["It returned nothing"](#it-returned-nothing)
- [Refusals that look like bugs](#refusals-that-look-like-bugs)
- [Writes](#writes)
- [When it is the network or the server](#when-it-is-the-network-or-the-server)
- [Digging deeper](#digging-deeper)

## It will not start

Everything else on this page assumes a binary that runs. This section is for
when it does not, and the cause is never `jr` itself: it is macOS or Windows
refusing to execute a file it cannot attribute to a signed developer.

### macOS says it cannot check `jr` for malware

The wording depends on the version:

- `Apple could not verify "jr" is free of malware that may harm your Mac or
  compromise your privacy.` on macOS 15 and later.
- `"jr" cannot be opened because the developer cannot be verified.` before that.

Run from a shell, the process is killed as well, so the terminal answers
`zsh: killed  ./jr` and stdout stays empty.

Gatekeeper refuses any executable carrying the `com.apple.quarantine` attribute
that is not signed with an Apple Developer ID and notarized by Apple. Released
`jr` binaries are neither. They are cross-compiled on GitHub's Linux runners,
which hold no Apple signing identity; the `darwin/arm64` binary carries the
ad-hoc signature Go's linker writes, because Apple Silicon will not execute an
unsigned Mach-O at all, and an ad-hoc signature is not a Developer ID.

The attribute is attached by whatever fetched the file, not by the file. Ask it
directly:

```console
$ xattr -l ./jr
com.apple.quarantine: 0083;68b6d41f;Safari;9F2C...
```

A browser sets it. `curl`, `gh`, and `git clone` do not. If your browser expanded
the archive on download, the attribute is on the extracted `jr` as well, which is
the usual way somebody arrives here.

Four fixes, cheapest first.

**Install it with Homebrew**, which fetches with `curl` and so never attaches
the attribute at all:

```console
$ brew install kmoneil/tap/jr
```

**Or fetch the archive without a browser.** Nothing attaches the attribute, and
the attestation says where the archive came from:

```console
$ gh release download --repo kmoneil/jr --pattern 'jr-full_*_darwin_arm64.tar.gz'
$ gh attestation verify jr-full_*_darwin_arm64.tar.gz --repo kmoneil/jr
$ tar xzf jr-full_*_darwin_arm64.tar.gz
$ install jr-full_*/jr ~/.local/bin/jr
```

That verify step answers a better question than notarization does. Notarization
reports that Apple scanned a binary somebody signed; the attestation reports that
this exact archive came out of this workflow, at this commit, in this repository,
and `gh` fails it if a byte moved.

**Or clear the attribute** on a copy you have already satisfied yourself about:

```console
$ xattr -d com.apple.quarantine ./jr
$ ./jr version
```

**Or build from source**, which needs Go 1.26 and produces a binary that was
never downloaded and so was never quarantined:

```console
$ git clone https://github.com/kmoneil/jr && cd jr && make build
```

The GUI route works too: after the first refusal, System Settings, then Privacy
& Security, then **Open Anyway**. It is listed last because it approves one copy
of one file and tells you nothing about where that file came from.

### Windows says it protected your PC

`Microsoft Defender SmartScreen prevented an unrecognized app from starting`,
under **Windows protected your PC**, when `jr.exe` is started from Explorer.

Windows marks a file a browser downloads with the Mark of the Web, an alternate
data stream named `Zone.Identifier`, and extracting a marked zip in Explorer
marks what comes out of it. SmartScreen stops a marked program that no publisher
signed and that it does not recognise, and released `jr.exe` binaries are not
signed: they are cross-compiled on GitHub's Linux runners, which hold no
code-signing certificate. Ask for the mark directly:

```powershell
> Get-Item .\jr.exe -Stream Zone.Identifier
```

Three fixes, cheapest first.

**Install it with Scoop**, or with the PowerShell steps in
[the README](../README.md#without-scoop). Both fetch with PowerShell rather
than a browser, and neither sets the mark:

```powershell
> scoop bucket add kmoneil https://github.com/kmoneil/scoop-bucket
> scoop install kmoneil/jr
```

**Or clear the mark** on a copy you have already satisfied yourself about, which
the attestation is for:

```powershell
> gh attestation verify jr-full_<version>_windows_amd64.zip --repo kmoneil/jr
> Unblock-File .\jr.exe
```

**Or choose More info, then Run anyway**, which approves one copy of one file
and tells you nothing about where that file came from.

**Smart App Control is different.** On a Windows 11 machine with it switched on,
an unsigned program it does not recognise is blocked whether or not it carries
the mark, and it offers no exception for a single program, so `jr` runs there
only with Smart App Control off.

### An antivirus or endpoint agent says the same thing in different words

CrowdStrike, SentinelOne, and Microsoft Defender all flag unsigned Go binaries
on reputation, and none of the fixes above touch that: the quarantine attribute
is Apple's, and the detection is not. The archive's provenance attestation is
the evidence to hand your administrator, along with the release it names. There
is no workaround `jr` can ship for this one.

## How to read an error

```console
$ jr issue get foo
<?xml version="1.0" encoding="UTF-8"?>
<error v="1">
  <code>INVALID_KEY</code>
  <message>...</message>
  <remedy>...</remedy>
  <retryable>false</retryable>
  <exit>2</exit>
  <exit-name>USAGE</exit-name>
</error>
```

Four fields do most of the work:

- **`code`** is stable forever. Branch on it in a script; never parse `message`.
- **`remedy`** is what to do about it, when there is a single sensible answer.
- **`detail`** carries the candidates: the near-miss field names, the flag or
  the verb you probably meant, the transitions the issue actually offers, the
  phrases your site uses for links. A refusal that lists alternatives is usually
  a typo you can fix by reading it, and one that lists none is saying it has
  nothing close rather than that it did not look.
- **`retryable`** is `true` only for `RATE_LIMIT` and `REMOTE`. Everything else
  will fail identically if you run it again. A `REMOTE` error is never
  retryable when a second attempt could apply a write twice:
  `OUTCOME_UNKNOWN`, a write that may already have happened, and an answer
  this tool could not read to a write Jira accepted, whose message starts by
  saying the write was done.

Errors go to **stderr**, in whatever `--format` you asked for, and a failing
command writes **nothing at all** to stdout. So this is always safe:

```console
$ jr issue list --project ENG > out.tsv 2> err.xml
```

## Start with `jr doctor`

One error can only describe the request that failed, and the interesting
failures are the ones where the first request fails and the reason is three
layers below it. A 401 from a Data Center under a context path reads exactly
like a 401 from an expired token, a 401 from a proxy that stripped the header,
and a 401 from a site URL that lost its `/jira` and reached a different
application.

`jr doctor` takes those layers apart. It reports eight checks, in the order they
stack, and every one of them whether it passed or not:

```console
$ jr doctor --format tsv
field   value
@status failed
@checks 8
@failed 1
@skipped        0
config/@status  ok
...
account/@status failed
account/@code   UNAUTHORIZED
```

It needs no credential and no reachable site, and it is in every build,
including `reader` and `ci`. **It exits 0 whenever it ran, whatever it found**,
so branch on the document rather than on `$?`: a non-zero exit means the
diagnostic itself could not run, never that it found something.

Three verdicts:

- **`ok`** means that layer is working. Every check reports one, including the
  ones with nothing to say, because a diagnostic that printed only problems
  could not tell a healthy configuration from a check that never ran.
- **`failed`** means that layer is broken, and the check carries the same
  `code`, `detail`, and `remedy` an ordinary command would have failed with.
  Every code on this page answers a `failed` check too.
- **`skipped`** means the check could not run, and it names the check it was
  waiting on. Eight checks in a stack fail together, so read down the document
  and act on the **first** `failed`: the ones below it are usually the same
  cause counted again.

Worth knowing what each check can tell you that no other command will:

- **site** reports the URL a request actually resolves to, built by the same
  code that builds a request. A base and an endpoint that disagree about a
  context path is the failure that produces an unexplainable 401.
- **transport** reports the proxy in effect, which nobody configured here and
  which comes from `HTTPS_PROXY` and `NO_PROXY`, along with the CA bundle and
  client certificate and where each came from. Once a response has arrived it
  also reports what the connection did: `tls-version`, and `verified-against`
  as `system` or `bundle`. A bundle that is configured and never needed is a
  setting doing nothing, and the summary says so.
- **deployment** says whether the answer came from the probe, from its cache, or
  from `--api-version`. A stale cached answer and a fresh one are different
  claims. `--refresh` forces the probe.
- **account** is the only check that proves the credential works. The probe
  answers anonymously on most instances, so a reachable site says nothing about
  the token.

### `CLOCK_SKEW` — this machine and the site disagree about the time

The one code only `jr doctor` produces. It compares this machine's clock against
the site's own and fails the check at a minute or more apart.

A minute, because a minute is the finest bound JQL has: no operator this tool
can send bisects one. So a machine a minute out asks Jira for a different window
than the one it computed, and the damage is silent. `--since` cursors, `created
>= "-1d"`, and every worklog and changelog window are all evaluated against a
clock that is not this one.

Fix the clock, with NTP or whatever your platform uses, or run from a host whose
clock is right. Nothing in `jr` can compensate for it: a tool that corrected for
skew would be guessing at an offset that changes while it runs.

## Nothing works yet

### `NO_SITE` — no Jira site configured

You have not told `jr` where your Jira is. If you are setting up for the first
time, this is the one to run, because it fixes the credential at the same time:

```console
$ printf '%s' "$TOKEN" | jr auth login \
      --site your-company.atlassian.net \
      --email you@company.com --token-stdin
```

That stores the credential _and_ creates your first context. Setting only a site
gets you past this error and straight into `NO_CREDENTIALS`, which is why the
remedy leads with logging in.

If you already have a credential — `JIRA_API_TOKEN` exported, say — you just
need a site:

```console
$ export JIRA_SITE=your-company.atlassian.net
$ jr issue list --site your-company.atlassian.net
$ jr context create work --site your-company.atlassian.net
```

If a credential is in the store but no context points at it, the error says so
and names the host it already knows about.

### `CONTEXT_NOT_CREATED` / `CONTEXT_NAME_TAKEN`: a second site has no context

Logging in to a site that no context names makes a context for it, named for
the host's first label, and leaves the current context where it was:

```console
$ printf '%s' "$TOKEN" | jr auth login --site other-company.atlassian.net \
      --email you@company.com --token-stdin
$ jr --context other-company issue list --assignee currentUser
```

The first label of a Data Center host is often `jira`, so a second one can
find that name taken by the first. The credential is still stored, no context
is made, and the warning `CONTEXT_NOT_CREATED` names the context holding the
name. Make one under a name of your own, which needs no second login:

```console
$ jr context create second --site jira.second-company.example
```

Or name it at login with `--context-name second`. A `--context-name` that
another site's context already holds is refused with `CONTEXT_NAME_TAKEN`,
exit 2, before the credential is checked or stored, because making it would
replace that context. `jr context list` shows the names in use.

### `NO_CREDENTIALS` — nothing to authenticate with

The `detail` lists every place that was looked in. The order is environment,
then the credential store, then `.netrc`.

```console
$ printf '%s' "$TOKEN" | jr auth login --site your-company.atlassian.net \
      --email you@company.com --token-stdin
```

### `INCOMPLETE_CREDENTIAL` — half a credential

Almost always Cloud with a token and no email. On Cloud a token is paired with
the account email; on Data Center a personal access token stands alone.

```console
$ export JIRA_EMAIL=you@company.com          # Cloud
$ export JIRA_AUTH_SCHEME=bearer             # Data Center PAT, if it is being
                                             # read as basic auth
```

### `STORE_PERMISSIONS` — the credential file is readable by others

The store holds a secret and is refused if anyone but you can read it. The
remedy names the exact path:

```console
$ chmod 600 <path from the error>
```

On Windows it is the file's ACL rather than a mode, and `detail` names every
account it lets in besides you, SYSTEM and Administrators. The remedy removes
what the file inherited and grants you alone; an account `detail` still names
afterwards was granted explicitly, and `icacls <path> /remove <account>` takes
it away:

```console
> icacls "<path from the error>" /inheritance:r /grant:r "<your account>:F"
```

### `UNKNOWN_DEPLOYMENT` — the probe did not recognise the server

`jr` detects Cloud vs Data Center from `/rest/api/2/serverInfo` rather than
letting you declare it, because a wrong guess sends v3 requests to a v2 server
or uses offset pagination against a cursor API. An unrecognised answer is
refused rather than assumed.

Usually this means the URL is not actually a Jira root — a reverse proxy, or a
missing context path. Check what the site resolves to:

```console
$ jr context show
$ curl -s https://<your-site>/rest/api/2/serverInfo | head
```

If your Jira lives under a path, include it in the site:
`--site jira.company.com/jira`.

As a last resort you can skip the probe, though you are then asserting something
the tool would rather verify:

```console
$ jr issue list --api-version 2     # Data Center
$ jr issue list --api-version 3     # Cloud
```

## Authentication

### Exit 4 — credentials missing, invalid, or expired

Find out what `jr` would actually use, and where it came from:

```console
$ jr auth status
```

Then prove the credential works. This is the cheapest real check, because the
deployment probe answers anonymously on most instances and so proves nothing
about your token:

```console
$ jr user me
```

Common causes, in the order they are worth checking:

- **The token expired.** Cloud API tokens can be given an expiry; Data Center
  personal access tokens usually have one by default.
- **Email and token belong to different accounts.** On Cloud they must match.
- **A stale environment variable is winning.** The environment is tried _before_
  the credential store, deliberately, so CI can override a disk config. That
  also means a forgotten `export JIRA_API_TOKEN=` in your shell silently beats
  the credential you just stored — and because the environment is not tied to a
  site, it is sent to whichever one you point at. The failure says so itself
  now: the detail names where the credential came from, and the remedy names
  the precedence. `jr auth status` answers the same question before you hit it.
- **`--email` against Data Center.** Pairing an email with a personal access
  token makes `jr` send Basic, and Data Center wants a bearer token. The token
  is fine; the scheme is wrong. `auth login` now says so when it happens, rather
  than reporting a credential Jira rejected and suggesting it expired.
- **Basic auth is disabled.** Jira Data Center 11 turns HTTP Basic off by
  default and refuses the first request of every run. It has its own code —
  `AUTH_SCHEME_REFUSED`, below — and its own fix, a personal access token.
  `--scheme bearer` names the scheme for a token you already hold; it cannot
  turn a password into one.

### `AUTH_SCHEME_REFUSED` — the instance does not take that kind of credential

```
code: AUTH_SCHEME_REFUSED
detail: GET https://jira.example.com/rest/api/2/serverInfo;
        Basic Authentication has been disabled on this instance.
```

**Jira Data Center 11 disables HTTP Basic by default.** A username and password,
a `.netrc` entry, or `JIRA_API_TOKEN` alongside `JIRA_EMAIL` all authenticate as
Basic, and a default 11.x instance refuses every one of them on the first
request — the deployment probe — before anything else is tried.

Nothing about the account is wrong and no permission change helps. Create a
personal access token instead:

1. In Jira: your avatar → **Profile** → **Personal Access Tokens** → **Create
   token**.
2. Store it as a bearer credential:

```console
$ printf '%s' "$TOKEN" | jr auth login --site https://jira.example.com --token-stdin
```

A token supplied on its own is used as a bearer token; the scheme only needs
naming when a user is also present. `jr auth status` shows which one is in play.

### Exit 6 — authenticated but not allowed

The credential is fine; the account cannot do that. Worth knowing:
`--watcher` and `--voter` are allowed **for yourself only** unless your account
can manage watchers or view voters, which is why they are deliberately not part
of `--involving`.

## "It returned nothing"

### Exit 0 with an empty result

Usually that is an honest "nothing matched" — `jr` goes to some trouble to make
sure an empty result is never a silent failure. A user-valued filter that
resolved to nobody is refused (`UNKNOWN_USER`, exit 2) rather than sent,
precisely because `assignee = "Ada Lovelace"` against Cloud matches nothing and
returns successfully.

**Check the scope first, because the answer is complete within it.** A query is
combined with the context's project, so a `--jql` naming an issue in another
project cannot match:

```console
$ jr context show                  # what project am I scoped to?
$ jr jql explain --jql 'your query here'
$ jr issue list --status Done --explain    # the query those flags compose
```

`jql explain` prints the query that would actually be sent, including the
project scope it would be combined with, which is the fact the result document
used to leave out. A query built from filter flags rather than typed is
explained the same way: `--explain` on the exact invocation you are debugging
prints what it would have sent, without sending anything. Three things now say
it without being asked:

- **An empty collection names its own frame.** `EMPTY_RESULT` on stderr at
  exit 0, in every format, carrying the row count, the scope, and any bound the
  command resolved for you. This is the one to read first, because it fires on
  exactly the result that cannot describe itself. See below.
- Every structured result carries the scope in its envelope:
  `<result kind="issue.list" … project="ENG">`. Absent means no scope was
  applied. TSV has no envelope, which is why `EMPTY_RESULT` exists.
- A `--jql` naming a project the scope excludes produces `SCOPE_MISMATCH` on
  stderr at exit 0. See below.

If neither fires and the result is still empty, the query is wrong, not the
lookup. Remember that repeated flags OR together and different flags AND
together: `--status Done --type Bug` means Done **and** a Bug.

### `EMPTY_RESULT` — what the zero rows were zero of

```console
$ jr issue activity --since 2026-09-02 --user currentUser
at	issue	kind	author	field	time-spent	from	to	body
# stderr: EMPTY_RESULT: 0 events, project=ENG, since=2026-09-02T05:00:00Z, user=<id>
$ echo $?
0
```

Read it as three separate questions, because a wrong answer to any one of them
produces the same empty feed:

- **`project=ENG`.** Was the question meant to be about one project? `issue
  list` and `issue activity` both take `--all-projects`, and when a run used it
  the note reads `scope=none` rather than going quiet, so you can tell a lifted
  scope from an unreported one. A run over several, from a repeated `--project`,
  reads `projects=OPS NET DO`. The key is one Jira knows: a project that does
  not exist is refused as `UNKNOWN_PROJECT` and never reported as empty.
- **`since=...Z`.** Is that the boundary you meant? A bare date is read in the
  **Jira account's** timezone, not your machine's, so `--since 2026-09-02` from
  a laptop five hours west of the account starts at 19:00 the previous evening
  in your terms. Pass a relative offset like `-1d` to name an instant directly.
- **`user=...`.** That is the account `currentUser` or a display name resolved
  to. Events created by an integration are authored by the integration's service
  account, so commit links and build results never match a human's `--user`.

Exit 0 is correct: the query was legal and the answer is honest. The warning
exists because the honest empty answer and the accidentally-narrowed one are the
same bytes.

### `SCOPE_MISMATCH` — the query names a project the scope excludes

```console
$ jr issue list --jql 'key = OPS-208'      # context project is ENG
```

```xml
<warning v="1">
  <code>SCOPE_MISMATCH</code>
  <message>--jql selects project OPS, and the scope is ENG, so those rows cannot be returned; use --all-projects or --project to widen it</message>
</warning>
```

Exit 0, and the rows that did match still come back. The query is legal: `jr`
ANDs your fragment with the context's project, so `project = ENG AND (key =
OPS-208)` is a query that cannot match by construction. Three ways out:

- `--all-projects`, on the commands that have it, lifts the scope entirely.
- `--project OPS` names the scope you meant for one invocation, and
  `--project ENG --project OPS` names both. The warning then compares against
  the whole set.
- `jr context edit <name> --project OPS`, or `--unset project`, changes it for
  good.

It fires only on positive selection. `project != OPS` names a project without
asking for it and stays quiet, and so does a project key inside a string value,
because the fragment is read as tokens rather than searched.

One case it gets wrong: a **renamed** project key still resolves on the server,
so `key = OLD-1` against a scope of `NEW` warns and the query would in fact have
matched. Closing that would cost a request on every `--jql`, so it is a warning
you can ignore rather than a refusal you cannot.

### `JQL_NOT_UNDERSTOOD`: Jira does not understand the query

```console
$ jr issue list --jql 'nosuchfield = 1'
code: JQL_NOT_UNDERSTOOD
message: Jira does not understand this query, and would answer it with no rows
detail: Field 'nosuchfield' does not exist or you do not have permission to view it.
```

The `detail` is Jira's own message, unedited, because it names the field or the
value and carries the position.

This refusal exists because Cloud's search endpoint answers a query it knows is
meaningless with HTTP 200 and no rows. Without the check, a typo inside `--jql`
came back complete, exit 0, and empty, which reads exactly like an honest
"nothing matched". So the query is checked before the command runs.

**A warning refuses too.** `--jql 'assignee = "nobody-xyz"'` is valid JQL naming
a user who does not exist; Jira reports that as a warning and would answer with
no rows. It is refused for the same reason `--assignee nobody-xyz` is refused,
so both spellings of the same mistake behave the same way.

If the query is right and you want the answer anyway, the check is the only
thing between you and it: fix the value, or ask a question that does not name
something the site does not have. To see the verdict on its own:

```console
$ jr jql validate --jql 'your query here'
```

**A project key can be a reserved word, and then it has to be quoted.**

```console
$ jr issue list --jql 'project in (GO)'
code: JQL_NOT_UNDERSTOOD
detail: Error in the JQL Query: 'GO' is a reserved JQL word. You must surround
        it in quotation marks to use it in a query. (line 1, character 13)
```

`GO` is on Atlassian's reserved word list, and so are `TRANS`, `IN`, `IS`,
`NOT`, `OR` and 172 others. The detail is Jira's own message: it names the
offending word, which is the useful half, and leaves out the fix. Quote the key
and the same question is answered:

```console
$ jr issue list --jql 'project in ("GO")'
key     status  assignee        updated              summary
GO-1    To Do   Ada Lovelace    2026-09-04T19:06:28Z reserved key probe
```

This only reaches a query you wrote. Every fragment the tool builds goes through
the JQL builder, which quotes every value unconditionally, so `--project GO`
works whatever the key is called:

```console
$ jr jql explain --jql 'status is not EMPTY' --project GO
query   project = "GO" AND (status is not EMPTY) ORDER BY issuekey DESC
```

**Several projects do not need a hand-written `project in (...)` at all.**
Repeat `--project` on `issue list`, `issue activity` or `issue changes`, and the
set is built and quoted for you:

```console
$ jr issue list --project OPS --project NET --project GO --updated-after -3d
$ jr jql explain --jql 'status is not EMPTY' --project OPS --project GO
query   project IN ("OPS", "GO") AND (status is not EMPTY) ORDER BY issuekey DESC
```

The envelope then names the set (`projects="OPS NET GO"`), which the
`--all-projects --jql 'project in (...)'` spelling cannot, and
`SCOPE_MISMATCH` has a scope to compare your `--jql` against.

### `PROJECT_REPEATED`: `--project` twice on a command that reads one project

```console
$ jr board list --project OPS --project NET
# exit 2: --project was given 2 times, and this command reads one project
```

`--project` is a global flag, so every command parses a second one. Only the
commands whose answer is a union over projects take it: `issue list`, `issue
activity`, `issue changes` and `jql explain`. `jr schema <command>` reports
`repeatable="true"` on `--project` for exactly those. Everywhere else a repeat
is refused before any request. It used to be accepted and the last key won
silently, so a command that printed one project's boards for a question about
two looked like a complete answer. Run the command once per project, or use one
of the four that take a set.

### `UNKNOWN_PROJECT`: the project scope names a project Jira does not know

```console
$ jr issue list --project OPS --project NTE
# exit 5
# detail: The value 'NTE' does not exist for the field 'project'.
$ jr issue list --project NTE
# exit 5, the same detail, and nothing on stdout
```

Jira Cloud's search leaves an unknown key out of `project in (...)` and answers
with the rest, so without this check a mistyped key in a set would contribute
nothing and the result would read as the union you asked for. `jr` asks Jira
about the set before searching, which costs one request and only when there are
two or more keys. A project you cannot browse is refused in the same words as
one that does not exist, because Jira does not tell the two apart. `jr project
list` shows the keys this credential can reach.

One project is asked about too, afterwards and only if it has to be. Jira
Cloud answers a search over a project it has never heard of with no rows, which
is what it says of a real project with nothing in it, and that used to reach you
as `EMPTY_RESULT: 0 issues, project=NTE` at exit 0. Now `issue list`, `issue
activity` and `issue changes` ask Jira about the project when no issue comes
back, and refuse when it is not there. A project that is there and holds
nothing that matches is still an empty result at exit 0.

If you typed no `--project`, the key came from `JIRA_PROJECT` or from the
context: `jr context show` prints the project in effect, and a context whose
project was deleted or renamed is the usual cause. The question costs one
request, so `--max-requests 1` over a project that answers empty stops at the
budget. On Data Center Jira refuses the search itself, as `BAD_REQUEST` with the
same sentence.

An archived project on Data Center is not caught. Jira answers a search over it
with no rows, whatever it holds, and that reaches you as `EMPTY_RESULT` at exit
0. If a project you expected issues from reports none, check that `jr project
list` still shows it.

One thing this does not catch, on Cloud only: the operand of a `WAS`,
`CHANGED TO`, or `CHANGED FROM` predicate. `--jql 'status was "NoSuchStatus"'`
is checked by neither of Cloud's endpoints and still returns an empty result
there. Data Center refuses it.

### `UNKNOWN_LABEL`, a warning rather than an error

Labels are the one filter value nothing on the server validates. A status or an
issue type that does not exist comes back as a 400 naming it; a label that does
not exist is a legal query, and the answer is an honest, empty, complete result
with exit 0. That is indistinguishable from asking for a real label on a day
nothing carries it, so `jr` checks the label and says so:

```console
$ jr issue list --label regresion
<warning v="1">
  <code>UNKNOWN_LABEL</code>
  <message>no issue on this site carries the label "regresion"</message>
</warning>
key	status	assignee	updated	summary
```

Nothing is refused: the query runs, the exit is 0, and stdout is unchanged.

Two things it does not mean. **Silence is not a promise that the label will
match here**, because the check is site-wide, and a label alive in a project
this query does not cover produces no warning and no rows. And **a site that cannot answer
the check gets no warning either**: where the route is absent, the site reports
no labels at all, or the request fails, `jr` says nothing rather than guessing.
If you want to know why a label query is empty and no warning appeared, look
at the scope first: `--project`, and any `--status` or date filter alongside
it.

### Exit 3 — a truncated result

**Not an error.** The rows you got are real; there were more. The default limit
is 50.

```console
$ jr issue list --project ENG --limit all      # everything
$ jr issue list --project ENG --limit 500      # a bigger bound
$ jr issue list --page-token <token from the warning>   # resume
```

Where the command knows how many rows the whole answer held, the warning says so
as `total`, beside the `count` it wrote. `issue activity`, `issue changes` and
most other lists read their whole set before `--limit` applies, so raising the
limit to that number gets all of them for no more requests than the run just
made:

```console
$ jr issue activity --since -7d --limit 10
# stderr: RESULT_TRUNCATED, count: 10, total: 347, remedy: raise --limit, or
#         use --limit all
```

`issue list` on Data Center carries the count its search gave, so `count: 100`
beside `total: 104` is one more page, and beside `total: 5000` it is a question
to narrow. A warning with no `total` means the number is not known: `issue list`
on Cloud, whose search counts nothing, `user list`, `issue history` on Cloud,
and a feed the request budget stopped.

Under `--sort`, `issue list` also says where in that order it stopped: `sort`,
`order`, and `reached`, the sort field's value on the last row written.

```console
$ jr issue list --updated-after -3d --sort updated --order desc --limit 100
# stderr: RESULT_TRUNCATED, count: 100, sort: updated, order: desc,
#         reached: 2026-05-09T14:20:00Z, remedy: resume with --page-token, ...
```

Every issue updated after that second was written, and issues updated within it
may continue on the next page. Report the window the rows cover, not the one the
command asked for, or resume with the token to cover the rest.

If a script inherited a failure from this, it is checking `$?` without treating
3 as a success — see [recipes.md](recipes.md#scripting-and-ci).

When the `remedy` names `--max-requests`, the budget stopped the run, not the
limit. Ask what the whole run costs before picking a bigger one:

```console
$ jr issue list --project ENG --limit all --explain-cost
# stdout: <cost requests="14" approximate="false" ...>
$ jr issue list --project ENG --limit all --max-requests 14
# stderr: REQUESTS_SPENT: 14 of 14 requests spent, retries included
```

`--explain-cost` runs validation and one count, and no page. On Cloud the
count is an estimate and the answer says `approximate="true"`; leave room
above it, and above the retries a sick site will cost.

**Exit 3 has a second meaning, and the warning's `remedy` tells them apart.**
Everything above is the first one: the rows ran out against a bound. The other is
that every row is present and a container *inside* one was clipped by the server.
`jr issue activity` reports this when Cloud returns the newest twenty comments of
a longer thread, or when an issue's changelog holds more than the hundred saves
one further request reads, and something inside the window could be among what
is missing. A thread whose newest twenty already reach back before `--since` is
not reported: what Cloud left out is older than the window. There is nothing to
resume and nothing to raise, and the warning names each issue and the command
that reads the clipped source whole:

```console
$ jr issue activity --since -7d
# stderr: RESULT_TRUNCATED, element: event,
#         clipped/source/@issue: ENG-412, clipped/source/@name: comments,
#         clipped/source/@count: 20, clipped/source/@total: 50,
#         clipped/source/@read: jr issue comment list ENG-412 --limit all
$ jr issue comment list ENG-412 --limit all   # the read the warning gave
```

The issue named may be in none of the rows. Rows are events that passed
`--user` and `--kind`, and a thread can be clipped on an issue where none did.

`issue activity` has no `--page-token` and never will: an event feed is merged
and sorted from three projections across every candidate issue, so an offset into
the result would not describe a place any request could start from. Read the
`remedy`, which is per-error and always right, rather than the generic advice for
exit 3, which cannot be right for every command at once.

### `UNCONSTRAINED_QUERY`: `--limit all` or `--count` with no filter

Refused, because it would page until it had every issue in every project your
credential can see, which on a Data Center instance with a long-lived account is
a great deal more than people expect. The default bound of 50 is what makes an
unfiltered query harmless, so only the pairing is refused. `--count` is refused
on the same terms: on Cloud it reads every match to count them.

```console
$ jr issue list --limit all --project ENG      # scope it
$ jr issue list --limit all --all-projects     # or mean it
$ jr issue list --count --all-projects         # the same for a count
```

### `REQUEST_BUDGET_EXCEEDED` with nothing on stdout, from `--count`

On Cloud, `--count` reads every match, a request per hundred, because Cloud's
only count is an estimate. A walk `--max-requests` cuts short writes no number,
since part of a count looks exactly like a whole one. Size it first and give it
the budget:

```console
$ jr issue list --limit all --explain-cost     # what the walk costs
$ jr --max-requests 40 issue list --count      # then that, or more
```

### `EMPTY_QUERY`: a search with nothing to search for

`jr user list ""`, or `jr project list --match ""`. Blank text matches
everything, so the answer would be the whole directory or the whole catalogue
presented as if it had been filtered, which is what `--match "$TEAM"` prints
when `TEAM` is unset. Give it some text, or leave the filter out:

```console
$ jr project list --match network
$ jr project list --limit all
```

### `SWEEP_TOO_LARGE`: an activity sweep bigger than you asked to pay for

`jr issue activity` reads every issue updated in the window, with all of its
changelog, comments and worklogs, before `--user`, `--kind` or the field filters
discard anything. So the cost follows everybody's activity rather than yours: a
week across a whole instance can be sixty pages and several minutes. One request
counts the candidates first, and past ten pages the run is refused before any of
them is read:

```console
$ jr issue activity --since -7d --user currentUser --all-projects
# stderr: SWEEP_TOO_LARGE: issue activity would read 5873 candidate issues, at
#         least 60 search requests, and it spends at most 10 without
#         --max-requests
```

Narrowing the candidates is almost always the better answer:

```console
$ jr issue activity --since -7d --user currentUser                  # the context's project
$ jr issue activity --since -1d --user currentUser --all-projects   # a shorter window
$ jr issue activity --since -7d --user currentUser --all-projects \
    --jql 'assignee = currentUser() OR reporter = currentUser() OR creator = currentUser() OR worklogAuthor = currentUser() OR status changed by currentUser()'
```

The third is the person's involvement: the fields `issue list --involving`
covers, plus the transitions they made. It misses a comment, or a change to a
field other than status, on an issue they are not otherwise tied to, because
JQL cannot search either. When `--user` is given and `--jql` is not, the
refusal's `remedy` spells this clause for that person, ready to paste.

When the whole sweep is what you want, pass the number the `remedy` names:

```console
$ jr --max-requests 63 issue activity --since -7d --user currentUser --all-projects
```

That number is a floor. An issue holding more than twenty worklogs costs one
request more, so an accepted sweep can still stop at exit 3, and the feed has no
resume token. A `--max-requests` below the floor is refused the same way rather
than run to a partial feed.

### "Today" is not my today

Nothing is broken and the result is complete. Jira evaluates every date you send
in the timezone on **the Jira account's profile** — not UTC, and not your
machine's clock, which the server never learns.

```console
$ jr user me
# <timezone>America/Chicago</timezone>
```

If that is not your zone, `--created-after startOfDay()` does not mean your
midnight. For an account on `America/Chicago` in August, `startOfDay()` is
05:00Z, so "created today" quietly starts five hours late and still reports
`complete="true"` at exit 0.

The same applies to a bare literal: `--created-after "2026-08-10 00:00"` is
midnight _there_, not here.

To mean your own day, send your midnight as an RFC 3339 instant with your own
offset on it. `jr` converts it into the account's zone, so you do not need to
know what that zone is:

```console
# midnight where you are, as an instant
$ jr issue list --created-after "$(TZ=Pacific/Auckland date -d 'today 00:00' -Iseconds)"
```

A timestamp `jr` printed works the same way, pasted straight back into any date
flag: `--updated-after 2026-05-12T09:00:30Z`.

`startOfWeek()` and friends are passed through rather than computed here on
purpose — they carry Jira's own notion of when a week begins, which a converted
instant does not. The exception is `jr issue activity`, which compares dates
itself and therefore refuses a function rather than passing it through: see
`UNBOUNDABLE_DATE` below.

### `DATE_ROUNDED`, a window one minute wider than asked

JQL bounds a date to a minute of the Jira account's clock, and almost every
timestamp `jr` prints carries seconds. So an instant on a date flag of
`jr issue list` is moved outward to the minute, down for an `-after` flag and up
for a `-before`, and the warning names exactly what was sent:

```console
$ jr issue list --updated-after 2026-05-12T09:00:30Z
<warning v="1">
  <code>DATE_ROUNDED</code>
  <message>--updated-after 2026-05-12T09:00:30Z was sent as "2026-05-12 11:00" in Europe/Berlin, which is 2026-05-12T09:00:00Z, 30s earlier: JQL bounds a date to a minute of the account's clock</message>
</warning>
key	status	assignee	updated	summary
```

Nothing is refused and the exit is 0. The answer holds every issue the instant
asked for, plus any updated in the thirty seconds before it, and those carry
their own `updated` if you need to drop them. An instant already on the minute,
`2026-05-12T09:00:00Z`, is sent exactly and nothing is said.

On the night the account's clock goes back, a minute in the repeated hour names
two instants, and the bound moves on to one that does not, up to two hours
further; the message says so. `jr issue activity` never writes this warning: it
holds each event to the instant itself, so nothing in its answer moves.

## Refusals that look like bugs

Most of these are the tool declining to guess. The pattern is the same
throughout: if a request cannot be honored exactly, it fails.

### `INVALID_BODY_CHARS` / `BODY_CHARS_AND_NO_BODY` / `BODY_CHARS_AND_RAW_BODY`

`issue activity --body-chars N` keeps the first N characters of each body, so
N has to be at least 1; to drop bodies altogether, `--no-body` is the flag.
The two together are two answers to one question, and the command will not
pick one. `--raw-body` is refused beside it on both deployments, because an
ADF document cut short is not a document. Bound the markdown instead:

```console
$ jr issue activity --since -1d --body-chars 120
```

### `ADF_UNREPRESENTABLE`

A Cloud body holds something markdown cannot represent (highlighted text, an
underline, a layout, a merged table cell) and the command had nowhere to put
the document instead. Exit 2. There are two such places.

The first is a TSV collection that writes bodies as a column: `issue comment
list`, `issue worklog list` and `issue activity` by default, and `issue list`
with `--field description`. A column holds text and nothing else, so a document
there would be read as markdown. (`issue list --with-comments` under TSV is not
one of them: a row carries its thread as two numbers and no comment body, so a
comment's body never refuses the row.) Ask for a format that
carries each body's `format` beside it, and that body comes back as the document
Jira sent while every other body stays markdown:

```console
$ jr issue comment list ENG-1
# → ADF_UNREPRESENTABLE: the document contains highlighted text, which markdown
#   cannot represent (at doc > paragraph > text)
$ jr issue comment list ENG-1 --format json
```

The second is `issue activity --body-chars`, because a document cut short is
not a document. Drop the bound for that run.

If what it names is a mark (highlighted text, an underline, superscript), and
losing it is acceptable, `--lossy-body` converts the body with the mark dropped,
in a TSV column and under `--body-chars` too. See `BODY_MARKS_DROPPED` below.

```console
$ jr issue comment list ENG-1 --lossy-body
```

`issue get` and every other single-record read do not refuse: see
`BODY_KEPT_AS_ADF` below.

### `BODY_KEPT_AS_ADF`

A warning, not an error. The read answered and the exit is 0.

One body held something markdown cannot represent, so it is reported as the
document Jira sent, with `format="adf"` on the element, instead of as markdown.
The warning names which body, the construct and where it sits; there is one per
body written:

```console
$ jr issue get ENG-1
# → BODY_KEPT_AS_ADF: the description of ENG-1 is reported as the document
#   Jira sent, format="adf": the document contains highlighted text, which
#   markdown cannot represent, at doc > paragraph > text
```

Nothing in the record is approximated, and nothing else in it changes. A script
that renders bodies should branch on the `format` attribute, not on whether this
warning appeared. `--raw-body` reports every body as the document and warns
about none.

When the construct is a mark and you would rather read markdown without it,
pass `--lossy-body`. Coloured text is not such a construct: it is written as
`{color:#0747a6}text{color}`, so an issue template's coloured headings come
back as markdown without the flag.

### `BODY_MARKS_DROPPED`

A warning, not an error, and only ever under `--lossy-body`. The body is
markdown with marks markdown cannot hold dropped, and its element says
`lossy="true"`. The warning names the body, the marks by their ADF type with
how many of each, and where the first sat:

```console
$ jr issue get ENG-1 --lossy-body
# → BODY_MARKS_DROPPED: the description of ENG-1 is markdown without the marks
#   markdown cannot hold, lossy="true": dropped backgroundColor x3, the first at
#   doc > paragraph > text
```

The text is all there; what is gone is how it looked. Do not write a lossy body
back to Jira unless losing the highlight is what you mean: read the issue again
without the flag, or with `--raw-body`, for a copy.

### `LOSSY_BODY_AND_RAW_BODY`

`--raw-body` asks for every body as the document Jira sent and `--lossy-body`
for markdown that is not, so the two together cannot both be honoured. Exit 2,
before any request. Pass the one you mean.

### `MARKDOWN_UNSUPPORTED`

`--body-format markdown` was given something the supported subset cannot store
in Jira Cloud. Exit 2, before any request. The message names the construct and
`detail` the line it is on. Rewrite that line, or send the body with
`--body-format text` to store the characters as typed.

Coloured text is spelled `{color:#0747a6}text{color}`, and a typo in it is
refused rather than sent as its characters:

```console
$ jr issue edit ENG-1 --body-format markdown \
    --description '### {color:red}User Story{color}'
# → MARKDOWN_UNSUPPORTED: this markdown holds the colour "red", which Jira has
#   no way to store (line 1)
$ jr issue edit ENG-1 --body-format markdown \
    --description '### {color:#0747a6}User Story{color}'
```

The colour is `#` and six hex digits, the only form Jira Cloud stores; a name
is not translated, since which hex it means would be a guess. A colour never
closed, a `{color}` that closes nothing, and a colour inside another colour are
refused the same way. To write the characters themselves, escape the brace:
`\{color}`.

### `UNKNOWN_FIELD` / `AMBIGUOUS_FIELD`

The name is resolved against your site's field catalogue before the request is
built. `detail` lists near misses with their ids. For an ambiguous name, pass
the id:

```console
$ jr field list | grep -i points
$ jr issue list --field customfield_10042
```

If a field was renamed in Jira and you stored it on a context, every read fails
until the context is corrected:

```console
$ jr context edit work --unset field
```

### `UNKNOWN_TRANSITION`

The issue does not offer that move **right now** — transitions depend on the
current status. `detail` lists the ones it does offer.

```console
$ jr meta transitions ENG-101
```

Note the name is the _transition's_ name, which is often not the destination
status: `Start Progress` rather than `In Progress`.

### `UNKNOWN_RESOLUTION` / `AMBIGUOUS_RESOLUTION`

`issue move --resolution` named a resolution the transition's screen does not
offer. `detail` lists every one it does, each with its id, and either works:

```console
$ jr issue move ENG-101 'Close Issue' --resolution "Won't Do"
$ jr issue move ENG-101 'Close Issue' --resolution 10001
```

Case does not matter. What is sent is the site's own spelling, because Jira
matches the name exactly and would refuse `won't do`. The list belongs to the
transition rather than to the site, so one name can be refused on one transition
and accepted on another; `jr meta transitions ENG-101 --format xml` shows each
transition's resolutions ahead of time.

### `TRANSITION_TAKES_NO_RESOLUTION`

The transition has no resolution field on its screen, and Jira refuses a
resolution sent with one of those. None of the default workflows measured on
Cloud or Data Center puts a screen on any transition, so on a default workflow
this is the answer for every transition. Move it without `--resolution`:

```console
$ jr issue move ENG-101 Done
$ jr issue get ENG-101
```

The second command shows the resolution the issue ended up with, since some
workflows set one themselves when an issue reaches done.

### `UNKNOWN_USER` / `AMBIGUOUS_USER`

`detail` lists the near misses with their ids, and flags whether an account is
inactive or is an app rather than a person. Pass an id or an email to be
unambiguous, or `currentUser` for yourself. `jr user me` prints your own id.

**The word for yourself is `currentUser`, and only that.** `me`, `self`,
`current-user` and their like are not users on any site, so they are refused
like any other name that does not resolve. Where the value looks like an attempt
to name yourself, the remedy now leads with `currentUser` rather than offering a
list of real people, which read as though one of them had been meant.

### `UNKNOWN_LINK_TYPE` / `AMBIGUOUS_LINK_DIRECTION`

Link wording is customizable per site, so `detail` lists every phrase yours
offers. A type's name on its own, `"Duplicate"`, is ambiguous, because it does
not say which issue duplicates which; say `duplicates` or `is duplicated by`.
(`"Blocks"` is accepted: the name and its outward phrase differ only in case,
so it reads as `blocks`.)

### `INVALID_KEY` / `INVALID_PROJECT_KEY`

A malformed issue key is rejected before any request at all, because a 404 for a
typo reads like a missing issue. Keys look like `ENG-123`.

```console
$ jr issue get foo
# exit 2: "foo" is not an issue key
```

A project key is checked the same way, on `project get`, `project components`,
`project versions`, and `project statuses`, and on each member of a repeated
`--project`. One `--project` alone is passed to Jira as typed. A key starts with a letter and
continues with letters, digits, or underscores — which is wider than Jira's own
default of two or more uppercase letters, deliberately: a site can widen the
pattern, and refusing a key some site genuinely uses would be worse than the
round trip the check saves.

```console
$ jr project get ../etc
# exit 2: "../etc" is not a project key
```

This holds against an unreachable site and on a cold cache. It did not always:
the key was parsed inside the client, past the deployment probe, so a typo came
back as `NETWORK` at exit 9 and advertised itself as retryable. The same is true
of `--page-size` and `--page-token`, and of a board, sprint, epic, or comment id.

A `--page-token` minted against the other deployment is the one paging refusal
that still costs a request, because which server issued it is not a question the
token can answer by itself.

### `INVALID_ENCODING` / `UNRENDERABLE_VALUE`

Text that is not valid UTF-8. `INVALID_ENCODING` (exit 2) is something _you_
supplied and can correct. `UNRENDERABLE_VALUE` (exit 1) came back from Jira and
names the field; the value holds a character no output format can carry, and it
is refused rather than replaced with U+FFFD, which would put something in your
output that nobody wrote.

One bad value fails the whole command, so a single comment holding one stray
byte can make every query that reaches back far enough exit 1. `detail` names
the record it is in, which is the record to go and correct in Jira:

```console
$ jr issue comment list ENG-101 > out.tsv
<?xml version="1.0" encoding="UTF-8"?>
<error v="1">
  <code>UNRENDERABLE_VALUE</code>
  <message>the text of issue.comment.list/comments/comment/body holds a character no output format can carry</message>
  <detail>U+001B at byte 5; in comment id=10234</detail>
  <remedy>this is what Jira returned; the field has to be corrected there. 2 rows of this collection reached stdout before it failed: TSV streams, so a row is bytes the moment it is written. What is there is the answer up to the failure and not a complete one.</remedy>
  <retryable>false</retryable>
  <exit>1</exit>
  <exit-name>ERROR</exit-name>
</error>
```

Note what that `remedy` says about `out.tsv`. Under `tsv` the rows before the
refused one are already on stdout, because a TSV collection streams, and there
is no envelope to mark them incomplete: the exit code is the only thing that
says so. The other three formats buffer until the last page lands, so a refusal
there leaves stdout empty. Either way the fix is the same, and it is in Jira
rather than here.

### `SPRINTS_REFUSED`

Jira refused a sprint listing for that board. Usually the board is a kanban
board, and only scrum boards have sprints. `detail` keeps the server's own
message.

### `SPRINT_HAS_NO_DATES` / `INVALID_SPRINT_DATE`

`jr sprint start` refused because the sprint has no window and you did not pass
one. Jira will not run a sprint that has no dates; this says so without spending
the round trip.

### `AMBIGUOUS_WIKI_MARKUP`

A warning, not an error. The write went through and the exit is 0.

Data Center stores wiki markup, and some constructs have more than one reading.
`jr` reports the ones it can be certain are ambiguous rather than guessing which
reading your Jira takes:

```console
$ jr issue create --type Task --summary x \
    --description '{{/subjects/{subject\}}}'
# → AMBIGUOUS_WIKI_MARKUP: "}}}" is three or more braces in a row, which is a
#   monospace delimiter beside a literal brace under one reading and the
#   reverse under another
```

Three cases are reported: a run of three or more braces, an unclosed `{code}`,
`{noformat}`, `{quote}`, `{panel}` or `{color}`, and an unequal number of `{{`
and `}}` outside a code block. Text inside a fence is literal, so a brace run in
a pasted snippet is left alone.

If you meant the braces literally, a `{code}` block or `{noformat}` renders them
without interpretation and removes the ambiguity. If the text came out wrong
after posting, this is the first thing to check.

You will not see this on Cloud. A Cloud body becomes an Atlassian Document
Format document where a brace is just a brace.

### `SPRINT_CLOSED`

`jr sprint add` into a sprint that has finished. Nothing moved.

This is worth knowing about if you keep a sprint id around: a sprint rolls over
and an id you looked up earlier now names a closed one. The move is refused
rather than quietly landing somewhere wrong, but the id you have is stale and
the next one will be too.

```console
$ jr sprint current                                # the board's one active sprint
$ jr sprint list --state active --state future     # everything that will take issues
```

If you are scripting this, resolve the sprint each time rather than carrying
one between runs; `sprint current` is that resolution as one request.

### `NO_ACTIVE_SPRINT`

`jr sprint current` on a board with no sprint running. Exit 5: the question
"which sprint is current" has no answer here, which is different from an
empty list a script would have to notice.

```console
$ jr sprint list --state future    # what could be started
$ jr sprint start <id>             # start it
```

### `AMBIGUOUS_SPRINT`

`jr sprint current` on a board running more than one active sprint, which
some boards allow. Exit 2, and the refusal names every candidate with its
id, because handing a script one of several without saying so would be a
guess. Address the sprint by id instead.

### `UNSET_FIELD`

`jr issue get --raw-field` on a field the issue holds no value for. Exit 5,
and deliberately not zero bytes on stdout, which could not say unset from
empty. The document form marks the same case with `set="false"`.

### `FIELD_NOT_TEXT`

`--raw-field` on a field whose stored value is not text: an object, an
array, a number. Inventing a byte form for those would be an approximation,
so read them from the document with `--format json`. A Cloud description is
a document, which `--raw-body` emits.

### `RAW_AND_FORMAT`

`--raw-field` beside an explicit `--format`: they name two different
outputs, and honoring both would mean ignoring one. `JIRA_FORMAT` alone
never causes this, because it is set once for a whole shell. The sibling
`RAW_FIELD_ALONE` refuses the document-shaping flags (`--field`, `--url`,
`--age`, `--with-comments`, `--raw-body`, `--no-context-fields`) for the
same reason: there is no document for them to shape.

### `STRAY_FILES` / `DESTINATION_EXISTS` / `DESTINATION_IS_LINK` from `jr skill --dir`

`jr skill --dir` never replaces a file without `--force`, so running it where a
skill already is answers `DESTINATION_EXISTS`, exit 7. `--force` replaces the
skill's own files:

```console
$ jr skill --dir ~/.agents/skills/jr --force
```

`STRAY_FILES`, also exit 7, is refused even with `--force`: the directory holds
something the skill does not write, and `detail` names it. After an upgrade
that is usually a reference an older release carried, which would otherwise
sit beside a skill that no longer mentions it. Delete what it names, or point
`--dir` at an empty directory. `NOT_A_DIRECTORY` means the path is a file.

`DESTINATION_IS_LINK`, exit 7, is refused even with `--force`: the path is a
symbolic link, usually the one the Homebrew recipe makes into its own copy of
the skill, and `detail` says where it points. Writing through it would replace
that install's files and leave the link looking like this one's. If it points
to the skill you want, leave it. Otherwise remove the link itself, which takes
`rm` without `-r` and without a trailing slash, and run `--dir` again:

```console
$ rm ~/.agents/skills/jr
$ jr skill --dir ~/.agents/skills/jr
```

### `TRANSITION_UNAVAILABLE`

A row in a move plan whose workflow had no such transition when the plan was
built. The plan wrote the reason on the row as `blocked`, and apply sends
nothing for it while the other rows still go through. Move it by hand, or
re-plan once its workflow offers the transition.

### `DESCRIPTION_AND_FILE`

`--description` and `--description-file` both name the new description;
pass one. Its siblings: `EMPTY_DESCRIPTION_FILE` refuses a zero-byte file
rather than quietly sending an empty description, and
`DESCRIPTION_FILE_UNREADABLE` names a path that could not be read. The path
`-` means stdin.

### `UNBOUNDABLE_DATE`

`jr issue activity --since startOfWeek()`, or any other date function, on
`--since` or on `--until`. Every
other date flag is a clause the server evaluates, so a function is passed
through. This one is not: comments are not searchable in JQL, so `issue
activity` matches most of its events in this process, and `--since` has to bound
the events and not only the issues the query found.

Computing `startOfWeek()` here means choosing which day a week starts on, and
that choice is Jira's. So the combination is refused. Use an absolute date or a
relative offset:

```console
$ jr issue activity --since -7d
$ jr issue activity --since 2026-08-10
```

The version that shipped before did neither: the function reached the query, the
events were compared against nothing, and the feed reported `complete="true"` at
exit 0 with events from outside the window in it.

The same refusal reaches `jr issue changes` for the same reason: its window is
compared here, so a boundary only Jira can compute cannot be one of its ends.

### `EMPTY_WINDOW`

`jr issue activity --since -1d --until -2d`: the window ends before it starts,
or where it starts. `--until` keeps the events *before* its instant, so a window
whose ends resolve to the same instant holds nothing, and the empty, complete
feed it would answer with reads as "nothing happened". The detail names the
instant each end resolved to, which matters when one is a bare date: that is
read in the Jira account's timezone, not yours.

```console
$ jr issue activity --since -2h --until -1h
$ jr issue activity --since "2026-09-30 09:00" --until "2026-09-30 09:30"
```

### `INVALID_SINCE_TOKEN`

`jr issue changes --since <token>` was given something that is not a cursor this
tool issued, or one issued against the other deployment. A cursor names a window
of one site's changelog, and replaying it against a different site would report
somebody else's history as this one's.

Pass the `next-since-token` from the previous answer, which is in the envelope
of any structured format:

```console
$ jr issue changes --since -1h --format json | jq -r '."next-since-token"'
```

To start over, pass a date or an offset instead. `--since -1h` and
`--since 2026-08-10` are both first polls.

### `SINCE_AFTER_NOW`

The cursor names a time the site's clock has not reached. It is not rounded away,
because the two ways to get here are both worth knowing about: the token came
from a different site, or the site's clock moved backwards. Either way this tool
cannot say what happened in between, so it says that instead of guessing.

### `NO_SERVER_TIME`

`jr issue changes` bounds every poll with the site's own clock, read from
`/rest/api/2/serverInfo`, because the timestamps it compares were written by the
server. A client running behind the site would otherwise claim to have reported
through an instant the site had not reached, and anything written in between
would never be reported and never asked for again. This says the site answered
that endpoint without a `serverTime`. There is no fallback to the local clock,
which would be the guess the whole design exists to avoid.

### `MALFORMED_TIMESTAMP`

Jira sent a timestamp this tool cannot write as RFC 3339 in UTC, the one
spelling it prints. Exit 9. The message names the field and the detail carries
the value as Jira sent it. There are two causes.

The message says **cannot parse** when the value is in no form either
deployment sends. That is a change on the server's side, and worth reporting.

The message names **a year** when the value parsed and its instant falls
outside 0000 to 9999 in UTC, where RFC 3339 has no spelling. That is a date at
the very edge of the calendar, usually a `9999-12-31` meaning "never", on a site
whose timestamps carry an offset that moves it across the edge:

```console
$ jr sprint get 42
# → MALFORMED_TIMESTAMP: Jira's endDate timestamp falls in year 10000 in
#   UTC, and RFC 3339 writes only the years 0000 to 9999
#   ("9999-12-31T23:00:00.000-0500")
```

Correct the date in Jira. A date a day short of the edge is written normally.

### `INVALID_CA_BUNDLE`

The site is behind a TLS-intercepting proxy and the bundle you pointed at cannot
be read, or holds no certificate this tool recognises.

```console
$ jr --ca-bundle /etc/ssl/corporate-root.pem issue list
$ jr context edit onprem --ca-bundle /etc/ssl/corporate-root.pem
$ export JIRA_CA_BUNDLE=/etc/ssl/corporate-root.pem
```

The file has to be PEM, the `-----BEGIN CERTIFICATE-----` form, rather than DER
or a key. A bundle that cannot be read fails the invocation rather than falling
back to the system roots, because that fallback produces the same verification
error you were trying to fix with nothing saying the file was never read.

**The bundle is added to the system roots, not swapped for them.** Trusting one
more CA and trusting only one CA are different things, and the second breaks
every public site on the same context.

### `INCOMPLETE_CLIENT_CERT` / `INVALID_CLIENT_CERT`

A client certificate is two files that have to agree. The first says you passed
one and not the other; the second says the key does not belong to the
certificate, or one of them is not PEM.

```console
$ jr context edit onprem --client-cert /etc/ssl/jira.pem --client-key /etc/ssl/jira.key
```

Both are refused here rather than at the handshake, where the error names the
server and nothing names the file.

### There is no `--insecure`

Deliberately, and it is not coming. A private CA is trusted with `--ca-bundle`
and mutual TLS is answered with a client certificate; those are the real needs
behind corporate TLS. Turning verification off sends your credential to whoever
answers the connection, and none of this tool's other guarantees — no credential
in a log, no off-site URL, no absolute request path — mean anything on a
connection nobody verified.

If a certificate error is blocking you, the thing to find is the internal root
your organisation signs with. It is usually already on the machine: on Linux,
somewhere under `/etc/ssl/certs` or `/etc/pki`; on macOS, exportable from
Keychain Access.

### `NO_ACCOUNT_TIMEZONE` / `UNKNOWN_ACCOUNT_TIMEZONE`

An absolute `--since` on `jr issue activity` is a wall clock, and reading it
means knowing the account's zone, which is one request to `/myself`. These say
the site did not report a zone, or reported one that is not a zone.

`jr issue changes` needs the zone on **every** poll, not only for an absolute
date: it mints an absolute JQL bound from its window so that every page of one
walk is filtered by the same instant, and a literal is read in the account's
zone.

Both deployments send one, so this is unusual. Reading the literal as UTC anyway
would put the bound five or nine hours off with nothing in the output to say so.
A relative offset needs no zone and always works:

```console
$ jr issue activity --since -7d
```

```console
$ jr sprint start 5
# SPRINT_HAS_NO_DATES: sprint 5 has no dates, and Jira will not run a sprint
# without them

$ jr sprint start 5 --start 2026-08-17T09:00:00Z --end 2026-08-31T09:00:00Z
```

**A sprint that already has both dates needs neither flag**, because the window
belongs to the sprint and not to the request. If you passed dates to
`jr sprint create`, `jr sprint start <id>` on its own is enough. The refusal
names only the half that is missing, so being asked for `--end` alone means the
start date is already set.

`INVALID_SPRINT_DATE` means the value is not RFC 3339. A bare `2026-08-17` names
no time and no zone, and `jr` will not pick one for you, since that would decide
when your iteration begins. An offset is fine and is normalized to UTC:
`2026-08-17T11:00:00+02:00` is sent, and reported, as `2026-08-17T09:00:00Z`.

### `INVALID_TZ`, and timestamps in the wrong zone

Every timestamp `jr` prints is UTC unless you ask otherwise. To read them in
another zone, ask, and do not convert them by hand:

```console
$ jr issue get ENG-101 --tz Europe/Berlin
$ jr issue activity --since -1d --tz account     # the zone on your Jira profile
$ JIRA_TZ=America/Chicago jr issue list          # every command in this shell
$ jr context edit work --tz account              # every command under this context
```

The value keeps its offset, `2026-05-12T11:10:00+02:00`, so it is still one
instant and still goes back into any date flag.

`INVALID_TZ` at exit 2 means the zone named is not `utc`, `account`, `local`, or
a zone name `jr` knows. The message says where it was read from, which matters
when it is `JIRA_TZ` or a context and you typed nothing. Names are IANA names,
spelled exactly: `Europe/Berlin`, not `berlin` and not `CEST`. An abbreviation is
not a zone, because `CST` is three of them.

`unknown flag: --tz` means the command writes no timestamp, so there is nothing
for the flag to change. `jr schema <command>` lists `--tz` on the commands that
have it. `jr doctor` is the one command that prints timestamps and has no
`--tz`: it stays in UTC so that it can still run when your account cannot be
reached. `JIRA_TZ` and a context's `tz` never cause this. They are ignored by a
command with nothing to respell.

`NO_ACCOUNT_TIMEZONE` under `--tz account` means the site reported no zone for
your account. Name the zone instead.

If you sort rows by a timestamp column as text, do it in UTC, or use `--sort`.
Under a zone with daylight saving the offset changes twice a year, and text
order stops being time order across the change.

## Writes

### `READ_ONLY` (exit 10)

Something turned read-only mode on: `--readonly`, `JIRA_READONLY`, or a context
created with `--readonly`. It is a one-way latch within an invocation —
`JIRA_READONLY=0` does not clear it, and omitting the flag does not either.

```console
$ jr context show                        # what is actually in effect
$ jr context use work                    # switch to a writable context
$ jr context edit audit --unset readonly # or make this one writable
```

If the command is missing entirely rather than refused, you are running a reader
or ci build, which does not contain mutating commands at all:

```console
$ jr version          # profile= tells you which build this is
$ jr schema --limit all | grep create
```

### `CONFIRMATION_REQUIRED` (exit 10)

A destructive command needs `--yes`. It is not raised for `--dry-run`, because a
preview is what you look at in order to decide.

### `IDEMPOTENCY_KEY_REUSED` (exit 7)

The key was already used for a _different_ operation. Answering one with the
other's result would be worse than refusing. Use a new key.

### `STALE_WRITE` (exit 7)

Somebody else changed the issue between the read your `--if-unchanged`
precondition came from and this write, so nothing was sent. This is not a
failure to fix; it is the flag doing its job.

The remedy is a loop, not a retry. Read the issue again, decide again against
what it says now — the change you were about to make may no longer be the one
you want — and write with the precondition from the second read:

```console
$ jr issue get ENG-101 --format json | jq -r '.issue.precondition'
eyJkIjoiY2xvdWQiLCJrIjoiRU5HLTEwMSIsInUiOiIyMDI2LTA4LTA0VDExOjQxOjU1LjAwOFoifQ
$ jr issue edit ENG-101 --priority High --if-unchanged eyJkIjoiY2xvdWQi...
```

Retrying with the _same_ precondition will fail the same way every time, which
is the point: it describes a version of the issue that no longer exists.

A `--dry-run` and a `--plan-out` given `--if-unchanged` compare it as well, so
this can come back from a preview or a plan before anything is written. The
loop is the same.

`updated` moves for any change, including a comment somebody added, so this can
refuse a write that would not actually have collided. That is deliberate — the
alternative is deciding which changes count, and getting that wrong loses an
edit silently. On Cloud it moves when somebody starts or stops watching the
issue, too. Comments and watches are not in the changelog, so `jr issue history`
cannot tell you this was nobody's change but yours.

**Your own writes move it as well.** An attachment, a comment or a worklog you
added after the read is a change, and a guarded edit after it is refused. Ask
that write for the next token with `--precondition` and pass it on, so the chain
needs no read between:

```console
$ p=$(jr issue get ENG-101 --format json | jq -r '.issue.precondition')
$ p=$(jr issue attachment upload ENG-101 ./repro.py --if-unchanged "$p" \
        --precondition --format json | jq -r '.attachment["next-precondition"]')
$ jr issue edit ENG-101 --description-file desc.txt --if-unchanged "$p"
```

### `INVALID_PRECONDITION` (exit 2)

The value passed to `--if-unchanged` is not one this tool issued: not a token at
all, one describing a different issue, one minted against your other site, or
empty. It comes from the `precondition` attribute of `jr issue get`, from
`jr issue list --precondition`, which puts the same value on every row, or from
the `next-precondition` a write reports under `--precondition`. Nowhere else:
it is deliberately opaque, so there is nothing to assemble by hand.

**An empty value is refused rather than ignored**, and that case is worth
naming, because a loop produces it without anybody typing it. A row for an issue
Jira reports no `updated` for carries no token, so its cell is empty, and
`--if-unchanged "$precondition"` then passes `""`. Writing unconditionally there
would be the worst available outcome: you asked for the check, no check ran, and
a lost edit is indistinguishable from a successful one. Omitting the flag
entirely still writes unconditionally, because that is a different request.

Refused rather than compared, because comparing a value from somewhere else
would report "the issue changed", which is a claim about your issue that nobody
checked.

### `PRECONDITION_TAKES_NO_VALUE`, `PRECONDITION_NEEDS_A_WRITE` (exit 2)

`--precondition` on a write (every verb that takes `--if-unchanged`) reads the
issue back after the write and reports the token for the next write. It takes
no value. `PRECONDITION_TAKES_NO_VALUE` means a token followed it, which is
almost always a token meant for `--if-unchanged`. On a comment it is also what
stops the token being posted as the comment's text:

```console
$ jr issue move ENG-101 Open --precondition "$p"                     # refused
$ jr issue move ENG-101 Open --if-unchanged "$p" --precondition      # checks, then reports the next
```

`PRECONDITION_NEEDS_A_WRITE` means it was given beside `--dry-run` or
`--plan-out`, which send nothing, or `--apply`, whose document reports a plan's
rows without a token. Drop the flag. After an apply, `jr issue list
--precondition` over the same issues reads every row's token in one request.

### `CONFLICTING_PLAN_FLAGS` (exit 2)

Two plan flags that cannot go together. `--plan-out` writes a plan and
`--apply` runs one, so they are two invocations. On the bulk verbs `--dry-run`
goes with neither: beside `--plan-out` both send nothing, and beside `--apply`
the plan you already wrote is the preview. To see what an apply will do, read
the plan file, then run `--apply <file>` on its own.

`jr issue sequence` is the one exception: `--apply <file> --dry-run` is its
preview, because its apply rebuilds every step and so has real requests to
show before sending any.

### `PLAN_DRIFTED` (exit 7)

`jr issue sequence --apply` rebuilt a step through its own command and it
would send something other than what the plan recorded, so nothing ran. Either
something the issue's baseline does not cover moved since planning (a custom
field's id, the link type, the assignee's account, a transition's id), or the
plan file was edited. The detail shows both requests. Plan again, read the new
plan, and apply that:

```console
$ jr issue sequence ENG-101 --steps-file close.json --plan-out close.xml
$ jr issue sequence --apply close.xml
```

### `TRANSITION_NOT_LAST`, `STEP_NOT_ALLOWED`, `STEP_NAMES_ANOTHER_ISSUE` (exit 2)

Refusals of a sequence's steps, decided from the text before anything reads
the issue. A sequence carries one `issue move`, as its first step or its last:
a transition is resolved against the status the issue is in now, so a second
cannot be, and steps on both sides of one would be checked against two
statuses. Move first to reopen and then change; move last to change and then
close. For anything else, plan up to the move, apply it, then plan the rest.
The code still says `NOT_LAST`, from when last was the only place a move could
go. A step is one of `issue edit`, `issue assign`, `issue comment add`,
`issue link add`, `sprint add` and `issue move`, written without the binary's
name, and it changes the sequence's issue and no other; only a link's far end
may be another issue.

### `FIELD_NOT_ON_SCREEN` (exit 2)

Data Center only. `jr issue edit`, or an edit step in `jr issue sequence`, sets
a field the issue's edit screen does not hold. Data Center refuses such an edit
whole, and every other change in the same request is dropped with it, so `jr`
reads the screen first and refuses with nothing sent. `--dry-run` makes the
same check. The `detail` lists every field the screen does hold.

```console
$ jr issue edit ENG-1 --summary "New summary" --field 'Acceptance Criteria=* one'
```

`jr issue create` is held to the create screen of the project and issue type
the same way, read from `createmeta`:

```console
$ jr issue create --type Task --summary "Retry" --field 'Story Points=5'
```

`jr meta createmeta --project ENG --type Task` lists that screen. It is cached
for a day, but a refusal is never made on the cached copy: a screen that lacks
the field is read again from the site first, so a field added this morning is
not refused on yesterday's answer.

Drop the field and run the rest, or ask a Jira administrator to add it to the
issue type's edit screen. A field on the create screen is not always on the
edit screen: `jr meta createmeta` lists the first and says nothing about the
second. A screen holding no fields at all means nothing can be edited in the
issue's current status.

In a sequence, Jira would refuse at that step, after the steps before it had
run, so the plan is refused instead.

Cloud is not checked. A Cloud edit was measured setting fields the issue's edit
screen does not list, and a Cloud create storing fields its create screen does
not list, so a check there would refuse writes Cloud makes. If Cloud does
refuse one, the refusal comes back as `BAD_REQUEST` naming the field.

### Setting a field `jr` has no flag for

`issue create` and `issue edit` name a handful of fields directly. Everything
else, which on most instances means every custom field, goes through `--field`:

```console
$ jr issue edit ENG-101 --field 'Story Points=5'
$ jr issue create --type Story --summary Retry --field customfield_10140=5
```

The name or the id both work, and the value is typed from your site's own
catalogue: a number field refuses a value that is not a number before anything
is sent. Repeat the flag with one id to build an array; nothing is split on
commas, because a comma is a character a value may contain.

### `FIELD_NOT_KV` (exit 2)

`--field` means two different things and this is the one that says so. On a
write it *sets* a field and takes `id=value`; on `jr issue get` and
`jr issue list` it *selects a column* and takes a bare name. A bare name on a
write is refused rather than read as the other one:

```console
$ jr issue edit ENG-101 --field 'Story Points'          # refused
$ jr issue edit ENG-101 --field 'Story Points=5'        # sets it
$ jr issue get ENG-101 --field 'Story Points'           # shows it
```

### `FIELD_HAS_A_FLAG` (exit 2)

The field has a typed flag of its own, and that flag is the answer:
`--summary`, `--description`, `--priority`, `--label`, `--assignee`,
`--parent`, `--type`. Naming one field twice has no single right answer, so it
is refused rather than resolved to whichever the implementation applied last.

### `FIELD_TYPE_UNSUPPORTED` (exit 2)

The field exists and `jr` will not guess at its schema type. This is most often
type `any`, which is what Jira reports for Epic Link, Rank, Team, Parent Link,
and anything a plugin added. `detail` carries Jira's own type key where the
site reported one, and the remedy is to say exactly what to send:

```console
$ jr issue edit ENG-101 --field-json customfield_11350='"ENG-42"'
```

`--field-json` sends the value verbatim, so the quoting is JSON quoting: a
string needs its own quotes inside the shell's.

Run `jr field list --format json` to see a field's type and type key.

### `DUPLICATE_FIELD` (exit 2)

One field was named twice. On an array field repeating `--field` is how you
build the array, so this only fires when the field is not an array, or when
`--field` and `--field-json` both name it.

### `OUTCOME_UNKNOWN` (exit 9): a write that may have happened

A write was sent and the answer never said whether it happened: Jira returned a
5xx, the connection dropped after the request went out, or the deadline passed.
`jr` does not send it again, with or without an idempotency key, because a POST
answered 503 may have been processed before the failure, and resending it is
how one `issue create` becomes two issues. It is also not `retryable`, unlike
every other exit 9: retrying is the duplicate. Look before deciding.

```console
$ jr issue list --creator currentUser --created-after -10m
```

A proxy timing out in front of a slow create answers this way after Jira has
made the issue, so do not assume nothing happened. With `--idempotency-key` the
key stays claimed: the same command again inside ten minutes is refused as
`IDEMPOTENT_IN_FLIGHT` rather than making a second issue, which is the time to
check.

To make retries safe in the first place, hold a key:

```console
$ jr issue create --type Task --summary Ship --idempotency-key release-42
```

A delete is the one write `jr` does send again, because deleting twice deletes
once. Jira answers the second with 404 when the first did the work, and a 404
cannot say whether this run removed the comment, worklog, link or issue or it
was never there, so a delete whose resend finds nothing is `OUTCOME_UNKNOWN`
too, not `NOT_FOUND`. It is gone either way. Sending it again settles nothing,
since every later attempt meets the same 404; if the id may have been mistyped,
read what is there instead:

```console
$ jr issue comment list ENG-1
```

## When it is the network or the server

`NO_SUCH_ENDPOINT`, `NETWORK`, `TIMEOUT`, `MALFORMED_SERVER_INFO`,
`UNKNOWN_DEPLOYMENT`, and `OFF_SITE_URL` all carry **where the site came from**
in their `detail` — `the site came from context "work"`, `from --site`, or
`from JIRA_SITE` — because three things can supply a site and which one won is
otherwise invisible.

### Exit 8 (`RATE_LIMIT`) and exit 9 (`REMOTE`)

These are the two retryable failures, and `jr` has already retried before you
see them, except `OUTCOME_UNKNOWN`, which is neither (see above). Retries count against `--max-requests`, because a retry is another
request from the server's side.

```console
$ jr issue list --retries 5
$ jr issue list --limit all --max-requests 200   # bound a long run
```

### `PAGINATION_SHIFTED` (exit 9): the set moved while a walk was paging it

A long `--limit all` on a busy instance shares that instance with everybody
else. Where paging is by offset, which on Data Center is any query not confined
to one project and any sort that is not the issue key, an issue joining or
leaving the result set above the walk shifts every row below it, and the next
page would start past a row nobody read. Each page is therefore fetched one row
early and has to arrive holding the row the last page ended on. The message
names both rows.

```console
$ jr issue list --all-projects --updated-after -7d --limit all
PAGINATION_SHIFTED: the result set changed while paging, so a page did not
start where the one before it ended
```

Re-run it first: an ordinary edit somewhere on the instance produces this, and
the next run usually finishes. If it keeps happening, take the query out of
offset paging or make it shorter:

```console
$ jr issue list --project ENG --updated-after -7d --limit all   # paged by key
$ jr issue list --all-projects --updated-after -1d --limit all  # fewer pages
```

A query scoped to one project, sorted by the default key order, resumes with
`issuekey < <last>` instead of an offset, which names a place in the data and
cannot shift.

### Cached site metadata is stale

The deployment probe and the field catalogue are cached on disk with a TTL. If
your Jira was upgraded, or a field was just created:

```console
$ jr issue list --refresh
```

## Digging deeper

### See the requests

```console
$ jr issue list --debug
```

Traces every HTTP request to stderr. **Credentials are redacted inside the
transport**, when the trace event is built rather than when it is printed, so a
debug trace cannot leak a token — including in URLs, which are scrubbed of
userinfo and credential-shaped query parameters.

The trace also says what `jr` decided and why, which is usually what you are
looking for when the request count is not what you expected:

```
[http] retry attempt=1 GET https://jira.example.com/rest/api/3/search status=429 wait=30s asked=1h0m0s request-id=c1db85 reason="rate limited"
[http] failure attempt=1 POST https://jira.example.com/rest/api/3/issue status=503 request-id=ab2ca8 reason="non-idempotent request not replayed after an upstream error"
```

`asked=` appears only when it differs from `wait=`: a single wait is capped at
30 seconds, so a server asking for longer gets retried sooner than it said. If
you are still being throttled, that gap is why. Raising `--retries` will not
help; wait out the server's interval instead.

A `failure` line carrying a reason and a single attempt is `jr` refusing to
replay a request that may already have been processed. That is deliberate, the
error it ends in is `OUTCOME_UNKNOWN`, and re-running it by hand is a decision
only you can make.

### See what a command would do

```console
$ jr issue move ENG-101 Done --dry-run     # the exact request, sent nowhere
$ jr issue list --describe                 # the command's full schema
$ jr context show                          # the settings this invocation resolves to
```

`--dry-run` prints the real request — method, path, query, and body — rather
than a paraphrase, so it is something you can read and compare against Jira's
API docs.

### Check the tool's own view of itself

```console
$ jr version                  # release, profile, and compiled-in tags
$ jr schema --limit all       # every command this build contains
$ jr contract                 # every output kind and its schema version
```

If a command you expected is missing, it was compiled out. See
[build-profiles.md](build-profiles.md).

### Still stuck

The error `code` is the thing to search for.
[output-contract.md](output-contract.md#errors) explains the codes where the
message alone is not enough — the resolution failures, the refusals a server
sends, the idempotency ledger — with the exit each one carries, and every exit
code a given command can produce is listed in its entry in
[commands.md](commands.md). A code in neither is not undocumented: the error
itself carries `exit`, `exit-name`, and a `remedy`, and a code is stable
forever, so a script can branch on one no page here names.
