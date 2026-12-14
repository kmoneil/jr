//go:build write

package issue_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// withCreateScreen is a create's cassette with a recorded read of the create
// screen in front of it, once per create the test sends.
//
// A Data Center create reads its screen before it is sent (t411), and the
// creates recorded before that are POSTs alone, made by a binary that did not
// ask. Their bytes have not changed, so they are not re-recorded; the screen
// read comes from scripts/dc/record-createscreen.sh, against the same seed.
// Only the createmeta exchange is taken from it: that recording's serverInfo
// is not a request a create's replay sends.
//
// A fixture named as a recording is held to recordedConn's check; a
// constructed one, like create.datacenter.json, replays as itself.
func withCreateScreen(
	t *testing.T, fixture, screen string, creates int,
) (*transport.Client, *transport.Replayer) {
	t.Helper()
	cassette, err := transport.LoadCassette(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatalf("load %s: %v", fixture, err)
	}
	if strings.Contains(fixture, "-recorded.") && !cassette.Evidence() {
		t.Fatalf("%s is not a recording, so replaying it establishes nothing "+
			"about the API", fixture)
	}
	read, err := transport.LoadCassette(filepath.Join("testdata", screen))
	if err != nil {
		t.Fatalf("load %s: %v", screen, err)
	}
	if !read.Evidence() {
		t.Fatalf("%s is not a recording", screen)
	}
	var exchange []transport.Interaction
	for _, i := range read.Interactions {
		if strings.Contains(i.Request.Path, "/issue/createmeta/") {
			exchange = append(exchange, i)
		}
	}
	if len(exchange) == 0 {
		t.Fatalf("%s holds no createmeta exchange", screen)
	}
	var merged []transport.Interaction
	for range creates {
		merged = append(merged, exchange...)
	}
	cassette.Interactions = append(merged, cassette.Interactions...)

	replayer := transport.NewReplayer(cassette)
	conn, err := transport.New(transport.Options{
		BaseURL: "https://recorded.invalid", HTTPClient: replayer.Client(), Retries: -1,
	})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return conn, replayer
}

// runCreateIn validates and runs issue create against jira, with flags set.
func runCreateIn(
	t *testing.T, jira registry.Session, set func(registry.Flags),
) (*render.Doc, error) {
	t.Helper()
	cmd, ok := registry.Lookup("issue.create")
	if !ok {
		t.Fatal("issue create is not registered")
	}
	flags := registry.NewFlags()
	set(flags)
	inv := &registry.Invocation{
		Jira: jira, Flags: flags,
		Stderr: io.Discard, Stdout: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		return nil, err
	}
	return cmd.Run(t.Context(), inv)
}

// recordedTask is the create the screen recordings were made with
// (scripts/dc/record-createscreen.sh).
func recordedTask(dryRun bool, field string) func(registry.Flags) {
	return func(f registry.Flags) {
		f.SetString("project", "ENG")
		f.SetString("type", "Task")
		f.SetString("summary", "Recorded write path")
		f.SetBool("dry-run", dryRun)
		if field != "" {
			f.SetString("field", field)
		}
	}
}

// TestADataCenterCreateIsRefusedAFieldItsScreenDoesNotHold is t411 against the
// rig's own answer. Story Points is a field the site has and the seed leaves
// off the Task create screen, and Data Center refuses the create, "Field
// customfield_10106 cannot be set. It is not on the appropriate screen, or
// unknown.", after a dry run that approved it. The cassette holds no POST, so a
// create that was sent is a request outside the recording.
func TestADataCenterCreateIsRefusedAFieldItsScreenDoesNotHold(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		conn, replayer := recordedConn(t, "createscreen-refused-recorded.datacenter.json")
		_, err := runCreateIn(t,
			&stubSession{conn: conn, metaClient: conn, kind: site.DataCenter},
			recordedTask(dryRun, "Story Points=5"))

		if err == nil {
			t.Fatalf("dry-run=%v: a field the create screen does not hold was approved", dryRun)
		}
		e := errs.Coerce(err)
		if e.Code != "FIELD_NOT_ON_SCREEN" || e.Exit != exitcode.Usage {
			t.Fatalf("dry-run=%v: got %s exit %d, want FIELD_NOT_ON_SCREEN exit %d: %v",
				dryRun, e.Code, e.Exit, exitcode.Usage, err)
		}
		if want := "customfield_10106 (Story Points) is not on the create screen of ENG Task"; e.Message != want {
			t.Errorf("dry-run=%v: message = %q, want %q", dryRun, e.Message, want)
		}
		if !strings.Contains(e.Detail, "summary") || !strings.Contains(e.Detail, "customfield_10101 (Sprint)") {
			t.Errorf("dry-run=%v: detail does not list the screen it read: %q", dryRun, e.Detail)
		}
		if !strings.HasPrefix(e.Remedy, "nothing was sent") {
			t.Errorf("dry-run=%v: remedy = %q, want it to say nothing was sent", dryRun, e.Remedy)
		}
		if got := replayer.Unmatched(); len(got) != 0 {
			t.Errorf("dry-run=%v: sent something the recording does not hold: %v", dryRun, got)
		}
	}
}

// TestADataCenterCreateThatFitsItsScreenIsApproved is the same screen read
// with nothing off it, so the preview is what it was before the screen was
// read, and the read is the one recorded.
func TestADataCenterCreateThatFitsItsScreenIsApproved(t *testing.T) {
	conn, replayer := recordedConn(t, "createscreen-recorded.datacenter.json")
	doc, err := runCreateIn(t,
		&stubSession{conn: conn, metaClient: conn, kind: site.DataCenter},
		recordedTask(true, ""))
	if err != nil {
		t.Fatalf("a create its screen holds was refused: %v", err)
	}
	if doc.Kind != registry.KindDryRun {
		t.Errorf("kind = %q, want %q", doc.Kind, registry.KindDryRun)
	}
	if got := replayer.Unmatched(); len(got) != 0 {
		t.Errorf("sent something the recording does not hold: %v", got)
	}
	for _, u := range replayer.Unplayed() {
		if strings.Contains(u, "/createmeta/") {
			t.Errorf("the screen was never read: %s", u)
		}
	}
}

// screenSite is a Data Center whose Story create screen holds the typed fields
// and extra, which a test can change between runs as an administrator would,
// and which counts how often the screen's fields were read.
type screenSite struct {
	extra []string
	reads int
}

func (s *screenSite) Do(ctx context.Context, r transport.Request) (*transport.Response, error) {
	if strings.Contains(r.Path, "/createmeta/ENG/issuetypes/") {
		s.reads++
	}
	return createScreenServed{
		inner: &stubDoer{body: writeCatalogueJSON}, extra: s.extra,
	}.Do(ctx, r)
}

func storyPoints(dryRun bool) func(registry.Flags) {
	return func(f registry.Flags) {
		f.SetString("type", "Story")
		f.SetString("summary", "a summary")
		f.SetString("field", "Story Points=5")
		f.SetBool("dry-run", dryRun)
	}
}

// TestACachedScreenIsReadAgainBeforeItRefuses is the cache's half. The screen
// is cached for a day, so the one on disk can predate a field an
// administrator added this morning. A refusal is never made on it: a cached
// screen that lacks a field is read again from the site, and only that answer
// can refuse.
func TestACachedScreenIsReadAgainBeforeItRefuses(t *testing.T) {
	server := &screenSite{}
	meta := &site.Metadata{
		Client: server, Info: site.Info{Kind: site.DataCenter},
		Cache: &site.Cache{Dir: t.TempDir()},
	}
	if _, err := meta.CreateMeta(t.Context(), "ENG", "Story"); err != nil {
		t.Fatalf("prime the cache: %v", err)
	}
	session := &stubSession{
		doer: &stubDoer{body: writeCatalogueJSON}, meta: meta, kind: site.DataCenter,
	}

	// Added to the screen since the cache was written.
	server.extra = []string{"customfield_10111"}
	server.reads = 0
	if _, err := runCreateIn(t, session, storyPoints(true)); err != nil {
		t.Fatalf("refused on a cached screen the site has since changed: %v", err)
	}
	if server.reads != 1 {
		t.Errorf("the screen was read %d times after the cache, want once", server.reads)
	}

	// Taken off again, and the cache now holds it: a create the cached screen
	// approves goes to Jira on that answer, and costs nothing.
	server.extra = nil
	server.reads = 0
	if _, err := runCreateIn(t, session, storyPoints(true)); err != nil {
		t.Fatalf("a cached screen holding the field refused it: %v", err)
	}
	if server.reads != 0 {
		t.Errorf("a cached screen that approves was read again %d times", server.reads)
	}
}

// TestAFreshScreenIsNotReadTwice is the other side: a screen already read
// from the site this run, under --refresh, is the answer, and a refusal on it
// costs no second read.
func TestAFreshScreenIsNotReadTwice(t *testing.T) {
	server := &screenSite{}
	meta := &site.Metadata{
		Client: server, Info: site.Info{Kind: site.DataCenter},
		Cache: &site.Cache{Dir: t.TempDir()}, Refresh: true,
	}
	_, err := runCreateIn(t,
		&stubSession{doer: &stubDoer{body: writeCatalogueJSON}, meta: meta, kind: site.DataCenter},
		storyPoints(true))
	if code := errs.Coerce(err).Code; code != "FIELD_NOT_ON_SCREEN" {
		t.Fatalf("code = %q, want FIELD_NOT_ON_SCREEN: %v", code, err)
	}
	if server.reads != 1 {
		t.Errorf("the screen was read %d times, want once", server.reads)
	}
}

// TestACloudCreateIsNotHeldToCreatemeta is the deployment guard. On the
// sandbox a Subtask whose create screen lists neither priority nor Start date
// was created with both, and both were stored, so on Cloud the screen is
// Jira's to enforce and no screen is read.
func TestACloudCreateIsNotHeldToCreatemeta(t *testing.T) {
	server := &screenSite{}
	_, err := runCreateIn(t,
		&stubSession{
			doer: &stubDoer{body: writeCatalogueJSON}, metaClient: server,
			kind: site.Cloud,
		},
		storyPoints(true))
	if err != nil {
		t.Fatalf("a Cloud create was refused: %v", err)
	}
	if server.reads != 0 {
		t.Errorf("a Cloud create read its screen %d times", server.reads)
	}
}

// TestAParentIsLeftToJira is the field the check does not hold to the screen.
// Data Center lists parent on a sub-task type's screen alone, and refuses a
// parent on any other type for a reason a screen cannot fix, "Issue type 10002
// is not a sub-task but a parent is specified". A screen refusal would send
// the caller to an administrator for nothing.
func TestAParentIsLeftToJira(t *testing.T) {
	_, err := runCreateIn(t,
		&stubSession{doer: &stubDoer{body: writeCatalogueJSON}, kind: site.DataCenter},
		func(f registry.Flags) {
			f.SetString("type", "Task")
			f.SetString("summary", "a summary")
			f.SetString("parent", "ENG-1")
			f.SetBool("dry-run", true)
		})
	if err != nil {
		t.Fatalf("a parent was refused by the screen check: %v", err)
	}
}

// TestADataCenterCreateOfATypeTheProjectLacksIsRefusedFirst is what reading
// the screen costs a create naming a type the project does not have: the
// screen cannot be found, so the create is refused with the types it does
// have, rather than sent for Jira's "issue type is required".
func TestADataCenterCreateOfATypeTheProjectLacksIsRefusedFirst(t *testing.T) {
	_, err := runCreateIn(t,
		&stubSession{doer: &stubDoer{body: writeCatalogueJSON}, kind: site.DataCenter},
		func(f registry.Flags) {
			f.SetString("type", "Nope")
			f.SetString("summary", "a summary")
			f.SetBool("dry-run", true)
		})
	e := errs.Coerce(err)
	if e.Code != "UNKNOWN_ISSUE_TYPE" || e.Exit != exitcode.Usage {
		t.Fatalf("got %s exit %d, want UNKNOWN_ISSUE_TYPE exit %d: %v",
			e.Code, e.Exit, exitcode.Usage, err)
	}
	if !strings.Contains(e.Detail, "Task (10002)") {
		t.Errorf("detail does not list the project's types: %q", e.Detail)
	}
}
