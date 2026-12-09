//go:build write

package issue_test

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// richTextCatalogueJSON is the three fields whose schema type is `string` and
// whose values are not all strings.
//
// A paragraph custom field and the system Environment field are rich text: on
// Cloud's v3 they take an Atlassian Document, and a JSON string is refused with
// "Operation value must be an Atlassian Document". A single-line text field
// has the same schema type and takes the string. The schema type cannot tell
// them apart, so the custom type key and the field id do.
const richTextCatalogueJSON = `[
	{"id":"environment","name":"Environment","custom":false,
	 "schema":{"type":"string","system":"environment"}},
	{"id":"customfield_13256","name":"Acceptance Criteria","custom":true,
	 "schema":{"type":"string",
	           "custom":"com.atlassian.jira.plugin.system.customfieldtypes:textarea"}},
	{"id":"customfield_13300","name":"Build","custom":true,
	 "schema":{"type":"string",
	           "custom":"com.atlassian.jira.plugin.system.customfieldtypes:textfield"}}
]`

// richTextInvocation is one `issue edit --dry-run` against richTextCatalogueJSON
// on the deployment named, with an edit screen holding all three fields.
func richTextInvocation(
	t *testing.T, kind site.Kind, repeated map[string][]string,
) *registry.Invocation {
	t.Helper()

	api, deployment := "/rest/api/2", transport.DataCenter
	if kind == site.Cloud {
		api, deployment = "/rest/api/3", transport.Cloud
	}
	screen := map[string]any{}
	for _, id := range []string{"environment", "customfield_13256", "customfield_13300"} {
		screen[id] = map[string]any{"name": id, "key": id, "operations": []string{"set"}}
	}
	body, err := json.Marshal(map[string]any{"fields": screen})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	conn, _ := replayFrom(t, &transport.Cassette{
		Deployment: deployment, Source: transport.Constructed,
		Interactions: []transport.Interaction{{
			Request: transport.RecordedRequest{
				Method: "GET", Path: api + "/issue/ENG-101/editmeta",
			},
			Response: transport.RecordedResponse{Status: 200, Body: string(body)},
		}},
	})

	flags := registry.NewFlags()
	flags.SetBool("dry-run", true)
	for name, values := range repeated {
		for _, v := range values {
			flags.SetString(name, v)
		}
	}
	return &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{body: richTextCatalogueJSON}, kind: kind, conn: conn,
		},
		Args: []string{"ENG-101"}, Flags: flags,
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
}

// textDoc is the document `--body-format text` makes of one line.
func textDoc(line string) string {
	return `{"type":"doc","version":1,"content":[{"type":"paragraph","content":` +
		`[{"type":"text","text":"` + line + `"}]}]}`
}

// TestARichTextFieldTakesADocumentOnCloud is issue 311.
//
// `--field 'Acceptance Criteria=some text'` sent a JSON string to a paragraph
// field. Cloud's v3 answered BAD_REQUEST, "Operation value must be an Atlassian
// Document", and only on the real write: --dry-run had printed the string and
// exited 0. The system Environment field is the same class and was measured on
// the sandbox with the same answer.
//
// So on Cloud a rich-text field's value is read the way --description is, by
// --body-format, and the dry run shows the document that will be sent. A
// single-line text field keeps the string, because its schema type is the same
// and its value is not.
func TestARichTextFieldTakesADocumentOnCloud(t *testing.T) {
	for _, tc := range []struct {
		name   string
		flags  map[string][]string
		want   string
		holds  string
		absent string
	}{
		{
			name:  "a paragraph custom field",
			flags: map[string][]string{"field": {"Acceptance Criteria=some text"}},
			want:  `{"fields":{"customfield_13256":` + textDoc("some text") + `}}`,
		},
		{
			name:  "the system environment field",
			flags: map[string][]string{"field": {"environment=staging"}},
			want:  `{"fields":{"environment":` + textDoc("staging") + `}}`,
		},
		{
			name:  "a single-line text field is still a string",
			flags: map[string][]string{"field": {"Build=some text"}},
			want:  `{"fields":{"customfield_13300":"some text"}}`,
		},
		{
			name: "markdown is converted, as it is for a description",
			flags: map[string][]string{
				"field":       {"Acceptance Criteria=it is **done**"},
				"body-format": {"markdown"},
			},
			holds:  `"marks":[{"type":"strong"}]`,
			absent: `**`,
		},
		{
			name: "a document is taken as one",
			flags: map[string][]string{
				"field":       {"Acceptance Criteria=" + textDoc("as written")},
				"body-format": {"adf"},
			},
			want: `{"fields":{"customfield_13256":` + textDoc("as written") + `}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := richTextInvocation(t, site.Cloud, tc.flags)
			got := fieldWriteRequestBody(t, "issue.edit", inv)
			if tc.want != "" && got != tc.want {
				t.Errorf("body  = %s\nwant  = %s", got, tc.want)
			}
			if tc.holds != "" && !strings.Contains(got, tc.holds) {
				t.Errorf("body  = %s\nwant it to hold %s", got, tc.holds)
			}
			if tc.absent != "" && strings.Contains(got, tc.absent) {
				t.Errorf("body  = %s\nwant it not to hold %s", got, tc.absent)
			}
		})
	}
}

// TestARichTextFieldIsStillAStringOnDataCenter holds the other deployment
// where it was. Data Center's v2 stores the field as text and takes a string,
// and a document there would be the refusal this change removes from Cloud.
//
// --body-format is not consulted for it either. It never was, and beginning to
// refuse `--body-format markdown --field ...` on Data Center would turn away an
// invocation that works today.
func TestARichTextFieldIsStillAStringOnDataCenter(t *testing.T) {
	for _, format := range []string{"", "markdown"} {
		flags := map[string][]string{"field": {"Acceptance Criteria=it is **done**"}}
		if format != "" {
			flags["body-format"] = []string{format}
		}
		inv := richTextInvocation(t, site.DataCenter, flags)
		want := `{"fields":{"customfield_13256":"it is **done**"}}`
		if got := fieldWriteRequestBody(t, "issue.edit", inv); got != want {
			t.Errorf("--body-format %q: body  = %s\nwant  = %s", format, got, want)
		}
	}
}

// TestARichTextFieldRefusesWhatItsFormatCannotRead is the half of the fix that
// keeps the dry run honest: a value the format cannot read is refused in
// validation, where --dry-run sees it, and not by Jira afterwards.
func TestARichTextFieldRefusesWhatItsFormatCannotRead(t *testing.T) {
	inv := richTextInvocation(t, site.Cloud, map[string][]string{
		"field":       {"Acceptance Criteria=not a document"},
		"body-format": {"adf"},
	})
	cmd, ok := registry.Lookup("issue.edit")
	if !ok {
		t.Fatal("issue edit is not registered")
	}
	err := cmd.Validate(t.Context(), inv)
	if err == nil {
		t.Fatal("text that is not a document was accepted as one")
	}
	if _, ok := errors.AsType[*errs.Error](err); !ok {
		t.Errorf("the refusal is not a structured error: %v", err)
	}
}

// TestTheRecordedEnvironmentEditIsADocument replays the write Cloud accepted.
//
// Recorded against the sandbox on 2026-12-09 with
//
//	jr issue edit AGL-4 --field 'environment=staging, eu-west'
//
// which the build before this change sent as a JSON string and had refused:
// BAD_REQUEST, "environment: Operation value must be an Atlassian Document".
// Replay matches the body exactly, so this fails the moment the request stops
// being the one the server answered 204.
func TestTheRecordedEnvironmentEditIsADocument(t *testing.T) {
	cmd, ok := registry.Lookup("issue.edit")
	if !ok {
		t.Fatal("issue edit is not registered")
	}
	conn, replayer := replayConn(t, "edit-environment-recorded.cloud.json")
	flags := registry.NewFlags()
	flags.SetString("field", "environment=staging, eu-west")
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{body: richTextCatalogueJSON}, conn: conn, kind: site.Cloud,
		},
		Args: []string{"AGL-4"}, Flags: flags,
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if _, err := cmd.Run(t.Context(), inv); err != nil {
		t.Fatalf("run: %v", err)
	}
	if unmatched := replayer.Unmatched(); len(unmatched) > 0 {
		t.Errorf("sent something the recording does not hold: %v", unmatched)
	}
	if unplayed := replayer.Unplayed(); len(unplayed) > 0 {
		t.Errorf("the recorded write was never sent: %v", unplayed)
	}
}

// sandboxParagraphCatalogueJSON is the paragraph field as the Cloud sandbox
// lists it, copied from the answer to creating it on 2026-12-09.
const sandboxParagraphCatalogueJSON = `[
	{"id":"customfield_10076","key":"customfield_10076","name":"Acceptance Criteria",
	 "custom":true,"orderable":true,"navigable":true,"searchable":true,
	 "clauseNames":["Acceptance Criteria[Paragraph]","cf[10076]","Acceptance Criteria"],
	 "schema":{"type":"string",
	           "custom":"com.atlassian.jira.plugin.system.customfieldtypes:textarea",
	           "customId":10076}}
]`

// TestTheRecordedParagraphEditIsADocument is issue 311's own command, replayed
// against the write Cloud accepted.
//
// Recorded against the sandbox on 2026-12-09 with
//
//	jr issue edit AGL-4 --field 'Acceptance Criteria=given a thing, it works'
//
// on a paragraph custom field created there for it. The build before this
// change was run first and refused as the issue reports: BAD_REQUEST,
// "customfield_10076: Operation value must be an Atlassian Document".
func TestTheRecordedParagraphEditIsADocument(t *testing.T) {
	cmd, ok := registry.Lookup("issue.edit")
	if !ok {
		t.Fatal("issue edit is not registered")
	}
	conn, replayer := replayConn(t, "edit-textarea-recorded.cloud.json")
	flags := registry.NewFlags()
	flags.SetString("field", "Acceptance Criteria=given a thing, it works")
	inv := &registry.Invocation{
		Jira: &stubSession{
			doer: &stubDoer{body: sandboxParagraphCatalogueJSON}, conn: conn,
			kind: site.Cloud,
		},
		Args: []string{"AGL-4"}, Flags: flags,
		Stderr: io.Discard, Progress: registry.NoProgress,
	}
	if err := cmd.Validate(t.Context(), inv); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if _, err := cmd.Run(t.Context(), inv); err != nil {
		t.Fatalf("run: %v", err)
	}
	if unmatched := replayer.Unmatched(); len(unmatched) > 0 {
		t.Errorf("sent something the recording does not hold: %v", unmatched)
	}
	if unplayed := replayer.Unplayed(); len(unplayed) > 0 {
		t.Errorf("the recorded write was never sent: %v", unplayed)
	}
}
