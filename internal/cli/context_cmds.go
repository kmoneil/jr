package cli

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/jctx"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/transport"
)

// Output kinds owned by the context commands.
const (
	kindContextList = "context.list"
	kindContextGet  = "context.get"
	// v2 on both: a context grew the TLS settings it can carry, and the
	// effective form grew the proxy that was always in play and never stated.
	// Every one of them is optional, so a consumer reading v1 reads v2
	// unchanged, and the version moves because the shape did.
	versionContextList = 3
	versionContextGet  = 3
)

func (a *app) contextCommands() []*registry.Command {
	return []*registry.Command{
		a.contextCreateCommand(),
		a.contextEditCommand(),
		a.contextListCommand(),
		a.contextUseCommand(),
		a.contextShowCommand(),
		a.contextDeleteCommand(),
	}
}

func (a *app) contextCreateCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"context", "create"},
		Summary: "Create or replace a named site and project pairing",
		Description: strings.TrimSpace(`
A context is {site, credential ref, default project, default board, default
fields}. Naming an existing context replaces it.

The project is a default, not a requirement: any command can override it with
--project or omit it entirely. The few commands that genuinely cannot proceed
without one exit 2 and name the flag.

--field is the set of custom fields every issue read should include, by id or by
name, so a team's own fields do not have to be named on each command. It is
added to what --field asks for rather than replacing it, because an ad-hoc field
should not silently drop the set; --no-context-fields on a read ignores it for
one invocation.

--readonly bakes read-only mode into the context. It is a one-way latch: an
invocation that simply omits --readonly does not become read-write, because a
context created read-only is a statement about what it is for.

Credentials are not stored here. Store one with "` + buildinfo.App + ` auth login".`),
		Example: strings.Join([]string{
			buildinfo.App + " context create work --site your-site.atlassian.net --project ENG",
			buildinfo.App + " context create audit --site your-site.atlassian.net --readonly",
		}, "\n"),
		Args: []registry.Arg{{
			Name: "name", Usage: "context name", Required: true,
		}},
		Flags: []registry.Flag{
			{
				Name: "site", Type: registry.TypeString, Required: true,
				Usage: "Jira site, e.g. your-site.atlassian.net",
			},
			{Name: "project", Type: registry.TypeString, Usage: "default project key"},
			{Name: "board", Type: registry.TypeString, Usage: "default board id"},
			{
				Name: "field", Type: registry.TypeString, Repeatable: true,
				Usage: "default field to request; repeat for several",
			},
			{
				Name: "credential", Type: registry.TypeString,
				Usage: "the stored credential to send, named by the host it was " +
					"stored for, if not this site's; never sent to another site",
			},
			{
				Name: "readonly", Type: registry.TypeBool,
				Usage: "refuse every command that would change Jira",
			},
			{
				Name: "ca-bundle", Type: registry.TypeString,
				Usage: "PEM file of certificates to trust in addition to the " +
					"system roots, for a site behind a TLS-intercepting proxy",
			},
			{
				Name: "client-cert", Type: registry.TypeString,
				Usage: "PEM certificate to present when the site asks for one",
			},
			{
				Name: "client-key", Type: registry.TypeString,
				Usage: "key for --client-cert; both are needed or neither",
			},
			contextZoneFlag(),
		},
		LocalState: true,
		Outputs:    []registry.Output{{Kind: kindContextGet, Version: versionContextGet}},
		ExitCodes:  []exitcode.Code{exitcode.NotFound},
		Validate:   validateContextZone,
		Run:        a.runContextCreate,
	}
}

func (a *app) runContextCreate(_ context.Context, inv *registry.Invocation) (*render.Doc, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}

	name := inv.Args[0]
	ctx := jctx.Context{
		Site:       inv.Flags.String("site"),
		Project:    inv.Flags.String("project"),
		Board:      inv.Flags.String("board"),
		Fields:     inv.Flags.StringSlice("field"),
		Credential: inv.Flags.String("credential"),
		ReadOnly:   inv.Flags.Bool("readonly"),
		CABundle:   inv.Flags.String("ca-bundle"),
		ClientCert: inv.Flags.String("client-cert"),
		ClientKey:  inv.Flags.String("client-key"),
		TZ:         strings.TrimSpace(inv.Flags.String(registry.ZoneFlagName)),
	}
	if err := cfg.Set(name, ctx); err != nil {
		return nil, err
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}

	saved, _ := cfg.Get(name)
	return contextDoc(name, saved, cfg.Current == name, cfg.Path()), nil
}

// unsettable names the fields `context edit --unset` can clear.
//
// Site is not among them. A context without a site is not a context with one
// fewer setting; it is one that cannot be used, and deleting it is the honest
// way to say so.
var unsettable = []string{
	"project", "board", "field", "credential", "readonly",
	"ca-bundle", "client-cert", "client-key", registry.ZoneFlagName,
}

// contextZoneFlag is --tz on the two commands that store one. It is their own
// declaration and not the derived flag a command that writes timestamps
// carries: here it says what the context should hold, and this command's own
// answer has no timestamp in it for a zone to change.
func contextZoneFlag() registry.Flag {
	return registry.Flag{
		Name: registry.ZoneFlagName, Type: registry.TypeString,
		Usage: "timezone timestamps are written in under this context: " +
			registry.ZoneUTC + "|" + registry.ZoneAccount + "|" + registry.ZoneLocal +
			"|<IANA name>; --" + registry.ZoneFlagName + " and " + registry.EnvTZ +
			" on an invocation override it",
	}
}

// validateContextZone refuses to store a zone that names nothing. A context is
// read by every command that follows, and a name that is no zone would refuse
// each of them that prints a timestamp, long after the typo was made.
func validateContextZone(_ context.Context, inv *registry.Invocation) error {
	return registry.CheckZone("--"+registry.ZoneFlagName, inv.Flags.String(registry.ZoneFlagName))
}

func (a *app) contextEditCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"context", "edit"},
		Summary: "Change one setting of a context, leaving the rest alone",
		Description: strings.TrimSpace(`
Changes only what you name. Everything else is left as it was.

` + "`" + buildinfo.App + ` context create` + "`" + ` replaces a context wholesale, which is right for
creating one and wrong for adjusting one: re-stating a context to change its
project is how a board and a default field set get dropped without anyone
noticing. That has already happened once.

--unset clears a setting, because an empty flag value cannot be told apart from
an absent one — ` + "`" + `--project ""` + "`" + ` and no --project at all arrive here identically,
so clearing needs its own spelling. --unset site is refused: a context without a
site is not a context with one fewer setting, it is one that cannot be used, and
` + "`" + buildinfo.App + ` context delete` + "`" + ` is how you say that.

The --project here is this command's own, not the global one, and it is the
reason an empty value is accepted here and refused everywhere else. Elsewhere
` + "`" + `--project ""` + "`" + ` is EMPTY_SCOPE, because an empty scope falls back to the
context's rather than lifting it and the query runs against a project nobody
named. Here there is no scope to fall back to: the value being cleared is the
stored setting itself.

--field replaces the whole stored set, exactly as --label does on issue edit.
--unset field empties it. What is stored is added to whatever a read's own
--field asks for, so editing here changes every issue read rather than
overriding one.

--unset readonly makes a read-only context writable again. The one-way latch
governs an invocation — nothing a command does can promote itself — and not the
configuration: changing what a context is for is a deliberate edit, and this is
where it happens rather than by deleting and re-creating it.`),
		Example: strings.Join([]string{
			buildinfo.App + " context edit work --project OPS",
			buildinfo.App + " context edit work --unset board --unset field",
		}, "\n"),
		Args: []registry.Arg{{
			Name: "name", Usage: "context name", Required: true,
		}},
		Flags: []registry.Flag{
			{Name: "site", Type: registry.TypeString, Usage: "Jira site"},
			{Name: "project", Type: registry.TypeString, Usage: "default project key"},
			{Name: "board", Type: registry.TypeString, Usage: "default board id"},
			{
				Name: "field", Type: registry.TypeString, Repeatable: true,
				Usage: "default field to request; replaces the whole set",
			},
			{
				Name: "credential", Type: registry.TypeString,
				Usage: "the stored credential to send, named by the host it was " +
					"stored for, if not this site's; never sent to another site",
			},
			{
				Name: "readonly", Type: registry.TypeBool,
				Usage: "refuse every command that would change Jira",
			},
			{
				Name: "ca-bundle", Type: registry.TypeString,
				Usage: "PEM file of certificates to trust in addition to the " +
					"system roots, for a site behind a TLS-intercepting proxy",
			},
			{
				Name: "client-cert", Type: registry.TypeString,
				Usage: "PEM certificate to present when the site asks for one",
			},
			{
				Name: "client-key", Type: registry.TypeString,
				Usage: "key for --client-cert; both are needed or neither",
			},
			contextZoneFlag(),
			{
				Name: "unset", Type: registry.TypeEnum, Enum: unsettable, Repeatable: true,
				Usage: "clear a setting; repeat for several",
			},
		},
		LocalState: true,
		Outputs:    []registry.Output{{Kind: kindContextGet, Version: versionContextGet}},
		ExitCodes:  []exitcode.Code{exitcode.NotFound},
		Validate:   validateContextEdit,
		Run:        a.runContextEdit,
	}
}

func validateContextEdit(ctx context.Context, inv *registry.Invocation) error {
	if err := validateContextZone(ctx, inv); err != nil {
		return err
	}
	unset := inv.Flags.StringSlice("unset")
	for _, name := range unset {
		if !slices.Contains(unsettable, name) {
			e := errs.Usage("INVALID_UNSET", "%q is not a setting that can be cleared", name)
			if name == "site" {
				return e.
					WithDetail("a context without a site cannot be used").
					WithRemedy("change it with --site, or remove the context with " +
						"`" + buildinfo.App + " context delete`")
			}
			return e.WithRemedy("clearable: %s", strings.Join(unsettable, ", "))
		}
	}

	// Setting and clearing the same thing has no single right answer, and
	// picking one would make the result depend on an implementation detail
	// nobody can see. This is the label-flag lesson from issue edit.
	for _, name := range unset {
		conflict := inv.Flags.String(name) != ""
		if name == "field" {
			conflict = len(inv.Flags.StringSlice("field")) > 0
		}
		if name == "readonly" {
			conflict = inv.Flags.Bool("readonly")
		}
		if conflict {
			return errs.Usage("CONFLICTING_EDIT",
				"--unset %s cannot be combined with setting it", name).
				WithRemedy("do one or the other")
		}
	}

	if !editTouchesTheContext(inv) {
		return errs.Usage("NOTHING_TO_EDIT", "context edit was given nothing to change").
			WithRemedy("name a setting, e.g. --project, or clear one with --unset")
	}
	return nil
}

func editTouchesTheContext(inv *registry.Invocation) bool {
	for _, name := range []string{
		"site", "project", "board", "credential",
		"ca-bundle", "client-cert", "client-key", registry.ZoneFlagName,
	} {
		if inv.Flags.String(name) != "" {
			return true
		}
	}
	return len(inv.Flags.StringSlice("field")) > 0 ||
		len(inv.Flags.StringSlice("unset")) > 0 ||
		inv.Flags.Bool("readonly")
}

func (a *app) runContextEdit(_ context.Context, inv *registry.Invocation) (*render.Doc, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}

	name := inv.Args[0]
	ctx, ok := cfg.Get(name)
	if !ok {
		return nil, unknownContext(cfg, name)
	}

	applyContextEdits(&ctx, inv)
	clearContextSettings(&ctx, inv.Flags.StringSlice("unset"))

	if err := cfg.Set(name, ctx); err != nil {
		return nil, err
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}

	saved, _ := cfg.Get(name)
	return contextDoc(name, saved, cfg.Current == name, cfg.Path()), nil
}

// applyContextEdits sets only what the invocation named. Everything absent
// keeps the value it already had, which is the entire point of this command.
func applyContextEdits(ctx *jctx.Context, inv *registry.Invocation) {
	for _, f := range []struct {
		name string
		set  func(string)
	}{
		{"site", func(v string) { ctx.Site = v }},
		{"project", func(v string) { ctx.Project = v }},
		{"board", func(v string) { ctx.Board = v }},
		{"credential", func(v string) { ctx.Credential = v }},
		{"ca-bundle", func(v string) { ctx.CABundle = v }},
		{"client-cert", func(v string) { ctx.ClientCert = v }},
		{"client-key", func(v string) { ctx.ClientKey = v }},
		{registry.ZoneFlagName, func(v string) { ctx.TZ = strings.TrimSpace(v) }},
	} {
		if v := inv.Flags.String(f.name); v != "" {
			f.set(v)
		}
	}
	if v := inv.Flags.StringSlice("field"); len(v) > 0 {
		ctx.Fields = v
	}
	if inv.Flags.Bool("readonly") {
		ctx.ReadOnly = true
	}
}

// clearContextSettings applies --unset. The names are the ones `unsettable`
// declares, and validateContextEdit has already refused anything else.
func clearContextSettings(ctx *jctx.Context, unset []string) {
	for _, name := range unset {
		switch name {
		case "project":
			ctx.Project = ""
		case "board":
			ctx.Board = ""
		case "field":
			ctx.Fields = nil
		case "credential":
			ctx.Credential = ""
		case "readonly":
			ctx.ReadOnly = false
		case "ca-bundle":
			ctx.CABundle = ""
		case "client-cert":
			ctx.ClientCert = ""
		case "client-key":
			ctx.ClientKey = ""
		case registry.ZoneFlagName:
			ctx.TZ = ""
		}
	}
}

func (a *app) contextListCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"context", "list"},
		Summary: "List every configured context",
		Description: strings.TrimSpace(`
The current context is marked. A context is a local setting; nothing here
contacts Jira.`),
		Example:   buildinfo.App + " context list",
		Paginated: true,
		Outputs:   []registry.Output{{Kind: kindContextList, Version: versionContextList}},
		ExitCodes: []exitcode.Code{exitcode.Partial},
		Run:       a.runContextList,
	}
}

func (a *app) runContextList(_ context.Context, inv *registry.Invocation) (*render.Doc, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}

	names, complete := registry.Bound(inv.Limit, cfg.Names())

	items := make([]*render.Node, 0, len(names))
	for _, name := range names {
		ctx, _ := cfg.Get(name)
		items = append(items, contextNode(name, ctx, cfg.Current == name))
	}

	return render.List(kindContextList, versionContextList, &render.Collection{
		Name:     "contexts",
		Items:    items,
		Complete: complete,
		Columns: []render.Column{
			{Header: "name", Path: "@name"},
			{Header: "current", Path: "@current"},
			{Header: "site", Path: "@site"},
			{Header: "project", Path: "@project"},
			{Header: "board", Path: "@board"},
			{Header: "readonly", Path: "@readonly"},
		},
	}), nil
}

func (a *app) contextUseCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"context", "use"},
		Summary: "Select the context every command uses by default",
		Description: strings.TrimSpace(`
Sets the current context. A single command can still override it with
--context without changing this setting.`),
		Example: buildinfo.App + " context use work",
		Args: []registry.Arg{{
			Name: "name", Usage: "context name", Required: true,
		}},
		LocalState: true,
		Outputs:    []registry.Output{{Kind: kindContextGet, Version: versionContextGet}},
		ExitCodes:  []exitcode.Code{exitcode.NotFound},
		Run:        a.runContextUse,
	}
}

func (a *app) runContextUse(_ context.Context, inv *registry.Invocation) (*render.Doc, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	name := inv.Args[0]
	if err := cfg.Use(name); err != nil {
		return nil, err
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	ctx, _ := cfg.Get(name)
	return contextDoc(name, ctx, true, cfg.Path()), nil
}

func (a *app) contextShowCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"context", "show"},
		Summary: "Show one context, or the effective settings for this invocation",
		Description: strings.TrimSpace(`
With a name, prints that context as stored.

With no name, prints what this invocation would actually use once flags, the
environment, and the current context have all been applied — which is the
question worth asking when a command is not doing what you expected.`),
		Example: strings.Join([]string{
			buildinfo.App + " context show",
			buildinfo.App + " context show work",
			buildinfo.App + " context show --project OPS",
		}, "\n"),
		Args: []registry.Arg{{
			Name: "name", Usage: "context name; omit for the effective settings",
		}},
		Outputs:   []registry.Output{{Kind: kindContextGet, Version: versionContextGet}},
		ExitCodes: []exitcode.Code{exitcode.NotFound},
		Run:       a.runContextShow,
	}
}

func (a *app) runContextShow(_ context.Context, inv *registry.Invocation) (*render.Doc, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}

	if len(inv.Args) == 1 {
		name := inv.Args[0]
		ctx, ok := cfg.Get(name)
		if !ok {
			return nil, unknownContext(cfg, name)
		}
		return contextDoc(name, ctx, cfg.Current == name, cfg.Path()), nil
	}

	resolved, err := a.resolve(cfg)
	if err != nil {
		return nil, err
	}
	return resolvedDoc(resolved, cfg.Path()), nil
}

func (a *app) contextDeleteCommand() *registry.Command {
	return &registry.Command{
		Path:    []string{"context", "delete"},
		Summary: "Delete a context",
		Description: strings.TrimSpace(`
Removes the context from the config file. Any credential stored for its site is
left alone; remove that with "` + buildinfo.App + ` auth logout".

Deleting the current context leaves no context selected, unless exactly one
remains, in which case that one is selected because the choice is unambiguous.`),
		Example: buildinfo.App + " context delete work --yes",
		Args: []registry.Arg{{
			Name: "name", Usage: "context name", Required: true,
		}},
		Flags: []registry.Flag{{
			Name: "yes", Type: registry.TypeBool, Usage: "confirm the deletion",
		}},
		LocalState:  true,
		Destructive: true,
		Outputs:     []registry.Output{{Kind: kindContextGet, Version: versionContextGet}},
		ExitCodes:   []exitcode.Code{exitcode.NotFound, exitcode.Blocked},
		Run:         a.runContextDelete,
	}
}

func (a *app) runContextDelete(_ context.Context, inv *registry.Invocation) (*render.Doc, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}

	name := inv.Args[0]
	ctx, ok := cfg.Get(name)
	if !ok {
		return nil, unknownContext(cfg, name)
	}
	if err := cfg.Delete(name); err != nil {
		return nil, err
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}

	doc := contextDoc(name, ctx, false, cfg.Path())
	doc.Record.Attr("deleted", "true")
	return doc, nil
}

// The confirmation gate used to be enforced a second time here, by a requireYes
// these two built-ins called and no other destructive command did.
//
// It was unreachable. registry.Gate refuses a Destructive command before Run,
// and neither of these declares --dry-run, so no path reached a body without
// --yes. What it did do was make two commands look protected by a mechanism
// their four resource siblings did not share — which is how a missing gate
// stayed hidden: driven over `mcp serve`, where the gate was not running at
// all, these two refused correctly and `issue delete` sent the DELETE.
//
// TestTheRealDestructiveBuiltinsRefuseWithoutYes drives both of them and is
// what makes this removal safe rather than merely plausible.

func unknownContext(cfg *jctx.Config, name string) error {
	e := errs.NotFound("UNKNOWN_CONTEXT", "no context named %q", name)
	if names := cfg.Names(); len(names) > 0 {
		return e.WithDetail("defined: %s", strings.Join(names, ", "))
	}
	return e.WithRemedy("create one with `%s context create <name> --site <host>`", buildinfo.App)
}

func contextNode(name string, ctx jctx.Context, current bool) *render.Node {
	n := render.El("context").
		Attr("name", name).
		Attr("current", strconv.FormatBool(current)).
		Attr("site", ctx.Site).
		Attr("project", ctx.Project).
		Attr("board", ctx.Board).
		Attr("readonly", strconv.FormatBool(ctx.ReadOnly)).
		Attr("credential", ctx.CredentialRef()).
		AttrIf("ca-bundle", ctx.CABundle).
		AttrIf("client-cert", ctx.ClientCert).
		AttrIf("client-key", ctx.ClientKey).
		AttrIf(registry.ZoneFlagName, ctx.TZ)

	fields := make([]*render.Node, 0, len(ctx.Fields))
	for _, f := range ctx.Fields {
		fields = append(fields, render.El("field").SetText(f))
	}
	n.Child(render.ListEl("fields", "field", fields...))
	return n
}

func contextDoc(name string, ctx jctx.Context, current bool, configPath string) *render.Doc {
	n := contextNode(name, ctx, current)
	n.Leaf("config", configPath)
	return render.Record(kindContextGet, versionContextGet, n)
}

// resolvedDoc renders the effective settings, naming the context they came
// from so "why is it using that project" has an answer in the output itself.
func resolvedDoc(r *jctx.Resolved, configPath string) *render.Doc {
	n := render.El("context").
		Attr("name", r.Name).
		Attr("current", "true").
		Attr("site", r.Site).
		Attr("project", r.Project).
		Attr("board", r.Board).
		Attr("readonly", strconv.FormatBool(r.ReadOnly)).
		Attr("credential", r.CredentialRef).
		Attr("effective", "true").
		AttrIf("ca-bundle", r.CABundle).
		AttrIf("client-cert", r.ClientCert).
		AttrIf("client-key", r.ClientKey).
		// The zone as asked for, by whichever of the flag, the environment
		// and the context won. `account` stays `account`: this command reaches
		// no site, and what the word resolves to is the site's to say.
		AttrIf(registry.ZoneFlagName, r.TZ).
		// What is in effect rather than what was configured, which for the
		// proxy is the whole difference: nobody configured it here.
		AttrIf("proxy", transport.ProxyFor(r.Site))
	if r.APIVersion != 0 {
		// Only when forced. An absent attribute means the probe decided, which
		// is the case worth saying nothing about.
		n.Attr("api-version", strconv.Itoa(r.APIVersion))
	}

	fields := make([]*render.Node, 0, len(r.Fields))
	for _, f := range r.Fields {
		fields = append(fields, render.El("field").SetText(f))
	}
	n.Child(render.ListEl("fields", "field", fields...))
	n.Leaf("config", configPath)
	return render.Record(kindContextGet, versionContextGet, n)
}
