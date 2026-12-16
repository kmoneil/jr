package registry

import (
	"context"
	"strconv"

	"github.com/kmoneil/jr/internal/render"
)

// The result.count kind lives here for the reason request.cost does: any
// command that can count its own result answers --count with one, and
// resources may not import each other.
const (
	KindCount    = "result.count"
	VersionCount = 1
)

// CountFlagName is the flag a command carries when it declares Count.
const CountFlagName = "count"

// How a count was known. A count is exact either way; the two differ in what
// they cost, which is why the answer names the one it used.
const (
	// CountMethodTotal is the total the server reports for the query, read
	// from a search that returns no rows: one request, whatever the size.
	CountMethodTotal = "total"
	// CountMethodWalk is every match read, ids only, and counted here. It is
	// what a deployment whose only count is an estimate costs: a request per
	// page of the result.
	CountMethodWalk = "walk"
)

// CountFunc answers --count: how many results this invocation would return,
// with none of them fetched or written. It runs after Validate, as a run would.
type CountFunc func(ctx context.Context, inv *Invocation) (Count, error)

func init() {
	render.RegisterSchema(KindCount, CountSchema())
}

// CountSchema is the shape of a count.
func CountSchema() *render.Schema {
	return &render.Schema{
		Element: "count",
		Attrs: []render.Field{
			{Name: "matches", Type: render.TypeInt},
			{
				Name: "method", Type: render.TypeString,
				Enum: []string{CountMethodTotal, CountMethodWalk},
			},
		},
	}
}

// Count is how many results a query matched.
//
// There is no approximate form. A count that is an estimate is the answer
// --explain-cost gives, and says so; the answer --count gives is a number a
// caller can act on, so a deployment that can only estimate pays for the walk
// instead.
type Count struct {
	Matches int
	Method  string
}

// Node renders a count.
func (c Count) Node() *render.Node {
	return render.El("count").
		Attr("matches", strconv.Itoa(c.Matches)).
		Attr("method", c.Method)
}

// Doc is the count as the document --count answers with.
func (c Count) Doc() *render.Doc {
	return render.Record(KindCount, VersionCount, c.Node())
}

// CountFlag is the --count flag a command that declares Count carries.
//
// It is derived rather than declared, as --limit is from Paginated, so the
// flag cannot exist on a command with nothing to answer it, and every consumer
// of AllFlags (the cobra binder, `jr schema`, the command reference and the
// MCP tool list) has it from the one place.
func CountFlag() Flag {
	return Flag{
		Name: CountFlagName, Type: TypeBool,
		Usage: "print how many results match instead of the results; exact on " +
			"every deployment, which costs one request on Data Center and a " +
			"walk of every match, a request per hundred, on Cloud",
	}
}

// Counting reports whether this invocation asked for a count rather than the
// results.
func (c *Command) Counting(inv *Invocation) bool {
	return c.Count != nil && inv.Flags.Bool(CountFlagName)
}
