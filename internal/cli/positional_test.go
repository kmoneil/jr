package cli_test

import (
	"context"
	"html"
	"strings"
	"testing"

	"github.com/kmoneil/jr/internal/exitcode"
	"github.com/kmoneil/jr/internal/registry"
	"github.com/kmoneil/jr/internal/render"
)

// positionalFake declares the two shapes issue 344 is about, without the write
// tag the real commands need: `fake move`, whose last argument is the one a
// caller types as --to, and `fake add`, whose first argument is the one a
// caller types as --sprint.
func positionalFake() *registry.Registry {
	r := registry.New()
	run := func(context.Context, *registry.Invocation) (*render.Doc, error) {
		return render.Record("fake.done", 1, render.El("done")), nil
	}
	r.Register(&registry.Command{
		Path:    []string{"fake", "move"},
		Summary: "Move something",
		Example: "jr fake move ENG-1 Done",
		Args: []registry.Arg{
			{Name: "key", Usage: "issue key"},
			{
				Name: "transition", Usage: "transition, always last", Variadic: true,
				FlagGuesses: []string{"to", "status"},
			},
		},
		Flags: []registry.Flag{
			{Name: "dry-run", Type: registry.TypeBool, Usage: "print the request"},
			{Name: "comment", Type: registry.TypeString, Usage: "a comment"},
		},
		Outputs: []registry.Output{{Kind: "fake.done", Version: 1}},
		Run:     run,
	})
	r.Register(&registry.Command{
		Path:    []string{"fake", "add"},
		Summary: "Add something",
		Example: "jr fake add 128 ENG-1",
		Args: []registry.Arg{
			{Name: "sprint", Usage: "sprint id", Required: true},
			{Name: "issue", Usage: "issue key", Required: true, Variadic: true},
		},
		Flags: []registry.Flag{
			{Name: "dry-run", Type: registry.TypeBool, Usage: "print the request"},
		},
		Outputs: []registry.Output{{Kind: "fake.done", Version: 1}},
		Run:     run,
	})
	return r
}

// TestAFlagGuessForAnArgumentSaysWhereItGoes is issue 344. `--to` is what
// other Jira CLIs call the target of a transition, jr takes it as the last
// argument, and the refusal said `unknown flag: --to` with nothing after it,
// because no declared flag is near `to`. The caller is told which argument the
// flag stands for, and handed their own command line with the value moved to
// where it goes, so the next run is a paste and not a read of --help.
func TestAFlagGuessForAnArgumentSaysWhereItGoes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		detail string
		remedy string
	}{
		{
			name:   "a guess, valued by the next token",
			args:   []string{"fake", "move", "ENG-1", "--to", "In Progress", "--dry-run"},
			detail: "--to stands for transition, which is an argument, not a flag",
			remedy: "run `jr fake move ENG-1 'In Progress' --dry-run`",
		},
		{
			name:   "a guess, valued inline",
			args:   []string{"fake", "move", "ENG-1", "--status=Done"},
			detail: "--status stands for transition",
			remedy: "run `jr fake move ENG-1 Done`",
		},
		{
			name:   "the last argument after a bulk move's keys",
			args:   []string{"fake", "move", "ENG-1", "ENG-3", "--to", "Done"},
			detail: "--to stands for transition",
			remedy: "run `jr fake move ENG-1 ENG-3 Done`",
		},
		{
			name: "a flag's value is not taken for an argument",
			args: []string{
				"fake", "move", "--comment", "it's done", "ENG-1", "--to", "Done",
			},
			detail: "--to stands for transition",
			remedy: `run ` + "`" + `jr fake move --comment 'it'\''s done' ENG-1 Done` + "`",
		},
		{
			name:   "a global flag ahead of the path",
			args:   []string{"--format", "xml", "fake", "move", "ENG-1", "--to", "Done"},
			detail: "--to stands for transition",
			remedy: "run `jr --format xml fake move ENG-1 Done`",
		},
		{
			name:   "the argument's own name, placed first",
			args:   []string{"fake", "add", "--sprint", "128", "ENG-1", "ENG-2"},
			detail: "sprint is an argument, not a flag",
			remedy: "run `jr fake add 128 ENG-1 ENG-2`",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runGated(t, positionalFake(), nil, tc.args...)

			if got.exit != exitcode.Usage {
				t.Fatalf("exit = %v, want %v\nstderr: %s", got.exit, exitcode.Usage, got.stderr)
			}
			if d := html.UnescapeString(element(got.stderr, "detail")); !strings.Contains(d, tc.detail) {
				t.Errorf("detail = %q, want it to carry %q", d, tc.detail)
			}
			if r := html.UnescapeString(element(got.stderr, "remedy")); r != tc.remedy {
				t.Errorf("remedy = %q\nwant      %q", r, tc.remedy)
			}
		})
	}
}

// TestAMovedInvocationIsOnlyOfferedWhenItIsCertain is the other half. A
// remedy is something a caller runs without reading, so a rewrite the code
// cannot be sure of is not offered: the refusal still says which argument was
// meant, and the remedy stays the pointer to help.
func TestAMovedInvocationIsOnlyOfferedWhenItIsCertain(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"an earlier argument is missing", []string{"fake", "move", "--to", "Done"}},
		{"the flag has no value", []string{"fake", "move", "ENG-1", "--to"}},
		{"the value reads as a flag", []string{"fake", "move", "ENG-1", "--to", "--dry-run"}},
		{"the flag is given twice", []string{"fake", "move", "ENG-1", "--to", "A", "--to", "B"}},
		{"another flag is unknown too", []string{"fake", "move", "ENG-1", "--to", "Done", "--nope"}},
		{"a required argument is still missing", []string{"fake", "add", "--sprint", "128"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runGated(t, positionalFake(), nil, tc.args...)

			if got.exit != exitcode.Usage {
				t.Fatalf("exit = %v, want %v\nstderr: %s", got.exit, exitcode.Usage, got.stderr)
			}
			if !strings.Contains(element(got.stderr, "detail"), "an argument, not a flag") {
				t.Errorf("the refusal did not say what the word is:\n%s", got.stderr)
			}
			if r := element(got.stderr, "remedy"); !strings.HasSuffix(r, "--help`") {
				t.Errorf("an uncertain rewrite was offered: %q", r)
			}
		})
	}
}
