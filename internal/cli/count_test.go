package cli_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/exitcode"
)

// countElement is the count a result.count document states, in XML.
var countElement = regexp.MustCompile(`<count matches="(\d+)" method="(\w+)"/>`)

// readCount is the number and the method a --count answer states.
func readCount(t *testing.T, stdout string) (int, string) {
	t.Helper()
	m := countElement.FindStringSubmatch(stdout)
	if m == nil {
		t.Fatalf("no count element in:\n%s", stdout)
	}
	n, _ := strconv.Atoi(m[1])
	return n, m[2]
}

// tsvRows is how many rows a TSV answer holds, its header aside.
func tsvRows(stdout string) int {
	return max(strings.Count(stdout, "\n")-1, 0)
}

// TestACountIsTheNumberOfRowsTheListWrites is the card's done-when, t248: the
// number --count states is the number of rows the same query lists, on both
// deployments, and it costs what the method it names says it costs.
//
// Data Center reports a total, so its count is one request whatever the size.
// Cloud's only count is an estimate, so its count is the walk: seven issues at
// two a page is four pages, the same four --limit all reads. A Cloud answer
// with no rows over one project also asks whether the project exists, which is
// one request more, as it is for the list.
//
// Each case lists first, which warms the deployment probe, so what the count
// is measured against is the count and nothing else.
func TestACountIsTheNumberOfRowsTheListWrites(t *testing.T) {
	for _, tc := range []struct {
		name, deployment string
		total            int
		method           string
		requests         int
	}{
		{name: "data center", deployment: "Server", total: 7, method: "total", requests: 1},
		{name: "cloud", deployment: "Cloud", total: 7, method: "walk", requests: 4},
		{name: "nothing on data center", deployment: "Server", total: 0, method: "total", requests: 1},
		{name: "nothing on cloud", deployment: "Cloud", total: 0, method: "walk", requests: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jira := newPagedJira(t, tc.deployment, tc.total)
			env := credentialed(t)
			mustRun(t, env, "context", "create", "work", "--site", jira.url, "--project", "ENG")

			listed := mustRun(t, env, "issue", "list", "--page-size", "2", "--limit", "all")
			rows := tsvRows(listed.stdout)
			if rows != tc.total {
				t.Fatalf("the list wrote %d rows of %d; the fake is not the site this "+
					"test assumes\n%s", rows, tc.total, listed.stdout)
			}

			before := jira.requests.Load()
			got := mustRun(t, env, "issue", "list", "--page-size", "2", "--count")
			n, method := readCount(t, got.stdout)
			if n != rows {
				t.Errorf("--count says %d and the list wrote %d rows", n, rows)
			}
			if method != tc.method {
				t.Errorf("method = %q, want %q", method, tc.method)
			}
			if made := int(jira.requests.Load() - before); made != tc.requests {
				t.Errorf("the count made %d requests, want %d", made, tc.requests)
			}
			if !strings.Contains(got.stdout, `kind="result.count" v="1"`) {
				t.Errorf("the answer is not a result.count v1 document:\n%s", got.stdout)
			}
		})
	}
}

// TestACountIsARecordInEveryFormat holds the answer to the record shape: with
// no --format it is XML, as every record is, and not the TSV the collection it
// replaces defaults to.
func TestACountIsARecordInEveryFormat(t *testing.T) {
	jira := newPagedJira(t, "Server", 7)
	env := credentialed(t)
	mustRun(t, env, "context", "create", "work", "--site", jira.url, "--project", "ENG")

	for format, want := range map[string]string{
		"":     `<count matches="7" method="total"/>`,
		"xml":  `<count matches="7" method="total"/>`,
		"json": `"matches": "7"`,
		"yaml": `matches: "7"`,
		"tsv":  "@matches\t7\n@method\ttotal\n",
	} {
		t.Run("format "+format, func(t *testing.T) {
			args := []string{"issue", "list", "--count"}
			if format != "" {
				args = append(args, "--format", format)
			}
			got := mustRun(t, env, args...)
			if !strings.Contains(got.stdout, want) {
				t.Errorf("no %q in:\n%s", want, got.stdout)
			}
		})
	}
}

// TestACountTheBudgetCutsShortIsNoNumber is the refusal the walk owes. Part of
// a count is a smaller number that looks exactly like the right one, so a walk
// --max-requests stops writes nothing to stdout and exits 3, and a budget that
// covers the walk answers.
func TestACountTheBudgetCutsShortIsNoNumber(t *testing.T) {
	jira := newPagedJira(t, "Cloud", 7)
	env := credentialed(t)
	mustRun(t, env, "context", "create", "work", "--site", jira.url, "--project", "ENG")
	_ = run(t, env, "issue", "list")

	cut := run(t, env, "--max-requests", "2", "issue", "list", "--page-size", "2", "--count")
	if cut.exit != exitcode.Partial {
		t.Fatalf("exit = %v, want 3\nstdout: %s\nstderr: %s", cut.exit, cut.stdout, cut.stderr)
	}
	if cut.stdout != "" {
		t.Errorf("a count the budget cut short wrote a number:\n%s", cut.stdout)
	}
	if !strings.Contains(cut.stderr, "REQUEST_BUDGET_EXCEEDED") {
		t.Errorf("stderr does not name the budget:\n%s", cut.stderr)
	}

	whole := mustRun(t, env, "--max-requests", "4", "issue", "list", "--page-size", "2", "--count")
	if n, _ := readCount(t, whole.stdout); n != 7 {
		t.Errorf("with the budget the walk needs, --count says %d, want 7", n)
	}
	if !strings.Contains(whole.stderr, "4 of 4 requests spent") {
		t.Errorf("a run under --max-requests did not say what it spent:\n%s", whole.stderr)
	}
}

// TestCountIsRefusedBesideWhatItWouldIgnore covers the refusals. Each flag
// here either names another output or shapes rows --count does not write, so
// accepting it would mean ignoring it. None of them may reach a search.
func TestCountIsRefusedBesideWhatItWouldIgnore(t *testing.T) {
	jira := newPagedJira(t, "Server", 7)
	env := credentialed(t)
	mustRun(t, env, "context", "create", "work", "--site", jira.url, "--project", "ENG")
	_ = run(t, env, "issue", "list")

	for _, tc := range []struct {
		args []string
		says string
	}{
		{[]string{"--limit", "10"}, "--limit"},
		{[]string{"--limit", "all"}, "--limit"},
		{[]string{"--page-token", "anything"}, "--page-token"},
		{[]string{"--sort", "updated"}, "--sort"},
		{[]string{"--order", "asc"}, "--order"},
		{[]string{"--field", "summary"}, "--field"},
		{[]string{"--no-context-fields"}, "--no-context-fields"},
		{[]string{"--url"}, "--url"},
		{[]string{"--age"}, "--age"},
		{[]string{"--precondition"}, "--precondition"},
		{[]string{"--lossy-body"}, "--lossy-body"},
		{[]string{"--with-comments"}, "--with-comments"},
		{[]string{"--explain"}, "--explain and --count"},
		{[]string{"--explain-cost"}, "--explain-cost and --count"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			before := jira.requests.Load()
			got := run(t, env, append([]string{"issue", "list", "--count"}, tc.args...)...)
			if got.exit != exitcode.Usage {
				t.Fatalf("exit = %v, want 2\nstdout: %s\nstderr: %s",
					got.exit, got.stdout, got.stderr)
			}
			if got.stdout != "" {
				t.Errorf("a refusal wrote to stdout:\n%s", got.stdout)
			}
			if !strings.Contains(got.stderr, tc.says) {
				t.Errorf("the refusal does not name %q:\n%s", tc.says, got.stderr)
			}
			if made := jira.requests.Load() - before; made != 0 {
				t.Errorf("a refused --count made %d requests", made)
			}
		})
	}

	// A bool given as false asks for nothing, which is what a tool call that
	// fills in every argument it was shown sends.
	got := mustRun(t, env, "issue", "list", "--count", "--url=false", "--with-comments=false")
	if n, _ := readCount(t, got.stdout); n != 7 {
		t.Errorf("--count beside two false bools says %d, want 7", n)
	}

	// --describe reads none of the invocation's flags, so it describes the
	// command a counted invocation names, as it would for any other flag.
	described := mustRun(t, env, "--describe", "issue", "list", "--count")
	if !strings.Contains(described.stdout, "result.count") {
		t.Errorf("--describe beside --count did not describe the command:\n%s",
			described.stdout)
	}
}

// TestCountOverAnUnknownProjectIsNotZero is the reason the Cloud walk asks
// about the project. Cloud's search answers a key it has never heard of with
// no rows at HTTP 200, so without the question a mistyped key counts as an
// empty project.
func TestCountOverAnUnknownProjectIsNotZero(t *testing.T) {
	url := cloudWithNothing(t)
	env := credentialed(t)
	mustRun(t, env, "context", "create", "work", "--site", url, "--project", "ENG")

	got := run(t, env, "issue", "list", "--project", "NOPE", "--count")
	if got.exit != exitcode.NotFound {
		t.Fatalf("exit = %v, want %v\nstdout: %s\nstderr: %s",
			got.exit, exitcode.NotFound, got.stdout, got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("an unknown project was counted:\n%s", got.stdout)
	}
	if !strings.Contains(got.stderr, "UNKNOWN_PROJECT") {
		t.Errorf("stderr does not say UNKNOWN_PROJECT:\n%s", got.stderr)
	}

	empty := mustRun(t, env, "issue", "list", "--count")
	if n, _ := readCount(t, empty.stdout); n != 0 {
		t.Errorf("a real project with nothing in it counts %d, want 0", n)
	}
}

// TestCountWithNoFilterIsStated holds --count to the guard --limit all has:
// every issue this credential can see is a question to ask with
// --all-projects, on both deployments alike.
func TestCountWithNoFilterIsStated(t *testing.T) {
	for _, deployment := range []string{"Server", "Cloud"} {
		t.Run(deployment, func(t *testing.T) {
			jira := newPagedJira(t, deployment, 7)
			env := credentialed(t)
			mustRun(t, env, "context", "create", "work", "--site", jira.url)

			got := run(t, env, "issue", "list", "--count")
			if got.exit != exitcode.Usage {
				t.Fatalf("exit = %v, want 2\nstdout: %s\nstderr: %s",
					got.exit, got.stdout, got.stderr)
			}
			for _, want := range []string{"UNCONSTRAINED_QUERY", "issue list --count"} {
				if !strings.Contains(got.stderr, want) {
					t.Errorf("stderr does not carry %q:\n%s", want, got.stderr)
				}
			}

			stated := mustRun(t, env, "issue", "list", "--count", "--all-projects")
			if n, _ := readCount(t, stated.stdout); n != 7 {
				t.Errorf("--all-projects --count says %d, want 7", n)
			}
		})
	}
}
