//go:build write

package issue

import (
	"context"
	"slices"
	"strings"

	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/site"
	"github.com/kmoneil/jr/internal/transport"
)

// ScreenBindsCreates reports whether a create is held to the project's create
// screen before it is sent, which is true on Data Center alone. It is the
// create-side twin of ScreenBindsEdits, measured separately on 2026-12-14.
//
// Data Center refuses a create that names a field the create screen does not
// hold: on the rig, issue create --type Task --field 'Story Points=5' was
// refused "Field customfield_10106 cannot be set. It is not on the appropriate
// screen, or unknown.", after --dry-run had approved it (t411).
//
// Cloud does not hold a create to createmeta, or not for every credential. On
// the sandbox, with a site administrator's token, a Subtask whose create
// screen lists neither priority nor Start date was created with both, and both
// were stored. Cloud refused Story Points only because that field is not in the
// project at all, the "or unknown" half of the same message. Holding a Cloud
// create to createmeta would refuse creates Cloud makes, so there the screen
// stays Jira's to enforce.
func ScreenBindsCreates(kind site.Kind) bool {
	return kind == site.DataCenter
}

// notScreenFields are fields a create sends that the screen check leaves to
// Jira, because Jira's own refusal names the real reason and a screen refusal
// would name the wrong one. Data Center lists parent on a sub-task type's
// create screen and on no other, and a parent sent for any other type is
// refused "Issue type 10002 is not a sub-task but a parent is specified": no
// administrator can fix that by editing a screen.
var notScreenFields = []string{"parent"}

// checkCreateScreen refuses a create whose request names a field the project
// and issue type's create screen does not hold, on the deployment that would
// refuse it, before it is sent or previewed. A dry run approving a create Jira
// refuses is the gap t411 measured, as issue 291 was for an edit.
//
// The screen comes from createmeta, cached for a day. A screen read from the
// cache is never the reason for a refusal: when it lacks a field, it is read
// again from the site, so a field an administrator added this morning is not
// refused on yesterday's answer. A stale screen that still lists a field since
// removed only lets the create through to Jira's own refusal, which is where it
// went before this check existed.
func checkCreateScreen(
	ctx context.Context, inv *registry.Invocation, client *Client,
	project, issueType string, req transport.Request,
) error {
	if !ScreenBindsCreates(client.Site.Kind) {
		return nil
	}
	ids, err := EditedFields([]transport.Request{req})
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool {
		return slices.Contains(notScreenFields, id)
	})

	meta, err := inv.Jira.Metadata(ctx)
	if err != nil {
		return err
	}
	screen, err := meta.CreateMeta(ctx, project, issueType)
	if err != nil {
		return err
	}
	off := createScreen(screen).Missing(ids)
	if len(off) > 0 && meta.Cache != nil && !meta.Refresh {
		fresh := &site.Metadata{
			Client: meta.Client, Info: meta.Info, Cache: meta.Cache,
			TTL: meta.TTL, Now: meta.Now, Refresh: true,
		}
		if screen, err = fresh.CreateMeta(ctx, project, issueType); err != nil {
			return err
		}
		off = createScreen(screen).Missing(ids)
	}
	if len(off) == 0 {
		return nil
	}

	held := createScreen(screen)
	where := screen.Project + " " + screen.IssueType
	named := describeIDs(ctx, inv, off)
	return errs.Usage("FIELD_NOT_ON_SCREEN",
		"%s is not on the create screen of %s", strings.Join(named, ", "), where).
		WithDetail("Data Center refuses a create that names a field its create screen "+
			"does not hold. The create screen of %s holds %s",
			where, strings.Join(held.Describe(), ", ")).
		WithRemedy("%s", "nothing was sent. Rerun without "+strings.Join(off, ", ")+
			", or ask a Jira administrator to add it to the create screen")
}

// createScreen is a create screen as an EditScreen, which is the same thing
// read from a different endpoint: every field id it holds, with its name.
func createScreen(meta *site.CreateMeta) EditScreen {
	screen := make(EditScreen, len(meta.Fields))
	for _, f := range meta.Fields {
		screen[f.ID] = f.Name
	}
	return screen
}
