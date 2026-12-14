//go:build write

package issue_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/idem"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// acceptingServer answers every request with status and body, the way Jira
// answers a write it has carried out, and counts what it was sent.
func acceptingServer(t *testing.T, status int, body string) (*transport.Client, *int) {
	t.Helper()
	var sent int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		sent++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	conn, err := transport.New(transport.Options{BaseURL: srv.URL, Retries: -1})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return conn, &sent
}

// assertLanded checks the error a write earns when Jira accepted it and its
// answer could not be read: an exit 9, not retryable, saying the write is
// done, and with a remedy that does not invite sending it again.
func assertLanded(t *testing.T, err error, code, done string) {
	t.Helper()
	if err == nil {
		t.Fatal("an answer that could not be read was reported as success")
	}
	e := errs.Coerce(err)
	if e.Code != code {
		t.Errorf("code = %q, want %q", e.Code, code)
	}
	if e.Exit != exitcode.Remote {
		t.Errorf("exit = %v, want %v", e.Exit, exitcode.Remote)
	}
	if e.Retryable {
		t.Errorf("%s is retryable, after a write Jira accepted: a retry applies it twice", e.Code)
	}
	if !strings.HasPrefix(e.Message, done) {
		t.Errorf("message %q does not lead with what happened, %q", e.Message, done)
	}
	if !strings.Contains(e.Remedy, "do not") {
		t.Errorf("remedy %q does not say to leave the write alone", e.Remedy)
	}
}

// TestAnAnswerAfterAnAcceptedWriteIsNeverRetryable is every write whose
// answer is decoded after Jira accepted it, answered in each of the two ways
// that cannot be read: a body naming nothing, and a timestamp this tool
// refuses. Every exit 9 used to be retryable, so each of these told an agent to
// send a write again that had already landed.
func TestAnAnswerAfterAnAcceptedWriteIsNeverRetryable(t *testing.T) {
	const badTime = `"created":"yesterday","updated":"yesterday","started":"yesterday"`
	cases := []struct {
		name, command string
		args          []string
		flags         map[string]string
		file          string
		status        int
		body          string
		code, done    string
	}{
		{
			name: "comment, empty", command: "issue.comment.add",
			args: []string{"ENG-101", "a new comment"}, status: 201, body: `{}`,
			code: "MALFORMED_COMMENT_RESPONSE", done: "the comment was added to ENG-101",
		},
		{
			name: "comment, bad created", command: "issue.comment.add",
			args: []string{"ENG-101", "a new comment"}, status: 201,
			body: `{"id":"10001","body":"a new comment",` + badTime + `}`,
			code: "MALFORMED_TIMESTAMP", done: "the comment was added to ENG-101",
		},
		{
			name: "worklog, empty", command: "issue.worklog.add",
			args: []string{"ENG-101", "3h"}, flags: map[string]string{"started": "2026-08-05T09:00:00Z"},
			status: 201, body: `{}`,
			code: "MALFORMED_WORKLOG_RESPONSE", done: "the worklog was added to ENG-101",
		},
		{
			name: "worklog, bad started", command: "issue.worklog.add",
			args: []string{"ENG-101", "3h"}, flags: map[string]string{"started": "2026-08-05T09:00:00Z"},
			status: 201, body: `{"id":"10001","timeSpentSeconds":10800,` + badTime + `}`,
			code: "MALFORMED_TIMESTAMP", done: "the worklog was added to ENG-101",
		},
		{
			name: "upload, empty", command: "issue.attachment.upload",
			args: []string{"ENG-101", "repro.py"}, file: "print('landed')\n",
			status: 200, body: `[]`,
			code: "MALFORMED_UPLOAD_RESPONSE", done: "the upload to ENG-101 was accepted",
		},
		{
			name: "upload, bad created", command: "issue.attachment.upload",
			args: []string{"ENG-101", "repro.py"}, file: "print('landed')\n",
			status: 200, body: `[{"id":"10001","filename":"repro.py","size":16,` + badTime + `}]`,
			code: "MALFORMED_TIMESTAMP", done: "the upload to ENG-101 was accepted",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conn, sent := acceptingServer(t, c.status, c.body)
			_, err := runWrite(t, site.DataCenter, conn, guardedWrite{
				command: c.command, args: c.args, flags: c.flags, file: c.file,
			}, nil)
			assertLanded(t, err, c.code, c.done)
			if *sent != 1 {
				t.Errorf("the write was sent %d times, want once", *sent)
			}
		})
	}
}

// TestACreateWhoseAnswerNamesNoIssueIsNotRetryable is the same for issue
// create, whose retry is the one that makes a second issue. The run after it
// still hears that an identical create landed: the ledger notes the create
// even though nothing in the answer could say which issue it made.
func TestACreateWhoseAnswerNamesNoIssueIsNotRetryable(t *testing.T) {
	cmd, _ := registry.Lookup("issue.create")
	ledger := &idem.Ledger{Path: filepath.Join(t.TempDir(), "idempotency.toml")}
	conn, sent := acceptingServer(t, 201, `{}`)

	var stderr strings.Builder
	run := func() error {
		flags := registry.NewFlags()
		flags.SetString("type", "Bug")
		flags.SetString("summary", "a summary")
		_, err := cmd.Run(t.Context(), &registry.Invocation{
			Jira: &stubSession{
				doer: &stubDoer{body: catalogueJSON}, conn: conn,
				kind: site.DataCenter, ledger: ledger,
			},
			Flags: flags, Stderr: &stderr, Progress: registry.NoProgress,
			Format: render.XML,
		})
		return err
	}

	assertLanded(t, run(), "MALFORMED_CREATE_RESPONSE", "the issue was created")
	if stderr.Len() != 0 {
		t.Errorf("the first create warned about something: %s", stderr.String())
	}

	_ = run()
	if *sent != 2 {
		t.Errorf("sent %d creates, want 2: an unkeyed repeat is warned about, not refused", *sent)
	}
	if !strings.Contains(stderr.String(), "POSSIBLE_DUPLICATE") {
		t.Errorf("the repeat did not hear that an identical create landed:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "did not say which issue") {
		t.Errorf("the warning names an issue nothing reported:\n%s", stderr.String())
	}
}
