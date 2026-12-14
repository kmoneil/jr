package issue_test

import (
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/resource/issue"
	"github.com/kmoneil/jr/internal/site"
)

// recordedCatalogue is the field catalogue a recording carries.
func recordedCatalogue(t *testing.T, fixture string, kind site.Kind) *site.Catalogue {
	t.Helper()
	conn, _ := recordedConn(t, fixture)
	catalogue, err := site.FetchFields(t.Context(), conn, site.Info{Kind: kind})
	if err != nil {
		t.Fatalf("%s: %v", fixture, err)
	}
	return catalogue
}

// TestAFieldJiraNeverFillsIsRefused is t392, against the catalogues each
// deployment really serves. Both list thumbnail ("Images"), and neither ever
// puts it in an issue's fields, so --field thumbnail wrote set="false" on every
// issue: a claim that each had no images, made about a field nobody fills.
// Cloud's issuerestriction is a structure and was written into the element as
// its whole JSON. Each is refused by id or by name.
func TestAFieldJiraNeverFillsIsRefused(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		kind    site.Kind
		inputs  []string
	}{
		{
			"createscreen-refused-recorded.datacenter.json", site.DataCenter,
			[]string{"thumbnail", "Images"},
		},
		{
			"list-kept-recorded.cloud.json", site.Cloud,
			[]string{"thumbnail", "Images", "issuerestriction", "Restrict to"},
		},
	} {
		catalogue := recordedCatalogue(t, tc.fixture, tc.kind)
		for _, input := range tc.inputs {
			_, err := issue.ResolveFields(catalogue, []string{input})
			if err == nil {
				t.Errorf("%s: --field %q was accepted", tc.kind, input)
				continue
			}
			e := errs.Coerce(err)
			if e.Code != "UNRENDERABLE_FIELD" || errs.ExitOf(err) != exitcode.Usage {
				t.Errorf("%s: --field %q: got %s exit %v, want UNRENDERABLE_FIELD exit %v",
					tc.kind, input, e.Code, errs.ExitOf(err), exitcode.Usage)
			}
			if strings.Contains(input, "humbnail") || input == "Images" {
				if !strings.Contains(e.Message, "thumbnail (Images) is never returned") ||
					!strings.Contains(e.Remedy, "issue attachment list") {
					t.Errorf("%s: --field %q: message %q, remedy %q", tc.kind, input,
						e.Message, e.Remedy)
				}
			}
		}
	}
}
