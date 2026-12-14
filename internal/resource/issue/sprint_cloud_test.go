package issue_test

import (
	"io"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"
)

// getSprintField runs issue get AGL-2 --field Sprint against the recording of
// it on the Cloud sandbox, and renders the result in format.
func getSprintField(t *testing.T, format render.Format) string {
	t.Helper()
	cmd, ok := registry.Lookup("issue.get")
	if !ok {
		t.Fatal("issue get is not registered")
	}
	conn, replayer := recordedConn(t, "get-sprint-recorded.cloud.json")
	flags := registry.NewFlags()
	flags.SetString("field", "Sprint")
	inv := &registry.Invocation{
		Jira:  &stubSession{conn: conn, metaClient: conn, kind: site.Cloud},
		Args:  []string{"AGL-2"},
		Flags: flags, Stderr: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}
	doc, err := cmd.Run(t.Context(), inv)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := replayer.Unmatched(); len(got) != 0 {
		t.Fatalf("asked for something outside the recording: %v", got)
	}
	var buf strings.Builder
	if err := render.Write(&buf, doc, format); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

// TestACloudSprintFieldHasTheShapeDataCenterGives is t303. Data Center's
// sprint field was given structure, <sprint id state>name</sprint>, while
// Cloud's stayed a line of names, so a caller reading state to find the live
// sprint worked on one deployment and found nothing on the other.
//
// The recording is the sandbox's: AGL-2 was in a closed sprint and is in an
// active one, so both states are in one issue, and the value carries no self
// to anchor on. The catalogue's gh-sprint type is the anchor.
func TestACloudSprintFieldHasTheShapeDataCenterGives(t *testing.T) {
	out := getSprintField(t, render.XML)
	for _, want := range []string{
		`<sprint id="1" state="closed">AGL Sprint 1</sprint>`,
		`<sprint id="3" state="active">AGL Sprint 3</sprint>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in:\n%s", want, out)
		}
	}
}
