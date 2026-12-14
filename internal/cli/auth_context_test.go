package cli_test

import (
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kmoneil/jr/internal/auth"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/render"
)

// theToken is what these tests hunt for in any output that is not `auth token`.
const theToken = "ATATT3xFfGF0-super-secret-token-value-9c4e1a"

// session keeps one XDG root across several invocations, so a test can create a
// context and then use it.
func session(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	return map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(dir, "config"),
		"XDG_STATE_HOME":  filepath.Join(dir, "state"),
		"XDG_CACHE_HOME":  filepath.Join(dir, "cache"),
		"HOME":            dir,
		"NETRC":           filepath.Join(dir, "nonexistent-netrc"),
	}
}

func mustRun(t *testing.T, env map[string]string, args ...string) result {
	t.Helper()
	got := run(t, env, args...)
	if got.exit != exitcode.OK {
		t.Fatalf("%v: exit = %v\nstderr: %s", args, got.exit, got.stderr)
	}
	return got
}

// TestContextLifecycle walks the sequence from the spec: create, use, list,
// show, delete.
func TestContextLifecycle(t *testing.T) {
	env := session(t)

	mustRun(t, env, "context", "create", "work",
		"--site", "acme.atlassian.invalid", "--project", "ENG", "--board", "42")
	mustRun(t, env, "context", "create", "personal",
		"--site", "personal.atlassian.invalid", "--project", "HOME")

	list := mustRun(t, env, "context", "list")
	for _, want := range []string{"work", "personal", "https://acme.atlassian.invalid"} {
		if !strings.Contains(list.stdout, want) {
			t.Errorf("list is missing %q:\n%s", want, list.stdout)
		}
	}
	// The first context created becomes current, so one context needs no
	// second command to take effect.
	if !strings.Contains(list.stdout, "work\ttrue") {
		t.Errorf("the first context created is not current:\n%s", list.stdout)
	}

	mustRun(t, env, "context", "use", "personal")
	show := mustRun(t, env, "context", "show")
	if !strings.Contains(show.stdout, `project="HOME"`) {
		t.Errorf("the selected context did not take effect:\n%s", show.stdout)
	}

	// --context is a one-off and does not change what is current.
	oneOff := mustRun(t, env, "context", "show", "--context", "work")
	if !strings.Contains(oneOff.stdout, `project="ENG"`) {
		t.Errorf("--context was ignored:\n%s", oneOff.stdout)
	}
	after := mustRun(t, env, "context", "show")
	if !strings.Contains(after.stdout, `project="HOME"`) {
		t.Errorf("--context changed the current context:\n%s", after.stdout)
	}

	// Deleting needs --yes in every build, because a headless binary has no
	// prompt to fall back to.
	blocked := run(t, env, "context", "delete", "work")
	if blocked.exit != exitcode.Blocked {
		t.Errorf("delete without --yes exited %v, want %v", blocked.exit, exitcode.Blocked)
	}
	if blocked.stdout != "" {
		t.Errorf("a blocked delete wrote to stdout:\n%s", blocked.stdout)
	}

	mustRun(t, env, "context", "delete", "work", "--yes")
	gone := mustRun(t, env, "context", "list")
	if strings.Contains(gone.stdout, "work") {
		t.Errorf("work survived the delete:\n%s", gone.stdout)
	}
}

// TestContextShowExplainsTheEffectiveSettings is the command for "why is it
// using that project", so the answer has to include where each value came from.
func TestContextShowExplainsTheEffectiveSettings(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work",
		"--site", "acme.atlassian.invalid", "--project", "ENG")

	got := mustRun(t, env, "context", "show", "--project", "OVERRIDE")
	if !strings.Contains(got.stdout, `project="OVERRIDE"`) {
		t.Errorf("--project did not override the context:\n%s", got.stdout)
	}
	if !strings.Contains(got.stdout, `name="work"`) {
		t.Errorf("the output does not name the context it started from:\n%s", got.stdout)
	}
	if !strings.Contains(got.stdout, `effective="true"`) {
		t.Errorf("the output does not mark itself as effective rather than stored:\n%s",
			got.stdout)
	}
	// Showing a stored context is a different question and must not apply the
	// override.
	stored := mustRun(t, env, "context", "show", "work", "--project", "OVERRIDE")
	if !strings.Contains(stored.stdout, `project="ENG"`) {
		t.Errorf("showing a stored context applied a flag override:\n%s", stored.stdout)
	}
}

func TestContextErrors(t *testing.T) {
	env := session(t)

	cases := []struct {
		name string
		args []string
		exit exitcode.Code
		code string
	}{
		{
			"invalid name",
			[]string{"context", "create", "Bad Name", "--site", "acme.atlassian.invalid"},
			exitcode.Usage, "INVALID_CONTEXT_NAME",
		},
		{
			"missing site",
			[]string{"context", "create", "work"},
			exitcode.Usage, "MISSING_REQUIRED_FLAG",
		},
		{
			"bad site",
			[]string{"context", "create", "work", "--site", "ftp://acme"},
			exitcode.Usage, "INVALID_SITE",
		},
		{
			"unknown context",
			[]string{"context", "use", "nope"},
			exitcode.NotFound, "UNKNOWN_CONTEXT",
		},
		{
			"show unknown context",
			[]string{"context", "show", "nope"},
			exitcode.NotFound, "UNKNOWN_CONTEXT",
		},
		{
			"delete unknown context",
			[]string{"context", "delete", "nope", "--yes"},
			exitcode.NotFound, "UNKNOWN_CONTEXT",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := run(t, env, tc.args...)
			if got.exit != tc.exit {
				t.Errorf("exit = %v, want %v\nstderr: %s", got.exit, tc.exit, got.stderr)
			}
			if got.stdout != "" {
				t.Errorf("a failing command wrote to stdout:\n%s", got.stdout)
			}
			if !strings.Contains(got.stderr, "<code>"+tc.code+"</code>") {
				t.Errorf("stderr does not carry %s:\n%s", tc.code, got.stderr)
			}
		})
	}
}

// TestAuthLifecycle is the round trip: log in, see the status, get the token,
// log out.
func TestAuthLifecycle(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")

	status := mustRun(t, env, "auth", "status")
	if !strings.Contains(status.stdout, `authenticated="false"`) {
		t.Errorf("a fresh setup reported authenticated:\n%s", status.stdout)
	}

	login := runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid",
		"--email", "ada@example.com", "--token-stdin")
	if login.exit != exitcode.OK {
		t.Fatalf("login: exit = %v\nstderr: %s", login.exit, login.stderr)
	}
	// Even the success output must not echo what was just stored.
	if strings.Contains(login.stdout, theToken) {
		t.Fatalf("login echoed the token:\n%s", login.stdout)
	}

	status = mustRun(t, env, "auth", "status")
	if !strings.Contains(status.stdout, `authenticated="true"`) {
		t.Errorf("the stored credential was not found:\n%s", status.stdout)
	}
	if !strings.Contains(status.stdout, `scheme="basic"`) {
		t.Errorf("an email plus a token did not become basic auth:\n%s", status.stdout)
	}
	if strings.Contains(status.stdout, theToken) {
		t.Fatalf("auth status revealed the token:\n%s", status.stdout)
	}

	// `auth token` is the one place a secret is the requested output.
	token := mustRun(t, env, "auth", "token")
	if !strings.Contains(token.stdout, "Basic ") {
		t.Errorf("auth token did not produce a header value:\n%s", token.stdout)
	}

	// The recipe in this command's own help, run. It used to be
	// `curl -H "Authorization: $(jr auth token)"`, which hands curl an XML
	// document: the value is one field of a record, and a record renders like
	// every other record. A worked example is a claim about what happens when
	// somebody types it, and nothing had.
	tsv := mustRun(t, env, "auth", "token", "--format", "tsv")
	var header string
	for line := range strings.SplitSeq(tsv.stdout, "\n") {
		if field, value, ok := strings.Cut(line, "\t"); ok && field == "authorization" {
			header = value
		}
	}
	if !strings.HasPrefix(header, "Basic ") {
		t.Errorf("the pipeline in `auth token --help` yielded %q from:\n%s",
			header, tsv.stdout)
	}

	// The other worked example, and the reason it exists: `--header` is the
	// one output of this command that a shell may capture whole. Everything
	// else here is a document, and a document interpolated into a header is a
	// malformed header that curl reports as status 000, which is
	// indistinguishable from a network failure. That is how an agent spent a
	// turn on it.
	bare := mustRun(t, env, "auth", "token", "--header")
	if !strings.HasPrefix(bare.stdout, "Authorization: Basic ") {
		t.Errorf("--header did not produce a header line:\n%q", bare.stdout)
	}
	if strings.Count(bare.stdout, "\n") != 1 || !strings.HasSuffix(bare.stdout, "\n") {
		t.Errorf("--header wrote more than one line:\n%q", bare.stdout)
	}
	if strings.Contains(bare.stdout, "<") || strings.Contains(bare.stdout, "\t") {
		t.Errorf("--header wrote a document:\n%q", bare.stdout)
	}
	if bare.stderr != "" {
		t.Errorf("--header wrote to stderr:\n%s", bare.stderr)
	}
	// The whole line is the header, so what a shell captures is what curl
	// takes. That is the entire claim.
	if name, value, ok := strings.Cut(strings.TrimSpace(bare.stdout), ": "); !ok ||
		name != "Authorization" || value != header {
		t.Errorf("--header and the tsv field disagree: %q vs %q", bare.stdout, header)
	}

	// --format asks how to encode a document and --header asks for something
	// that is not one. Accepting both would mean ignoring one of them.
	clash := run(t, env, "auth", "token", "--header", "--format", "json")
	if clash.exit != exitcode.Usage {
		t.Errorf("--header with --format exited %v, want %v", clash.exit, exitcode.Usage)
	}
	if clash.stdout != "" {
		t.Errorf("a refused --header wrote to stdout:\n%s", clash.stdout)
	}
	if !strings.Contains(clash.stderr, "HEADER_AND_FORMAT") {
		t.Errorf("the refusal did not name itself:\n%s", clash.stderr)
	}

	// JIRA_FORMAT is not the flag. It is set once for a whole shell, and
	// refusing an invocation because of it would make the setting a landmine.
	ambient := map[string]string{"JIRA_FORMAT": "json"}
	maps.Copy(ambient, env)
	withEnv := mustRun(t, ambient, "auth", "token", "--header")
	if !strings.HasPrefix(withEnv.stdout, "Authorization: Basic ") {
		t.Errorf("JIRA_FORMAT refused --header:\n%q", withEnv.stdout)
	}

	blocked := run(t, env, "auth", "logout", "--site", "acme.atlassian.invalid")
	if blocked.exit != exitcode.Blocked {
		t.Errorf("logout without --yes exited %v", blocked.exit)
	}

	mustRun(t, env, "auth", "logout", "--site", "acme.atlassian.invalid", "--yes")
	status = mustRun(t, env, "auth", "status")
	if !strings.Contains(status.stdout, `authenticated="false"`) {
		t.Errorf("the credential survived logout:\n%s", status.stdout)
	}
}

// TestAuthStatusNeverRevealsTheToken sweeps every format, because a redaction
// that holds in XML and leaks in JSON is not a redaction.
func TestAuthStatusNeverRevealsTheToken(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")
	runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")

	for _, format := range []string{"tsv", "xml", "json", "yaml"} {
		got := mustRun(t, env, "auth", "status", "--format", format)
		if strings.Contains(got.stdout, theToken) {
			t.Errorf("auth status --format %s revealed the token:\n%s", format, got.stdout)
		}
		if got.stderr != "" {
			t.Errorf("auth status --format %s wrote to stderr:\n%s", format, got.stderr)
		}
	}
}

// TestCredentialFromEnvironmentBeatsTheStore is the precedence a CI job depends
// on: supply a token in the environment and nothing on disk has to change.
func TestCredentialFromEnvironmentBeatsTheStore(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")
	runWithStdin(t, env, strings.NewReader("stored-token"),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")

	env["JIRA_API_TOKEN"] = "env-token"
	got := mustRun(t, env, "auth", "status")
	if !strings.Contains(got.stdout, `source="JIRA_API_TOKEN"`) {
		t.Errorf("the environment did not win:\n%s", got.stdout)
	}
}

// TestAuthStatusSaysWhetherTheCredentialIsSiteScoped tests the layer a user
// invokes, because that is the whole point of the attribute: the fact is only
// worth anything where somebody is already asking where their credential comes
// from.
//
// The store and the environment answer for the same site, one after the other,
// so the two spellings appear in one test and neither can be a constant. A
// credential from the store was looked up *for* acme; the exported token is
// merely the one that was found, and it would have been found just the same had
// config.toml — which is 0644 by design, and meant to be shared between
// machines — named a different host.
func TestAuthStatusSaysWhetherTheCredentialIsSiteScoped(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")
	runWithStdin(t, env, strings.NewReader("stored-token"),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")

	got := mustRun(t, env, "auth", "status")
	if !strings.Contains(got.stdout, `site-scoped="true"`) {
		t.Errorf("a credential from the store is not reported as site-scoped:\n%s", got.stdout)
	}

	env["JIRA_API_TOKEN"] = "env-token"
	got = mustRun(t, env, "auth", "status")
	if !strings.Contains(got.stdout, `site-scoped="false"`) {
		t.Errorf("an environment credential is reported as site-scoped, "+
			"though it is sent to whatever site is configured:\n%s", got.stdout)
	}
}

// TestLoginAndStatusAgreeOnWhetherTheCredentialIsSiteScoped holds the two
// commands that render one credential to one answer about it.
//
// A login stores the credential keyed by the site's host, so the credential it
// reports is the one a lookup for that site returns. It reported
// `site-scoped="false"` and `auth status` reported `true` a moment later, for
// the same site and the same store: a consumer reading the login result
// believed the credential followed whatever site an invocation resolved, which
// is the environment's behaviour and not the store's.
//
// Both answers are asserted, in one test, so neither can be fixed by moving the
// other.
func TestLoginAndStatusAgreeOnWhetherTheCredentialIsSiteScoped(t *testing.T) {
	env := session(t)
	login := runWithStdin(t, env, strings.NewReader("stored-token"),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")
	if login.exit != exitcode.OK {
		t.Fatalf("login: %v\n%s", login.exit, login.stderr)
	}
	status := mustRun(t, env, "auth", "status", "--site", "acme.atlassian.invalid")

	const scoped = `site-scoped="true"`
	if !strings.Contains(status.stdout, scoped) {
		t.Fatalf("a credential from the store is not reported as site-scoped:\n%s", status.stdout)
	}
	if !strings.Contains(login.stdout, scoped) {
		t.Errorf("the login reports the credential it stored differently from the status that reads it back:\n"+
			"login:\n%s\nstatus:\n%s", login.stdout, status.stdout)
	}
}

// TestLogoutCannotRemoveAnEnvironmentCredential stops `auth logout` reporting
// success while the site stays authenticated.
func TestLogoutCannotRemoveAnEnvironmentCredential(t *testing.T) {
	env := session(t)
	env["JIRA_API_TOKEN"] = theToken

	got := run(t, env, "auth", "logout", "--site", "acme.atlassian.invalid", "--yes")
	if got.exit != exitcode.NotFound {
		t.Errorf("exit = %v, want %v\nstderr: %s", got.exit, exitcode.NotFound, got.stderr)
	}
	if !strings.Contains(got.stderr, "NO_STORED_CREDENTIAL") {
		t.Errorf("stderr does not explain what happened:\n%s", got.stderr)
	}
}

// TestTokenIsNotAcceptedOnTheCommandLine is why login reads stdin: a token in
// an argument lands in the shell history and the process list.
func TestTokenIsNotAcceptedOnTheCommandLine(t *testing.T) {
	env := session(t)
	got := run(t, env, "auth", "login", "--no-verify",
		"--site", "acme.atlassian.invalid", "--token", theToken)
	if got.exit != exitcode.Usage {
		t.Errorf("exit = %v, want %v", got.exit, exitcode.Usage)
	}
	if !strings.Contains(got.stderr, "unknown flag") {
		t.Errorf("--token appears to exist:\n%s", got.stderr)
	}
}

func TestLoginRejectsEmptyStdin(t *testing.T) {
	env := session(t)
	got := runWithStdin(t, env, strings.NewReader("   \n"),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")
	if got.exit != exitcode.Usage {
		t.Errorf("exit = %v, want %v\nstderr: %s", got.exit, exitcode.Usage, got.stderr)
	}
	if !strings.Contains(got.stderr, "EMPTY_TOKEN") {
		t.Errorf("stderr does not say stdin was empty:\n%s", got.stderr)
	}
}

// TestLoginTrimsTheToken matters because `echo` adds a newline, and a token
// with one fails authentication in a way that looks like a wrong token.
func TestLoginTrimsTheToken(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")
	if got := runWithStdin(t, env, strings.NewReader(theToken+"\n"),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin"); got.exit != exitcode.OK {
		t.Fatalf("login: %v\n%s", got.exit, got.stderr)
	}

	token := mustRun(t, env, "auth", "token")
	if strings.Contains(token.stdout, theToken+"\\n") {
		t.Errorf("the trailing newline was stored:\n%s", token.stdout)
	}
}

// TestCredentialFileIsNotWorldReadable checks the mode through the real
// command path, not just the store's unit test.
func TestCredentialFileIsNotWorldReadable(t *testing.T) {
	env := session(t)
	runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")

	path := filepath.Join(env["XDG_STATE_HOME"], "jr", "credentials.toml")
	if runtime.GOOS == "windows" {
		// No mode to read there. Reading the file back through the store runs
		// the store's ACL check on what this command path wrote, and
		// TestTheStoreIsPrivateToItsUserOnWindows holds the DACL itself.
		if _, ok, err := (auth.FileStore{Path: path}).Lookup("acme.atlassian.invalid"); err != nil || !ok {
			t.Errorf("the store refuses what auth login wrote: ok = %v, err = %v", ok, err)
		}
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("%s is mode %04o, want 0600", path, perm)
	}
}

// TestConfigFileNeverContainsACredential is the reason the two files are
// separate at all.
func TestConfigFileNeverContainsACredential(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")
	runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-stdin")

	data, err := os.ReadFile(filepath.Join(env["XDG_CONFIG_HOME"], "jr", "config.toml"))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if strings.Contains(string(data), theToken) {
		t.Fatalf("the credential reached the config file:\n%s", data)
	}
}

// TestReadOnlyContextIsReportedAsSuch covers the latch through the CLI.
func TestReadOnlyContextIsReportedAsSuch(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "audit",
		"--site", "acme.atlassian.invalid", "--readonly")

	got := mustRun(t, env, "context", "show")
	if !strings.Contains(got.stdout, `readonly="true"`) {
		t.Errorf("the context is not reported read-only:\n%s", got.stdout)
	}

	// Omitting --readonly does not clear it.
	again := mustRun(t, env, "context", "show")
	if !strings.Contains(again.stdout, `readonly="true"`) {
		t.Errorf("read-only was cleared by omitting the flag:\n%s", again.stdout)
	}
}

func TestReadOnlyEnvIsVisible(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")
	env["JIRA_READONLY"] = "1"

	got := mustRun(t, env, "context", "show")
	if !strings.Contains(got.stdout, `readonly="true"`) {
		t.Errorf("JIRA_READONLY was ignored:\n%s", got.stdout)
	}
}

// TestNoContextIsAUsableState covers a first run: nothing configured yet, and
// the commands that need a site say so with a remedy rather than crashing.
func TestNoContextIsAUsableState(t *testing.T) {
	env := session(t)

	list := mustRun(t, env, "context", "list")
	if !strings.Contains(list.stdout, "name\t") {
		t.Errorf("an empty list produced no header:\n%s", list.stdout)
	}

	show := mustRun(t, env, "context", "show")
	if show.exit != exitcode.OK {
		t.Errorf("context show with nothing configured exited %v", show.exit)
	}

	needsSite := run(t, env, "auth", "status")
	if needsSite.exit != exitcode.Usage {
		t.Errorf("auth status with no site exited %v, want %v",
			needsSite.exit, exitcode.Usage)
	}
	if !strings.Contains(needsSite.stderr, "NO_SITE") {
		t.Errorf("stderr does not name the problem:\n%s", needsSite.stderr)
	}
	if !strings.Contains(needsSite.stderr, "--site") {
		t.Errorf("the remedy does not name the flag:\n%s", needsSite.stderr)
	}
}

// TestConfigIsHandEditable checks the file a user is invited to open.
func TestConfigIsHandEditable(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work",
		"--site", "acme.atlassian.invalid", "--project", "ENG")

	data, err := os.ReadFile(filepath.Join(env["XDG_CONFIG_HOME"], "jr", "config.toml"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "#") {
		t.Errorf("the config has no explanatory header:\n%s", text)
	}
	for _, want := range []string{"current", "[contexts.work]", "acme.atlassian.invalid", "ENG"} {
		if !strings.Contains(text, want) {
			t.Errorf("the config is missing %q:\n%s", want, text)
		}
	}
}

// TestHandEditedConfigIsRead closes the loop: what the tool invites a user to
// edit, it must then read back.
func TestHandEditedConfigIsRead(t *testing.T) {
	env := session(t)
	dir := filepath.Join(env["XDG_CONFIG_HOME"], "jr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	handWritten := `
current = "byhand"

[contexts.byhand]
site = "hand.atlassian.invalid"
project = "HAND"
readonly = true
`
	if err := os.WriteFile(filepath.Join(dir, "config.toml"),
		[]byte(handWritten), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	got := mustRun(t, env, "context", "show")
	for _, want := range []string{`name="byhand"`, `project="HAND"`, `readonly="true"`} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("the hand-written config was not read (%q):\n%s", want, got.stdout)
		}
	}
}

// TestTokenFile covers the alternative to a pipe, for a secret manager that
// writes to disk or a shell where quoting a pipeline is awkward.
func TestTokenFile(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")

	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(theToken+"\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	got := run(t, env, "auth", "login", "--no-verify",
		"--site", "acme.atlassian.invalid", "--email", "ada@example.com",
		"--token-file", path)
	if got.exit != exitcode.OK {
		t.Fatalf("exit = %v\nstderr: %s", got.exit, got.stderr)
	}
	if strings.Contains(got.stdout, theToken) {
		t.Fatal("login echoed the token")
	}

	status := mustRun(t, env, "auth", "status")
	if !strings.Contains(status.stdout, `authenticated="true"`) {
		t.Errorf("the token file was not stored:\n%s", status.stdout)
	}
}

// TestTokenFileDashMeansStdin follows the universal convention.
func TestTokenFileDashMeansStdin(t *testing.T) {
	env := session(t)
	got := runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid", "--token-file", "-")
	if got.exit != exitcode.OK {
		t.Fatalf("exit = %v\nstderr: %s", got.exit, got.stderr)
	}
}

// TestNoTokenSourceIsRefusedWithEveryOption is the fix for the failure that
// reads as a hang: the command says what it needs instead of waiting.
func TestNoTokenSourceIsRefusedWithEveryOption(t *testing.T) {
	env := session(t)
	got := run(t, env, "auth", "login", "--no-verify", "--site", "acme.atlassian.invalid")
	if got.exit != exitcode.Usage {
		t.Fatalf("exit = %v, want %v\nstderr: %s", got.exit, exitcode.Usage, got.stderr)
	}
	if !strings.Contains(got.stderr, "NO_TOKEN_SOURCE") {
		t.Errorf("stderr does not name the problem:\n%s", got.stderr)
	}
	// Every way in has to be listed, because "it did nothing" is the least
	// actionable failure there is.
	for _, want := range []string{"--token-stdin", "--token-file", "JIRA_API_TOKEN"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("the remedy does not mention %q:\n%s", want, got.stderr)
		}
	}
}

func TestAmbiguousTokenSourceIsRefused(t *testing.T) {
	env := session(t)
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(theToken), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	got := runWithStdin(t, env, strings.NewReader("other"),
		"auth", "login", "--no-verify", "--site", "acme.atlassian.invalid",
		"--token-stdin", "--token-file", path)
	if got.exit != exitcode.Usage {
		t.Errorf("exit = %v, want %v", got.exit, exitcode.Usage)
	}
	// Picking one silently would store a credential the caller cannot identify.
	if !strings.Contains(got.stderr, "AMBIGUOUS_TOKEN_SOURCE") {
		t.Errorf("stderr does not explain the conflict:\n%s", got.stderr)
	}
}

func TestMissingTokenFileIsAUsageError(t *testing.T) {
	env := session(t)
	got := run(t, env, "auth", "login", "--no-verify",
		"--site", "acme.atlassian.invalid", "--token-file", "/nonexistent/token")
	if got.exit != exitcode.Usage {
		t.Errorf("exit = %v, want %v", got.exit, exitcode.Usage)
	}
	if !strings.Contains(got.stderr, "TOKEN_FILE_UNREADABLE") {
		t.Errorf("stderr does not name the problem:\n%s", got.stderr)
	}
}

// TestLoginCreatesTheFirstContext closes the gap that made `auth login --site X`
// succeed and the very next command report "no Jira site configured". Storing a
// credential for a site and then acting as though the site was never mentioned
// is the tool ignoring input it accepted.
func TestLoginCreatesTheFirstContext(t *testing.T) {
	env := session(t)

	got := runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "jira.corp.invalid", "--token-stdin")
	if got.exit != exitcode.OK {
		t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
	}
	// The name is derived from the host's first label, and the output says so
	// rather than leaving the caller to discover it.
	if !strings.Contains(got.stdout, `context="jira"`) {
		t.Errorf("login did not report the context it created:\n%s", got.stdout)
	}

	list := mustRun(t, env, "context", "list")
	if !strings.Contains(list.stdout, "https://jira.corp.invalid") {
		t.Errorf("no context was created:\n%s", list.stdout)
	}

	// And the site now resolves, which is the whole point.
	show := mustRun(t, env, "context", "show")
	if !strings.Contains(show.stdout, `site="https://jira.corp.invalid"`) {
		t.Errorf("the site does not resolve after login:\n%s", show.stdout)
	}
}

// TestLoginGivesANewSiteItsOwnContext is issue 206. With a context already
// defined, a login to a site none of them names stored the credential, said
// authenticated="true", and made nothing a --context could reach. A context
// for a site nobody named guesses nothing and changes nothing that exists, so
// it is made; the current one is left alone, because a login that moved every
// bare command to another site would be worse than the gap.
func TestLoginGivesANewSiteItsOwnContext(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work",
		"--site", "acme.atlassian.invalid", "--project", "ENG")

	got := runWithStdin(t, env, strings.NewReader(theToken),
		"auth", "login", "--no-verify", "--site", "other.atlassian.invalid", "--token-stdin")
	if got.exit != exitcode.OK {
		t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stdout, `context="other"`) {
		t.Errorf("login did not report the context it created:\n%s", got.stdout)
	}
	if got.stderr != "" {
		t.Errorf("a login that made its context warned:\n%s", got.stderr)
	}

	reached := mustRun(t, env, "--context", "other", "context", "show")
	if !strings.Contains(reached.stdout, `site="https://other.atlassian.invalid"`) {
		t.Errorf("the new context does not name the site:\n%s", reached.stdout)
	}
	show := mustRun(t, env, "context", "show")
	if !strings.Contains(show.stdout, `name="work"`) || !strings.Contains(show.stdout, `project="ENG"`) {
		t.Errorf("the current context changed:\n%s", show.stdout)
	}
}

// TestLoginLeavesASiteThatHasAContextAlone is the half of the old rule that
// stands: a context already naming the site reaches the credential, so there
// is nothing to make and nothing to say. Naming is the host without regard to
// case, with the scheme and a trailing slash ignored, and the path exact.
func TestLoginLeavesASiteThatHasAContextAlone(t *testing.T) {
	for _, site := range []string{
		"acme.atlassian.invalid",
		"ACME.Atlassian.invalid/",
		"http://acme.atlassian.invalid",
	} {
		t.Run(site, func(t *testing.T) {
			env := session(t)
			mustRun(t, env, "context", "create", "work", "--site", "acme.atlassian.invalid")

			got := runWithStdin(t, env, strings.NewReader(theToken),
				"auth", "login", "--no-verify", "--site", site, "--token-stdin")
			if got.exit != exitcode.OK {
				t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
			}
			if strings.Contains(got.stdout, "context=") || got.stderr != "" {
				t.Errorf("login acted on a site a context names:\nstdout: %s\nstderr: %s",
					got.stdout, got.stderr)
			}
			list := mustRun(t, env, "context", "list", "--format", "tsv")
			if n := strings.Count(list.stdout, "\n") - 1; n != 1 {
				t.Errorf("%d contexts after login, want 1:\n%s", n, list.stdout)
			}
		})
	}
}

// TestLoginSaysWhenTheNameIsTaken is the collision, and it is the common case:
// the name is the host's first label, and Data Center hosts start with jira.
// The context holding it names another site, here the same host under a
// different path, so it is neither this site's context nor one to replace.
// Nothing is made, and the warning says why and names both ways out.
func TestLoginSaysWhenTheNameIsTaken(t *testing.T) {
	for _, site := range []string{"jira.beta.invalid", "jira.alpha.invalid"} {
		t.Run(site, func(t *testing.T) {
			env := session(t)
			mustRun(t, env, "context", "create", "jira", "--site", "jira.alpha.invalid/jira")

			got := runWithStdin(t, env, strings.NewReader(theToken),
				"auth", "login", "--no-verify", "--site", site, "--token-stdin")
			if got.exit != exitcode.OK {
				t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
			}
			if strings.Contains(got.stdout, "context=") {
				t.Errorf("login reported a context it could not have made:\n%s", got.stdout)
			}
			// The warning is XML, so the placeholder arrives as &lt;name&gt;.
			warning := html.UnescapeString(got.stderr)
			for _, want := range []string{
				"CONTEXT_NOT_CREATED", `"jira"`, "https://jira.alpha.invalid/jira",
				"--context-name", "context create <name> --site https://" + site,
			} {
				if !strings.Contains(warning, want) {
					t.Errorf("the warning does not say %q:\n%s", want, got.stderr)
				}
			}

			kept := mustRun(t, env, "context", "show", "jira")
			if !strings.Contains(kept.stdout, `site="https://jira.alpha.invalid/jira"`) {
				t.Errorf("the context holding the name was changed:\n%s", kept.stdout)
			}
		})
	}
}

// TestLoginContextNameNamesTheContext is the way out of the collision, and it
// holds wherever a derived name would have been used.
func TestLoginContextNameNamesTheContext(t *testing.T) {
	t.Run("beside a context holding the derived name", func(t *testing.T) {
		env := session(t)
		mustRun(t, env, "context", "create", "jira", "--site", "jira.alpha.invalid")

		got := runWithStdin(t, env, strings.NewReader(theToken), "auth", "login", "--no-verify",
			"--site", "jira.beta.invalid", "--context-name", "beta", "--token-stdin")
		if got.exit != exitcode.OK {
			t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
		}
		if !strings.Contains(got.stdout, `context="beta"`) || got.stderr != "" {
			t.Errorf("login did not make the named context, quietly:\nstdout: %s\nstderr: %s",
				got.stdout, got.stderr)
		}
		show := mustRun(t, env, "context", "show")
		if !strings.Contains(show.stdout, `name="jira"`) {
			t.Errorf("the current context changed:\n%s", show.stdout)
		}
	})
	t.Run("as the first context", func(t *testing.T) {
		env := session(t)
		got := runWithStdin(t, env, strings.NewReader(theToken), "auth", "login", "--no-verify",
			"--site", "jira.beta.invalid", "--context-name", "beta", "--token-stdin")
		if got.exit != exitcode.OK || !strings.Contains(got.stdout, `context="beta"`) {
			t.Fatalf("login: exit = %v\nstdout: %s\nstderr: %s", got.exit, got.stdout, got.stderr)
		}
		show := mustRun(t, env, "context", "show")
		if !strings.Contains(show.stdout, `name="beta"`) {
			t.Errorf("the first context is not the named one:\n%s", show.stdout)
		}
	})
	// A name asked for is made even where another context names the site: two
	// contexts on one site is how a site is used in two modes.
	t.Run("beside another context on the same site", func(t *testing.T) {
		env := session(t)
		mustRun(t, env, "context", "create", "work", "--site", "jira.beta.invalid")
		got := runWithStdin(t, env, strings.NewReader(theToken), "auth", "login", "--no-verify",
			"--site", "jira.beta.invalid", "--context-name", "audit", "--token-stdin")
		if got.exit != exitcode.OK || !strings.Contains(got.stdout, `context="audit"`) {
			t.Fatalf("login: exit = %v\nstdout: %s\nstderr: %s", got.exit, got.stdout, got.stderr)
		}
	})
	// The name already belongs to this site, so what was asked for exists.
	t.Run("naming this site's own context", func(t *testing.T) {
		env := session(t)
		mustRun(t, env, "context", "create", "beta", "--site", "jira.beta.invalid", "--project", "ENG")
		got := runWithStdin(t, env, strings.NewReader(theToken), "auth", "login", "--no-verify",
			"--site", "jira.beta.invalid", "--context-name", "beta", "--token-stdin")
		if got.exit != exitcode.OK || got.stderr != "" {
			t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
		}
		kept := mustRun(t, env, "context", "show", "beta")
		if !strings.Contains(kept.stdout, `project="ENG"`) {
			t.Errorf("the context was replaced:\n%s", kept.stdout)
		}
	})
}

// TestLoginRefusesAContextNameThatCannotBeHonored refuses before anything is
// verified or stored. A name another site's context holds would replace that
// context if it reached Config.Set, and storing the credential while refusing
// the name would be half a login.
func TestLoginRefusesAContextNameThatCannotBeHonored(t *testing.T) {
	for _, tc := range []struct {
		name, code string
	}{
		{name: "jira", code: "CONTEXT_NAME_TAKEN"},
		{name: "Bad Name", code: "INVALID_CONTEXT_NAME"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			env := session(t)
			mustRun(t, env, "context", "create", "jira", "--site", "jira.alpha.invalid")

			got := runWithStdin(t, env, strings.NewReader(theToken), "auth", "login", "--no-verify",
				"--site", "jira.beta.invalid", "--context-name", tc.name, "--token-stdin")
			if got.exit != exitcode.Usage || !strings.Contains(got.stderr, tc.code) {
				t.Fatalf("exit = %v, want %v with %s\nstderr: %s", got.exit, exitcode.Usage, tc.code, got.stderr)
			}
			status := run(t, env, "auth", "status", "--site", "jira.beta.invalid")
			if !strings.Contains(status.stdout, `authenticated="false"`) {
				t.Errorf("the credential was stored by a refused login:\n%s", status.stdout)
			}
			kept := mustRun(t, env, "context", "show", "jira")
			if !strings.Contains(kept.stdout, `site="https://jira.alpha.invalid"`) {
				t.Errorf("the context holding the name was changed:\n%s", kept.stdout)
			}
		})
	}
}

// TestContextNameIsDerivedFromTheHost covers the fallback for a host whose
// first label would not be a usable context name.
func TestContextNameIsDerivedFromTheHost(t *testing.T) {
	cases := map[string]string{
		"jira.corp.invalid":      "jira",
		"acme.atlassian.invalid": "acme",
		"127.0.0.1:8080":         "default",
		"localhost:8080":         "localhost",
	}
	for host, want := range cases {
		t.Run(host, func(t *testing.T) {
			env := session(t)
			got := runWithStdin(t, env, strings.NewReader(theToken),
				"auth", "login", "--no-verify", "--site", host, "--token-stdin")
			if got.exit != exitcode.OK {
				t.Fatalf("login: exit = %v\nstderr: %s", got.exit, got.stderr)
			}
			if !strings.Contains(got.stdout, `context="`+want+`"`) {
				t.Errorf("context name for %s is not %q:\n%s", host, want, got.stdout)
			}
		})
	}
}

// TestContextListTruncatesAndSaysSo is the local half of the exit-3 contract.
//
// `context list` reads the config file rather than Jira, which is exactly why
// it was the one paginated command with no truncation test: there is no
// cassette to write and no deployment to split, so it looks like nothing could
// go wrong. It declares exit 3 like every other paginated command and has to be
// able to produce one.
//
// End to end through cli.Main rather than through the command, so the exit code
// is the real exit code and the warning is on the real stderr. That is the pair
// a script checks, and a test that only inspected the document would pass with
// either of them missing.
func TestContextListTruncatesAndSaysSo(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "work",
		"--site", "acme.atlassian.invalid", "--project", "ENG")
	mustRun(t, env, "context", "create", "personal",
		"--site", "personal.atlassian.invalid", "--project", "HOME")

	// Two contexts, one asked for. Whole first, so the truncation below is the
	// bound doing it rather than the fixture being short.
	if whole := mustRun(t, env, "context", "list"); strings.Count(
		strings.TrimRight(whole.stdout, "\n"), "\n",
	) != 2 {
		t.Fatalf("want a header and two rows before bounding:\n%s", whole.stdout)
	}

	got := run(t, env, "context", "list", "--limit", "1")
	if got.exit != exitcode.Partial {
		t.Errorf("exit = %v, want PARTIAL: a cut list reported itself whole\n%s",
			got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, render.TruncatedCode) {
		t.Errorf("stderr does not carry %s:\n%s", render.TruncatedCode, got.stderr)
	}
	if rows := strings.Count(strings.TrimRight(got.stdout, "\n"), "\n"); rows != 1 {
		t.Errorf("emitted %d rows under --limit 1, want 1:\n%s", rows, got.stdout)
	}
}

// TestAnExplicitSiteIsNotBlamedOnAContext covers a diagnostic that pointed at
// the wrong file.
//
// `--site` is declared twice: as a persistent flag and again on each auth
// command, where it is required. Cobra binds the command-local one, so the
// value never reached a.site, and explainSite fell through to the context and
// reported that the site "came from context X" — against a context naming a
// different host entirely. Somebody following that would edit a context that
// had nothing to do with their request.
func TestAnExplicitSiteIsNotBlamedOnAContext(t *testing.T) {
	env := session(t)
	mustRun(t, env, "context", "create", "other", "--site", "elsewhere.invalid")

	got := runWithStdin(t, env, strings.NewReader("tok"),
		"auth", "login", "--site", "nothing-here.invalid", "--token-stdin")

	if strings.Contains(got.stderr, "came from context") {
		t.Errorf("an explicit --site was blamed on a context:\n%s", got.stderr)
	}
	if !strings.Contains(got.stderr, "came from --site") {
		t.Errorf("the failure does not say where the site came from:\n%s", got.stderr)
	}
	// And the context that had nothing to do with it is not named at all.
	if strings.Contains(got.stderr, "elsewhere.invalid") {
		t.Errorf("an unrelated context's site appears in the failure:\n%s", got.stderr)
	}
}

// TestABasicCredentialAgainstDataCenterExplainsItself covers the commonest way
// to get a Data Center login wrong, and the one where the stock advice is
// actively misleading.
//
// Pairing --email with a personal access token makes jr send Basic. The token is
// good; Data Center wants it as a bearer token. A bare 401 says "Jira rejected
// the credentials" and suggests the token has expired, which sends somebody to
// regenerate a credential that already works.
func TestABasicCredentialAgainstDataCenterExplainsItself(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/serverInfo") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"deploymentType":"Server","version":"9.12.0"}`)
			return
		}
		// Every other request is the credential check, and it refuses.
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	env := session(t)
	got := runWithStdin(t, env, strings.NewReader("a-personal-access-token"),
		"auth", "login", "--site", server.URL,
		"--email", "ada@example.invalid", "--token-stdin")

	if got.exit != exitcode.Auth {
		t.Fatalf("exit = %v, want %v\n%s", got.exit, exitcode.Auth, got.stderr)
	}
	if !strings.Contains(got.stderr, "sent as Basic") {
		t.Errorf("the failure does not say how the credential was sent:\n%s", got.stderr)
	}
	if !strings.Contains(got.stderr, "without --email") {
		t.Errorf("the remedy does not name the flag to drop:\n%s", got.stderr)
	}
	// The stock advice is what made this worth fixing: it points at a token
	// that is not the problem.
	if strings.Contains(got.stderr, "has not expired") {
		t.Errorf("the failure still blames the token:\n%s", got.stderr)
	}
}

// TestAFailedRequestNamesWhereTheCredentialCameFrom is the other half of the
// same misleading remedy.
//
// The environment wins over the credential store and is not tied to a site, so
// somebody who has just run `auth login` successfully can still be sending a
// different token — one left over from another Jira — to the site they are
// pointing at. The stock advice for a 401 is "run `jr auth login`", which they
// did, seconds ago, and which changes nothing.
func TestAFailedRequestNamesWhereTheCredentialCameFrom(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"errorMessages":[],"errors":{}}`)
	}))
	defer server.Close()

	env := session(t)
	mustRun(t, env, "context", "create", "probe", "--site", server.URL)
	env["JIRA_API_TOKEN"] = "a-token-for-somewhere-else"

	got := run(t, env, "issue", "list", "--project", "ENG")

	if !strings.Contains(got.stderr, "the credential came from JIRA_API_TOKEN") {
		t.Errorf("the failure does not say which credential was sent:\n%s", got.stderr)
	}
	if !strings.Contains(got.stderr, "overrides the credential store") {
		t.Errorf("the remedy does not explain the precedence:\n%s", got.stderr)
	}
	// The token itself must not appear, decoration or not.
	if strings.Contains(got.stderr, "a-token-for-somewhere-else") {
		t.Errorf("the credential leaked into the failure:\n%s", got.stderr)
	}
}

// TestAContextSendsTheCredentialItNames is `context create --credential`, which
// was stored, shown back by `context show`, and read by nothing: every request
// was authorized from the site's own entry, and `auth status` reported that one
// too. Two entries are stored, one under the site's host and one under another
// key, and the context names the second.
func TestAContextSendsTheCredentialItNames(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	env := session(t)
	login := func(site, token string) {
		t.Helper()
		got := runWithStdin(t, env, strings.NewReader(token),
			"auth", "login", "--site", site, "--token-stdin", "--no-verify")
		if got.exit != exitcode.OK {
			t.Fatalf("auth login --site %s: exit %v\n%s", site, got.exit, got.stderr)
		}
	}
	login(server.URL, "the-sites-own-token")
	login("https://named.invalid", "the-named-token")
	mustRun(t, env, "context", "create", "probe", "--site", server.URL,
		"--credential", "named.invalid")

	_ = run(t, env, "--context", "probe", "issue", "list", "--project", "ENG")
	mu.Lock()
	sent := slices.Clone(seen)
	mu.Unlock()
	if len(sent) == 0 {
		t.Fatal("the run sent nothing, so there is no credential to read")
	}
	for _, header := range sent {
		if header != "Bearer the-named-token" {
			t.Errorf("a request carried %q, want the credential the context names", header)
		}
	}

	// The readers of "which credential would be sent" agree with the request.
	got := mustRun(t, env, "--context", "probe", "auth", "token", "--format", "json")
	if !strings.Contains(got.stdout, "the-named-token") {
		t.Errorf("auth token does not print the credential the context names:\n%s", got.stdout)
	}
	got = mustRun(t, env, "--context", "probe", "auth", "token", "--site", server.URL,
		"--format", "json")
	if !strings.Contains(got.stdout, "the-named-token") {
		t.Errorf("auth token --site <the context's site> left the context's credential:\n%s",
			got.stdout)
	}

	// Pointed somewhere else, the context's credential is not sent there: the
	// other site gets its own entry, and with none it is refused.
	got = run(t, env, "--context", "probe", "--site", "https://elsewhere.invalid",
		"auth", "token", "--format", "json")
	if strings.Contains(got.stdout+got.stderr, "the-named-token") {
		t.Errorf("the context's credential went to a site it was not named for:\n%s%s",
			got.stdout, got.stderr)
	}
	if !strings.Contains(got.stderr, "NO_CREDENTIALS") {
		t.Errorf("a site with no entry of its own was not refused:\n%s", got.stderr)
	}
}
