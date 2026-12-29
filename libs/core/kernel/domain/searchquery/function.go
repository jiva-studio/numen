package searchquery

import (
	"slices"
)

// FunctionArgumentsError is a call of a plugin function whose arguments the plugin rejects. Message is a key of the
// sentences of libs/shared/protocol/texts with the values of Params.
type FunctionArgumentsError struct {
	Message string
	Params  map[string]string
}

func (e *FunctionArgumentsError) Error() string {
	return "the function rejects these arguments: " + e.Message
}

// FunctionError is a call of a plugin function that failed.
type FunctionError struct {
	Function string
	Err      error
}

func (e *FunctionError) Error() string {
	return "the function " + e.Function + " failed: " + e.Err.Error()
}

// Unwrap returns the failure of the call.
func (e *FunctionError) Unwrap() error { return e.Err }

// Argument is the value of one argument of a call of a plugin function, by the name the manifest gives it.
type Argument struct {
	Name   string
	Type   ValueType
	String string
	Int    int64
	Bool   bool
}

// Call is one distinct call of a plugin function in a query. IsPositive is set when it appears at least once
// without a negation.
type Call struct {
	PluginID   string
	Function   string
	Arguments  []Argument
	Position   Position
	IsPositive bool
}

func (c Call) isSame(other Call) bool {
	return c.PluginID == other.PluginID && c.Function == other.Function && slices.Equal(c.Arguments, other.Arguments)
}

// FunctionCall is a call of a plugin function as the plugin receives it: on one vault, for the search of one
// generation of its index.
type FunctionCall struct {
	PluginID        string
	Function        string
	Arguments       []Argument
	VaultID         string
	IndexGeneration string
}

// FunctionAnswer is the paths a plugin function holds for. EstimatedCount is how many documents it holds
// for in all, when the answer is cut at a limit.
type FunctionAnswer struct {
	Paths          []string
	EstimatedCount int64
	Warning        string
}

// FoundPaths are, for some calls of a query by their index, every path the call holds for.
type FoundPaths map[int][]string

// MergeCatalog returns the built-in functions followed by the contributed ones, with the kinds of the built-in
// catalog. A contributed function whose name is already in the catalog is left out.
func MergeCatalog(builtin Catalog, contributed []Function) Catalog {
	merged := Catalog{Functions: slices.Clone(builtin.Functions), Kinds: slices.Clone(builtin.Kinds)}
	for _, f := range contributed {
		if _, isTaken := merged.FindFunction(f.Name); !isTaken {
			merged.Functions = append(merged.Functions, f)
		}
	}
	return merged
}

// ListFunctionNames returns the names of the functions, variables and stages of the catalog.
func ListFunctionNames(c Catalog) []string {
	names := make([]string, len(c.Functions))
	for i, f := range c.Functions {
		names[i] = f.Name
	}
	return names
}
