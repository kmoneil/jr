package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/cli"
	"github.com/kmoneil/jr/internal/errs"
	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
	"github.com/kmoneil/jr/internal/site"

	// The contract rules must hold for every command the binary ships, not
	// only the built-ins, so the resources are linked in here too.
	_ "github.com/kmoneil/jr/internal/commands"
)

// bannedFlags are spellings this project has decided never to ship. Each is a
// shape that lets a command lie about what it did.
var bannedFlags = map[string]string{
	// A boolean negation on top of an implicit default is a coin flip every
	// time. Sorting is --sort <field> plus --order asc|desc.
	"reverse": "use --sort and --order instead",
	// The upstream API is cursor-based. An offset we cannot honor is how the
	// incumbent shipped a silent lie.
	"paginate": "use --limit, --page-size, and --page-token",
	"offset":   "the upstream API is cursor-based; use --page-token",
	"start-at": "the upstream API is cursor-based; use --page-token",
	// --plain, --raw, --csv, and --no-headers are escape hatches out of an
	// interactive layer this tool does not have. Output shape is --format.
	"plain":      "use --format",
	"raw":        "use --format",
	"csv":        "use --format tsv",
	"no-headers": "use --format",
}

func TestNoBannedFlags(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		for _, f := range c.Flags {
			if remedy, banned := bannedFlags[f.Name]; banned {
				t.Errorf("%s declares banned flag --%s: %s", c.Name(), f.Name, remedy)
			}
		}
	})
}

// jqlReportsRatherThanRefuses names the commands that accept a raw JQL fragment
// and deliberately do not refuse a malformed one, with the reason each does not.
//
// The list is the point of the test, like notYetGating in internal/lint. A new
// command that takes --jql and forgets to validate it fails here, and cannot be
// quieted except by writing down why it is exempt.
var jqlReportsRatherThanRefuses = map[string]string{
	"jql.validate": "whether the query parses is the question it exists to " +
		"answer; refusing the input would refuse to report on it. It answers " +
		"valid=\"false\" at exit 0, which TestAMalformedQueryIsAResultNotAnError " +
		"and TestAQueryThatCannotLexCostsNoRoundTrip assert",
}

// jqlNeedsNoServerCheck names the commands that take a raw fragment and do not
// ask Jira what it means, with the reason each does not.
//
// It is a second list rather than a second use of the one above because the two
// questions are different. That one is about refusing a fragment that cannot be
// contained, which every command answers locally. This is about asking the
// server whether the query means anything, which only matters for a command
// that goes on to run it.
var jqlNeedsNoServerCheck = map[string]string{
	"jql.explain": "it never sends the query. It describes what would be sent, " +
		"locally, and there is no result of its own to come back confidently " +
		"empty. jql.ValidateFragment still refuses a fragment it could not " +
		"contain, which TestRawJQLIsRefusedWhereverItIsAccepted asserts",
}

// malformedFragments are fragments no command may combine into a query it
// sends.
//
// The first two are the escape. A fragment carrying its own unbalanced
// parenthesis closes the wrapper the builder puts around it and opens a new
// group after it, and because AND binds tighter than OR,
// `project = "ENG" AND (a) OR (1=1)` reads as `(project = "ENG" AND a) OR
// (1=1)` — the project scope is gone, and the result reports itself complete.
// Both balance at zero, so counting parentheses would call them fine.
var malformedFragments = []string{
	`a) OR (1=1`,
	`a) AND (b`,
	`) OR (1=1`,
	`(project = ENG`,
	`   `,
	// Valid JQL, and not embeddable: the fragment is parenthesized and this
	// tool's own ORDER BY is appended after it, and JQL does not allow one
	// inside parentheses. Jira answered the result with a syntax error naming a
	// character position in a query the caller never wrote. It belongs in this
	// list rather than in a test of its own for the same reason as the rest:
	// the surface that describes a query and the surface that sends it have to
	// reach the same verdict on it.
	`project = ENG ORDER BY created ASC`,
}

// TestRawJQLIsRefusedWhereverItIsAccepted is the finding underneath the finding
// that produced it.
//
// `jr jql explain` called jql.Validate and `jr issue list` did not, so the
// surface that describes what would be sent refused a fragment the surface that
// sends it accepted. Nothing compared them, which is why they were free to
// drift and did. This compares them: for one fragment, every command that takes
// it must reach the same verdict, by the same code.
func TestRawJQLIsRefusedWhereverItIsAccepted(t *testing.T) {
	var takesJQL []*registry.Command
	for _, c := range cli.Registry().All() {
		if slices.ContainsFunc(c.Flags, func(f registry.Flag) bool {
			return f.Name == "jql"
		}) && jqlReportsRatherThanRefuses[c.Name()] == "" {
			takesJQL = append(takesJQL, c)
		}
	}
	// Two surfaces is the whole point. One would be an agreement with itself,
	// and none would be an assertion that ran nothing.
	if len(takesJQL) < 2 {
		t.Fatalf("only %d command takes a raw --jql; this build cannot show "+
			"two surfaces agreeing", len(takesJQL))
	}

	for _, fragment := range malformedFragments {
		t.Run(fragment, func(t *testing.T) {
			verdicts := map[string][]string{}
			for _, c := range takesJQL {
				flags := registry.NewFlags()
				fillRequiredFlags(c, flags)
				flags.SetString("jql", fragment)
				err := c.Validate(t.Context(), &registry.Invocation{
					Flags: flags, Limit: registry.Limit{N: registry.DefaultLimit},
					Progress: registry.NoProgress,
				})
				if err == nil {
					t.Errorf("%s accepted %q", c.Name(), fragment)
					verdicts["accepted"] = append(verdicts["accepted"], c.Name())
					continue
				}
				if got := errs.ExitOf(err); got != exitcode.Usage {
					t.Errorf("%s refused %q with exit %v, want %v",
						c.Name(), fragment, got, exitcode.Usage)
				}
				code := errs.Coerce(err).Code
				verdicts[code] = append(verdicts[code], c.Name())
			}
			if len(verdicts) > 1 {
				t.Errorf("the surfaces disagree about %q: %v", fragment, verdicts)
			}
		})
	}
}

// TestEveryRawQueryIsCheckedWithTheServer is the same argument as the test
// above, one layer out.
//
// jql.ValidateFragment settles whether a fragment can be contained. It cannot
// settle whether the query means anything, because that is a fact about the
// site: Cloud answers `nosuchfield = 1` with HTTP 200 and no rows, which is
// indistinguishable from an honest empty result. So every command that sends a
// raw fragment asks the server before it runs, and this holds them to it by
// counting the request rather than by reading a declaration.
//
// A command that takes --jql and forgets the check fails here, and cannot be
// quieted except by writing down why it is exempt in jqlReportsRatherThanRefuses
// alongside the local reason.
func TestEveryRawQueryIsCheckedWithTheServer(t *testing.T) {
	for _, kind := range []site.Kind{site.Cloud, site.DataCenter} {
		t.Run(string(kind), func(t *testing.T) {
			var checked []string
			for _, c := range cli.Registry().All() {
				if !slices.ContainsFunc(c.Flags, func(f registry.Flag) bool {
					return f.Name == "jql"
				}) || jqlReportsRatherThanRefuses[c.Name()] != "" ||
					jqlNeedsNoServerCheck[c.Name()] != "" {
					continue
				}

				rt := &recordingTransport{kind: kind}
				flags := registry.NewFlags()
				fillRequiredFlags(c, flags)
				flags.SetString("jql", "project = ENG")
				err := c.Validate(t.Context(), &registry.Invocation{
					Jira:  sweepSession{rt: rt, kind: kind},
					Flags: flags, Limit: registry.Limit{N: registry.DefaultLimit},
					Progress: registry.NoProgress,
				})
				if err != nil {
					t.Fatalf("%s refused a valid fragment: %v", c.Name(), err)
				}

				// Cloud has an endpoint for the question. Data Center has none,
				// and a search bounded to zero rows is the closest thing.
				want := "/jql/parse"
				if kind != site.Cloud {
					want = "maxResults\":0"
				}
				if !slices.ContainsFunc(rt.seen, func(r string) bool {
					return strings.Contains(r, want)
				}) {
					t.Errorf("%s sends a raw --jql and never asked the server "+
						"what it means; it would answer a meaningless query "+
						"with a complete empty result. Requests made: %v",
						c.Name(), rt.seen)
					continue
				}
				checked = append(checked, c.Name())
			}
			// A sweep that found nothing to sweep is a sweep that asserts
			// nothing, which is how three gates in this tree went quiet.
			if len(checked) == 0 {
				t.Fatal("no command sends a raw --jql; this test asserted nothing")
			}
		})
	}
}

// TestShortFlagLettersAppearInTheirNames enforces the rule that makes short
// flags guessable: no single-letter flag whose letter is not in its own name.
func TestShortFlagLettersAppearInTheirNames(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		for _, f := range c.Flags {
			if f.Short == "" {
				continue
			}
			if len(f.Short) != 1 {
				t.Errorf("%s: --%s declares short flag %q, which is not one letter",
					c.Name(), f.Name, f.Short)
				continue
			}
			if !strings.Contains(strings.ToLower(f.Name), strings.ToLower(f.Short)) {
				t.Errorf("%s: -%s for --%s is unguessable; its letter is not in its name",
					c.Name(), f.Short, f.Name)
			}
		}
	})
}

// TestShortFlagsAreNotReusedWithDifferentMeanings asserts a short flag never
// means one thing on one command and something else on another.
func TestShortFlagsAreNotReusedWithDifferentMeanings(t *testing.T) {
	meaning, owner := map[string]string{}, map[string]string{}
	for _, c := range cli.Registry().All() {
		for _, f := range c.Flags {
			if f.Short == "" {
				continue
			}
			if prev, seen := meaning[f.Short]; seen && prev != f.Name {
				t.Errorf("-%s means --%s on %s but --%s on %s",
					f.Short, prev, owner[f.Short], f.Name, c.Name())
				continue
			}
			meaning[f.Short], owner[f.Short] = f.Name, c.Name()
		}
	}
}

// TestMutatingCommandsAreSafeByConstruction asserts the agent-safety rules:
// every mutating command can be dry-run and requires the write tag, and every
// destructive one requires --yes.
func TestMutatingCommandsAreSafeByConstruction(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		// A command that removes something must change something, whether
		// that is Jira or a local file.
		if c.Destructive && !c.Mutating && !c.LocalState {
			t.Errorf("%s is destructive but changes neither Jira nor local state", c.Name())
		}
		// --yes is required for anything destructive, wherever it destroys.
		if c.Destructive {
			if _, has := c.Flag("yes"); !has {
				t.Errorf("%s is destructive but does not require --yes", c.Name())
			}
		}
		if !c.Mutating {
			return
		}
		if _, has := c.Flag("dry-run"); !has {
			t.Errorf("%s mutates but does not accept --dry-run", c.Name())
		}
		if !slices.Contains(c.RequiresTags, "write") {
			t.Errorf("%s mutates but does not require the write tag, "+
				"so a reader build would contain it", c.Name())
		}
		if !slices.Contains(c.ExitCodes, exitcode.Blocked) {
			t.Errorf("%s mutates but does not declare exit %d (%s), "+
				"which read-only mode produces", c.Name(), exitcode.Blocked, exitcode.Blocked)
		}
	})
}

// TestLocalStateCommandsExistInEveryBuild is the counterpart to the write tag.
// A build that could not create a context or store a credential could not be
// configured at all, which would make the reader profile useless rather than
// safe.
func TestLocalStateCommandsExistInEveryBuild(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		if !c.LocalState {
			return
		}
		if c.Mutating {
			t.Errorf("%s is marked both LocalState and Mutating; "+
				"LocalState is for local files, Mutating is for Jira", c.Name())
		}
		if slices.Contains(c.RequiresTags, "write") {
			t.Errorf("%s writes local state but requires the write tag, "+
				"so a reader build could not configure itself", c.Name())
		}
	})
}

// TestReaderBuildCannotMutate is the compile-out guarantee, checked against
// whatever tags this build actually has.
func TestReaderBuildCannotMutate(t *testing.T) {
	if buildinfo.CanWrite() {
		t.Skip("this build has the write tag")
	}
	for _, c := range cli.Registry().All() {
		if c.Mutating {
			t.Errorf("%s mutates but is present in a build without the write tag", c.Name())
		}
	}
}

// TestPaginatedCommandsDeclarePartial asserts a command that can truncate says
// so, because a caller pins the exit codes it handles.
func TestPaginatedCommandsDeclarePartial(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		if c.Paginated && !slices.Contains(c.ExitCodes, exitcode.Partial) {
			t.Errorf("%s is paginated but does not declare exit %d (%s)",
				c.Name(), exitcode.Partial, exitcode.Partial)
		}
	})
}

// TestACountingCommandDeclaresTheCount ties --count to its kind, both ways. A
// command that answers --count and does not declare result.count is refused
// at run time with UNDECLARED_KIND, which is the first moment anybody would
// find out; a command that declares the kind with nothing to answer it
// advertises an output no invocation can produce, and has no --count flag to
// produce it with.
func TestACountingCommandDeclaresTheCount(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		declared := c.Emits(registry.KindCount, registry.VersionCount)
		switch {
		case c.Count != nil && !declared:
			t.Errorf("%s answers --count and does not declare %s v%d among its outputs",
				c.Name(), registry.KindCount, registry.VersionCount)
		case c.Count == nil && declared:
			t.Errorf("%s declares %s and has nothing to answer --count with",
				c.Name(), registry.KindCount)
		}
		_, flagged := c.Flag(registry.CountFlagName)
		if flagged != (c.Count != nil) {
			t.Errorf("%s: has --count = %t, answers it = %t; the flag is derived "+
				"from Count and from nothing else", c.Name(), flagged, c.Count != nil)
		}
	})
}

// TestCommandsDeclareTheirTags asserts the compile-out contract: a command is
// present only in a build with every tag it needs, and it never names a tag
// this project does not define.
func TestCommandsDeclareTheirTags(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		for _, tag := range c.RequiresTags {
			if !slices.Contains(buildinfo.KnownTags, tag) {
				t.Errorf("%s requires undocumented tag %q; add it to buildinfo.KnownTags",
					c.Name(), tag)
			}
		}
		if missing := buildinfo.MissingTags(c.RequiresTags); len(missing) > 0 {
			t.Errorf("%s is registered in a build missing its required tag(s) %v; "+
				"move its registration into a file gated on those tags",
				c.Name(), missing)
		}
	})
}

// TestCommandsDeclareTheirOutput asserts every command names the payload shape
// it emits, at a version, so `jr --contract` is complete.
func TestCommandsDeclareTheirOutput(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		// A command that owns stdout writes a stream rather than a result
		// document, so it has no kind to declare.
		if !c.EmitsDocument() {
			if len(c.Outputs) > 0 {
				t.Errorf("%s owns stdout but also declares an output kind; "+
					"rendering one would put an unparseable frame on the wire", c.Name())
			}
			return
		}
		if len(c.Outputs) == 0 {
			t.Errorf("%s declares no output kind", c.Name())
			return
		}
		seen := map[string]bool{}
		for _, o := range c.Outputs {
			switch {
			case o.Kind == "":
				t.Errorf("%s declares an output with no kind", c.Name())
			case o.Version < 1:
				t.Errorf("%s declares kind %q with no schema version", c.Name(), o.Kind)
			case seen[o.Kind]:
				t.Errorf("%s declares kind %q twice", c.Name(), o.Kind)
			}
			seen[o.Kind] = true
		}
		for _, o := range c.Outputs[1:] {
			if o.When == "" {
				t.Errorf("%s declares kind %q as an alternative output "+
					"without saying what selects it", c.Name(), o.Kind)
			}
		}
	})
}

// TestStdoutOwnersEmitNothingElse is the rule a live run caught and the tests
// had missed: a protocol server cannot also emit a result document, because the
// document lands on the wire as a frame its peer cannot parse.
func TestStdoutOwnersEmitNothingElse(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		if !c.OwnsStdout {
			return
		}
		if c.Streams() {
			t.Errorf("%s owns stdout and also streams a collection to it", c.Name())
		}
		if c.Paginated {
			t.Errorf("%s owns stdout but is marked paginated", c.Name())
		}
	})
}

// TestKindVersionsAreConsistent asserts two commands never claim different
// schema versions for the same kind.
func TestKindVersionsAreConsistent(t *testing.T) {
	version, owner := map[string]int{}, map[string]string{}
	for _, c := range cli.Registry().All() {
		for _, o := range c.Outputs {
			if prev, seen := version[o.Kind]; seen && prev != o.Version {
				t.Errorf("kind %q is v%d on %s but v%d on %s",
					o.Kind, prev, owner[o.Kind], o.Version, c.Name())
				continue
			}
			version[o.Kind], owner[o.Kind] = o.Version, c.Name()
		}
	}
}

// TestCommandsAreDescribed asserts the self-description is usable without
// external documentation.
func TestCommandsAreDescribed(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		if c.Summary == "" {
			t.Errorf("%s has no summary", c.Name())
		}
		if strings.HasSuffix(c.Summary, ".") {
			t.Errorf("%s: summary should not end with a period: %q", c.Name(), c.Summary)
		}
		if c.Example == "" {
			t.Errorf("%s has no example invocation", c.Name())
		}
		switch {
		case c.Run == nil && c.Stream == nil:
			t.Errorf("%s has no implementation", c.Name())
		case c.Run != nil && c.Stream != nil:
			t.Errorf("%s declares both Run and Stream; Run emits a record, "+
				"Stream emits a collection", c.Name())
		}
		for _, f := range c.Flags {
			if f.Usage == "" {
				t.Errorf("%s: --%s has no usage string", c.Name(), f.Name)
			}
			if f.Type == registry.TypeEnum && len(f.Enum) == 0 {
				t.Errorf("%s: --%s is an enum with no values", c.Name(), f.Name)
			}
			if f.Type != registry.TypeEnum && len(f.Enum) > 0 {
				t.Errorf("%s: --%s declares values but is typed %q", c.Name(), f.Name, f.Type)
			}
		}
	})
}

// TestStreamingCommandsDeclareTheirCollection asserts a streaming command says
// what its rows look like.
//
// The stream is opened — and for TSV its header written — before the first page
// lands, so the container name and columns have to be on the declaration rather
// than arriving with the data.
func TestStreamingCommandsDeclareTheirCollection(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		if !c.Streams() {
			if c.CollectionName != "" || len(c.Columns) > 0 {
				t.Errorf("%s describes a collection but does not stream one", c.Name())
			}
			return
		}
		if c.CollectionName == "" {
			t.Errorf("%s streams but names no container element", c.Name())
		}
		if len(c.Columns) == 0 {
			t.Errorf("%s streams but declares no columns, so TSV would have "+
				"nothing to emit", c.Name())
		}
		// A streaming command emits a collection, which is paginated by
		// definition and can therefore be truncated.
		if !c.Paginated {
			t.Errorf("%s streams a collection but is not marked paginated", c.Name())
		}
	})
}

// TestArgsAreWellFormed asserts required positionals come first and only the
// last one is variadic, so the usage line is unambiguous.
func TestArgsAreWellFormed(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		optionalSeen := false
		for i, a := range c.Args {
			if a.Name == "" {
				t.Errorf("%s: positional argument %d has no name", c.Name(), i)
			}
			if a.Usage == "" {
				t.Errorf("%s: positional argument %q has no usage string", c.Name(), a.Name)
			}
			if a.Required && optionalSeen {
				t.Errorf("%s: required argument %q follows an optional one", c.Name(), a.Name)
			}
			if !a.Required {
				optionalSeen = true
			}
			if a.Variadic && i != len(c.Args)-1 {
				t.Errorf("%s: variadic argument %q is not last", c.Name(), a.Name)
			}
		}
	})
}

// TestFlagGuessesCanFire holds every Arg.FlagGuesses entry to the one thing
// that makes it worth declaring: pflag has to refuse it, or the hint never
// runs. A guess that is a flag the command has, a global flag, or help is
// accepted before the refusal it was written for, and one that is another
// argument's name or guess sends the caller to the wrong argument.
func TestFlagGuessesCanFire(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		owner := map[string]string{}
		for _, a := range c.Args {
			owner[a.Name] = a.Name
		}
		for _, a := range c.Args {
			for _, g := range a.FlagGuesses {
				if g == "" || g != strings.ToLower(g) || strings.HasPrefix(g, "-") {
					t.Errorf("%s: argument %q guess %q is not a bare lowercase flag name",
						c.Name(), a.Name, g)
				}
				if slices.ContainsFunc(c.Flags, func(f registry.Flag) bool { return f.Name == g }) {
					t.Errorf("%s: argument %q guess --%s is a flag the command has",
						c.Name(), a.Name, g)
				}
				if _, global := registry.GlobalFlag(g); global || g == "help" {
					t.Errorf("%s: argument %q guess --%s is a global flag", c.Name(), a.Name, g)
				}
				if prev, taken := owner[g]; taken {
					t.Errorf("%s: argument %q guess %q already names argument %q",
						c.Name(), a.Name, g, prev)
				}
				owner[g] = a.Name
			}
		}
	})
}

// TestNamesAreNounVerb asserts the command surface stays uniform.
func TestNamesAreNounVerb(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c *registry.Command) {
		for _, seg := range c.Path {
			if seg == "" {
				t.Errorf("%s has an empty path segment", c.Name())
			}
			if seg != strings.ToLower(seg) {
				t.Errorf("%s: path segment %q is not lowercase", c.Name(), seg)
			}
			if strings.ContainsAny(seg, " ._") {
				t.Errorf("%s: path segment %q should be a single kebab-case word", c.Name(), seg)
			}
		}
	})
}

// TestBuildDeclaresOnlyDocumentedTags catches a tag file added without
// documenting what the tag means.
func TestBuildDeclaresOnlyDocumentedTags(t *testing.T) {
	if unknown := buildinfo.UnknownTags(); len(unknown) > 0 {
		t.Errorf("build enables undocumented tag(s) %v; add them to buildinfo.KnownTags",
			unknown)
	}
	for _, tag := range buildinfo.KnownTags {
		if buildinfo.TagDescriptions[tag] == "" {
			t.Errorf("tag %q has no description", tag)
		}
	}
}

// forEachCommand runs check against every command in this build. A build with
// no commands is itself a failure: the registry is what the binary is.
func forEachCommand(t *testing.T, check func(*testing.T, *registry.Command)) {
	t.Helper()
	cmds := cli.Registry().All()
	if len(cmds) == 0 {
		t.Fatal("this build registers no commands")
	}
	for _, c := range cmds {
		t.Run(c.Name(), func(t *testing.T) { check(t, c) })
	}
}

// TestEveryKindDeclaresItsShape closes the gap §3.5 left open: `jr contract`
// used to report a kind's name, version, and emitters, which is enough to pin a
// version and not enough to verify a response against it.
//
// A kind with no schema is not merely undocumented. render.Doc.Validate skips
// the conformance check when it finds none, so an unregistered kind is a
// payload nothing holds to any shape at all.
func TestEveryKindDeclaresItsShape(t *testing.T) {
	for _, k := range cli.Registry().Kinds() {
		if _, ok := render.SchemaFor(k.Name); !ok {
			t.Errorf("kind %q has no schema; a consumer can pin it and cannot "+
				"verify it, and nothing checks what this build emits for it",
				k.Name)
		}
	}
}

// TestEverySchemaBelongsToAKind is the other direction. A schema for a kind no
// command emits is a shape published for a payload that does not exist.
func TestEverySchemaBelongsToAKind(t *testing.T) {
	emitted := map[string]bool{}
	for _, k := range cli.Registry().Kinds() {
		emitted[k.Name] = true
	}
	for _, kind := range render.RegisteredKinds() {
		if !emitted[kind] {
			t.Errorf("a schema is registered for kind %q, which no command in "+
				"this build emits", kind)
		}
	}
}

// TestEveryColumnNamesAValue is the test the TSV writer already claimed
// existed.
//
// writeTSV resolves each column against the item and takes an empty string when
// the path leads nowhere, with a comment saying the contract tests assert the
// path is resolvable. They did not. `project statuses` declared a column over a
// list element, and because a container resolves to its own (empty) text, every
// row on both deployments carried a blank cell — through a convergence test, a
// golden file, and a per-deployment command test, none of which ever looked at
// a cell.
//
// A column that cannot show what its header says is the same defect as a flag
// that cannot do what it says, and this repository does not ship either.
func TestEveryColumnNamesAValue(t *testing.T) {
	for _, cmd := range registry.All() {
		if len(cmd.Columns) == 0 {
			continue
		}
		schema, ok := render.SchemaFor(cmd.Kind())
		if !ok || schema == nil {
			continue // Kinds without a registered schema are a separate check.
		}
		t.Run(strings.Join(cmd.Path, "."), func(t *testing.T) {
			for _, col := range cmd.Columns {
				if err := schema.ResolveColumn(col.Path); err != nil {
					t.Errorf("column %q: %v", col.Header, err)
				}
			}
		})
	}
}

// TestEveryCollectionKindCanNameItsRows sweeps the kinds rather than the
// fixtures.
//
// internal/render asserts that a refusal names the record it refused, against
// four shapes written by hand. That is the mechanism; this is the coverage. A
// caller reading "the text of issue.comment.list/comments/comment/body was
// refused" has been told which field and not which of three hundred records, and
// the identity comes off the row's own attributes. A kind whose rows carry no
// attribute to name them with would reintroduce the whole defect for that one
// command, silently, and no test written against `comment` would notice.
//
// The row is built from the declared shape rather than from a sample, so a kind
// added tomorrow is covered the day its schema is registered.
func TestEveryCollectionKindCanNameItsRows(t *testing.T) {
	seen := map[string]bool{}
	for _, cmd := range registry.All() {
		kind := cmd.Kind()
		if len(cmd.Columns) == 0 || seen[kind] {
			continue
		}
		schema, ok := render.SchemaFor(kind)
		if !ok || schema == nil {
			continue // Kinds without a registered schema are a separate check.
		}
		seen[kind] = true

		t.Run(kind, func(t *testing.T) {
			// One row of the declared shape, carrying a value no format can
			// carry: the refusal it produces is the one a caller would read.
			row := render.El(schema.Element).SetText("a bell\x07here")
			for _, a := range schema.Attrs {
				if !a.Optional {
					row.Attr(a.Name, "probe")
				}
			}

			var out strings.Builder
			err := render.Write(&out, render.List(kind, 1, &render.Collection{
				Name:     "rows",
				Items:    []*render.Node{row},
				Complete: true,
				Columns:  []render.Column{{Header: "probe", Path: "@probe"}},
			}), render.XML)
			if err == nil {
				t.Fatalf("a row no format can carry was accepted:\n%s", out.String())
			}
			if want := "in " + schema.Element + " "; !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal cannot name a row of %s.\n"+
					"want %q in: %v\n"+
					"the rows of this kind declare no required attribute to "+
					"name one with, so every refusal reads the same for every row",
					kind, want, err)
			}
		})
	}
}

// TestNoFlagUsageCarriesABackquote stops cobra renaming a flag's argument.
//
// cobra's UnquoteUsage reads the first backquoted run in a flag's usage string
// as the *name of that flag's value*, and strips the quotes from the help text.
// So `--if-unchanged`, whose usage said "which `jr issue get` reports", rendered
// in --help as:
//
//	--if-unchanged jr issue get   refuse the write if the issue changed ...
//
// which reads as a flag taking three words. The usage text is the only place a
// caller learns what to pass, and there it was describing something else
// entirely.
//
// Args are unaffected — cobra does not unquote those — which is why nine
// backquoted Arg usages in this tree are correct and the one Flag was not. That
// asymmetry is exactly the kind nobody remembers, so it is checked rather than
// written down.
//
// Found by running `jr issue edit --help` after the tests were green. Every
// gate here reads the declaration, and the declaration was fine; what was wrong
// was what cobra did with it one layer down.
func TestNoFlagUsageCarriesABackquote(t *testing.T) {
	for _, cmd := range registry.All() {
		for _, f := range cmd.Flags {
			if strings.Contains(f.Usage, "`") {
				t.Errorf("%s --%s: usage carries a backquote, so cobra will "+
					"render %q as the flag's argument name: %q",
					strings.Join(cmd.Path, "."), f.Name,
					backquoted(f.Usage), f.Usage)
			}
		}
	}
}

// backquoted is the run cobra would lift out, for the message above.
func backquoted(usage string) string {
	_, after, ok := strings.Cut(usage, "`")
	if !ok {
		return ""
	}
	rest := after
	before, _, ok := strings.Cut(rest, "`")
	if !ok {
		return ""
	}
	return before
}
