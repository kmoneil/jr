package cli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/kmoneil/jr/internal/buildinfo"
	"github.com/kmoneil/jr/internal/registry"
)

// positionalArg answers the caller who typed an argument as a flag, by finding
// the argument they meant: the one whose name they typed, or the one that
// declares what they typed among its FlagGuesses. It returns the command and
// the argument's index, or nil when the flag names no argument.
//
// `jr sprint add --sprint 128 ENG-1` is not a typo. The word is declared, it is
// one token away from where it belongs, and it is a positional argument.
// Ranking it against the flags finds nothing, and "nothing close" is the right
// answer to a typo and the wrong one here: the caller guessed the wrong kind of
// token, not the wrong spelling, and telling them so is a different sentence.
// `jr issue move ENG-101 --to Done` is the same mistake under a name jr never
// used, which is why an argument can declare the names callers arrive with.
//
// Exact match only, and ahead of the distance ranking. A fuzzy match would put
// `--issues` one edit from the `issue` argument on half the commands in this
// tree, and the hint would start firing on real typos, where the flag advice is
// the advice that helps.
func (a *app) positionalArg(cmd *cobra.Command, typed string) (*registry.Command, int) {
	if a.reg == nil {
		return nil, -1
	}
	rc, ok := a.reg.Lookup(cmd.Annotations[annotationCommand])
	if !ok {
		return nil, -1
	}
	same := func(name string) bool { return strings.EqualFold(name, typed) }
	for i, arg := range rc.Args {
		if same(arg.Name) || slices.ContainsFunc(arg.FlagGuesses, same) {
			return rc, i
		}
	}
	return nil, -1
}

// positionalDetail is the sentence that says where the word goes. A guess
// names the argument it stands for, because `--to` does not say "transition"
// and the usage line does.
func positionalDetail(rc *registry.Command, i int, typed string) string {
	name := rc.Args[i].Name
	usage := buildinfo.App + " " + rc.UseLine() + " " + rc.ArgSpec()
	if strings.EqualFold(name, typed) {
		return name + " is an argument, not a flag: " + usage
	}
	return "--" + typed + " stands for " + name + ", which is an argument, not a flag: " + usage
}

// movedInvocation is the caller's own command line with the value they gave
// the flag moved to where the argument goes: `jr issue move ENG-101 --to Done
// --dry-run` becomes `jr issue move ENG-101 Done --dry-run`. A remedy the
// caller can run beats a pointer to help that they have to read and apply.
//
// It returns "" whenever the rewrite is not certain, and the refusal keeps the
// pointer to help: the flag given twice or with no value, a value that would
// read as a flag, any other token this command does not declare, an earlier
// argument missing, or a result with the wrong number of arguments. A remedy
// that is wrong is worse than one that is general.
func (a *app) movedInvocation(cmd *cobra.Command, rc *registry.Command, i int, typed string) string {
	split, ok := splitArgv(a.argv, cmd.Flags(), typed)
	if !ok || strings.HasPrefix(split.value, "-") {
		return ""
	}
	own, ok := ownPositionals(split, rc.Path)
	if !ok {
		return ""
	}
	minArgs, maxArgs := rc.ArgBounds()
	given := len(own) + 1
	if len(own) < i || given < minArgs || (maxArgs >= 0 && given > maxArgs) {
		return ""
	}
	at := placement(split, own, i, i == len(rc.Args)-1)
	out := slices.Insert(slices.Clone(split.argv), at, split.value)

	words := make([]string, 0, len(out)+1)
	words = append(words, buildinfo.App)
	for _, w := range out {
		words = append(words, shellWord(w))
	}
	return strings.Join(words, " ")
}

// ownPositionals is the positionals after the command's own path, which comes
// first among them as cobra found it. Anything else there (an alias, a prefix)
// is not a shape the rewrite has to reason about, so it is refused.
func ownPositionals(split argvSplit, path []string) ([]int, bool) {
	if len(split.positionals) < len(path) {
		return nil, false
	}
	for k, word := range path {
		if split.argv[split.positionals[k]] != word {
			return nil, false
		}
	}
	return split.positionals[len(path):], true
}

// placement is where in split.argv the value goes for argument i.
//
// Where the caller typed the flag is the best place when it is already the
// right place, which it usually is. Otherwise the last argument goes last,
// after any keys a bulk move put ahead of it, and any other goes in front of
// the positional that now holds its place.
func placement(split argvSplit, own []int, i int, last bool) int {
	before := 0
	for _, p := range own {
		if p < split.at {
			before++
		}
	}
	switch {
	case last && before == len(own), !last && before == i:
		return split.at
	case last || len(own) == i:
		return len(split.argv)
	default:
		return own[i]
	}
}

// argvSplit is an argv with one unknown flag and its value taken out, where
// the flag was, and the index of every positional token in what is left.
type argvSplit struct {
	argv        []string
	value       string
	at          int
	positionals []int
}

// splitter is the state of one splitArgv pass.
type splitter struct {
	argvSplit

	in    []string
	flags *pflag.FlagSet
	typed string
	found bool
}

// splitArgv reads argv the way pflag reads it, against the flags this command
// declares, and takes out the one unknown flag the caller typed. It refuses
// (ok false) on anything it cannot classify for certain, which includes every
// other unknown flag and the typed one given twice or with nothing after it.
func splitArgv(argv []string, flags *pflag.FlagSet, typed string) (argvSplit, bool) {
	sp := splitter{in: argv, flags: flags, typed: typed}
	for k := 0; k < len(argv); {
		n := sp.take(k)
		if n == 0 {
			return argvSplit{}, false
		}
		k += n
	}
	return sp.argvSplit, sp.found
}

// take reads the token at k, and the value it consumes, and returns how many
// tokens that was: 0 for one it cannot read.
func (sp *splitter) take(k int) int {
	tok := sp.in[k]
	switch {
	case tok == "--":
		sp.argv = append(sp.argv, tok)
		for _, rest := range sp.in[k+1:] {
			sp.positional(rest)
		}
		return len(sp.in) - k
	case strings.HasPrefix(tok, "--"):
		return sp.long(k)
	case strings.HasPrefix(tok, "-") && len(tok) > 1:
		takesNext, ok := shorthands(tok[1:], sp.flags)
		if !ok {
			return 0
		}
		return sp.keep(k, takesNext)
	default:
		sp.positional(tok)
		return 1
	}
}

// long reads `--name` or `--name=value`: the typed flag is lifted out, any
// other has to be one the command declares.
func (sp *splitter) long(k int) int {
	name, inline, hasValue := strings.Cut(sp.in[k][2:], "=")
	if name == sp.typed {
		return sp.lift(k, inline, hasValue)
	}
	f := sp.flags.Lookup(name)
	if f == nil {
		return 0
	}
	return sp.keep(k, !hasValue && f.NoOptDefVal == "")
}

// lift takes the typed flag and its value out of the argv, once.
func (sp *splitter) lift(k int, inline string, hasValue bool) int {
	if sp.found {
		return 0
	}
	sp.found = true
	sp.at = len(sp.argv)
	if hasValue {
		sp.value = inline
		return 1
	}
	if k+1 >= len(sp.in) {
		return 0
	}
	sp.value = sp.in[k+1]
	return 2
}

// keep keeps a declared flag, and the token after it when it takes one.
func (sp *splitter) keep(k int, takesNext bool) int {
	sp.argv = append(sp.argv, sp.in[k])
	if takesNext && k+1 < len(sp.in) {
		sp.argv = append(sp.argv, sp.in[k+1])
		return 2
	}
	return 1
}

// positional keeps a positional token and records where it is.
func (sp *splitter) positional(tok string) {
	sp.positionals = append(sp.positionals, len(sp.argv))
	sp.argv = append(sp.argv, tok)
}

// shorthands reads a run of single-letter flags, `-vq` or `-ojson`, and
// reports whether the last one takes the next token as its value. A letter the
// command does not declare makes the whole run unreadable.
func shorthands(run string, flags *pflag.FlagSet) (takesNext, ok bool) {
	for k := range len(run) {
		f := flags.ShorthandLookup(run[k : k+1])
		if f == nil {
			return false, false
		}
		if f.NoOptDefVal == "" {
			// The rest of the run, if any, is this flag's value.
			return k == len(run)-1, true
		}
	}
	return false, true
}

// shellWord quotes w for a POSIX shell when it needs it, so a remedy carrying
// `In Progress` pastes as one argument and not two.
func shellWord(w string) string {
	safe := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("-_./:=@%+,", r)
	}
	if w != "" && !strings.ContainsFunc(w, func(r rune) bool { return !safe(r) }) {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}
