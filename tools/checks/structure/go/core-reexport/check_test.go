package corereexport

import (
	"go/ast"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// A re-export is an alias of a named type or of an unnamed interface, an exported variable or constant set
// to a member of another package of the repository, or an exported function that calls a function of
// another such package with its own parameters and has its signature. An alias of a type of its own package
// or of a package outside the repository, and a function with another signature, are accepted.
func TestReexportRule_RejectsAnAliasOfAnotherPackagesType(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"port/port.go": `package port

type Reader interface{ Read() string }

type Note struct{ Title string }

const Limit = 3

var Default = Note{}

func Open(name string) Reader { return nil }

func Close() {}
`,
		"contract/contract.go": `package contract

import (
	"strings"

	"fixture/port"
)

type Reader = port.Reader

type Own struct{}

type Local = Own

type Builder = strings.Builder

type Notes = []port.Note

type Anonymous = interface{ Read() string }

const Limit = port.Limit

var Default = port.Default

func Open(name string) port.Reader { return port.Open(name) }

func Close() { port.Close() }

func Trim(name string) port.Reader { return port.Open(name + "x") }

func Swap(a, b string) port.Reader { return port.Open(b) }

func Wrap(name string) any { return port.Open(name) }
`,
	})
	found, read := getReexports(load.LoadFixture(t, dir), func(path string) bool { return strings.HasPrefix(path, "fixture/") })
	want := []string{
		"contract.go:9 contract.Reader = fixture/port.Reader",
		"contract.go:19 contract.Anonymous is an alias of an unnamed interface",
		"contract.go:21 contract.Limit = fixture/port.Limit",
		"contract.go:23 contract.Default = fixture/port.Default",
		"contract.go:25 contract.Open forwards to fixture/port.Open",
		"contract.go:27 contract.Close forwards to fixture/port.Close",
	}
	got := load.FormatFindings(found)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
	if read != 8 {
		t.Errorf("%d type names read, want 8", read)
	}
}

func TestReexportRule_CoversNonReexportEdgeCases(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"port/port.go": `package port

type Reader interface{ Read() string }

func Open(name string) Reader { return nil }
func Multi() (int, int) { return 1, 2 }
const Limit = 3
`,
		"contract/contract.go": `package contract

import (
	"strings"

	"fixture/port"
)

type BuiltinAlias = error

const unexportedConst = port.Limit

var (
	unexportedVar = port.Open
	stdVar        = strings.TrimSpace
	ownVar        = OwnFunc
)

func OwnFunc(name string) port.Reader { return port.Open(name) }

func unexportedForward(name string) port.Reader { return port.Open(name) }

type S struct{}

func (S) Method(name string) port.Reader { return port.Open(name) }

func TwoStmts(name string) port.Reader {
	_ = name
	return port.Open(name)
}

func MultiReturn() (int, int) { return 1, 2 }

func NonCall() int { return 1 }

func LocalCall(name string) port.Reader { return OwnFunc(name) }

func StdCall(s string) string { return strings.TrimSpace(s) }

func CallOnExpr(fn func() func()) { fn()() }
`,
	})
	pkgs := load.LoadFixture(t, dir)
	found, _ := getReexports(pkgs, func(path string) bool { return strings.HasPrefix(path, "fixture/") })
	want := []string{"contract.go:19 contract.OwnFunc forwards to fixture/port.Open"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
	if _, ok := getForwardedCall(pkgs[0], &ast.FuncDecl{Name: ast.NewIdent("Bodyless")}, func(string) bool { return true }); ok {
		t.Error("bodyless FuncDecl should not be a forwarder")
	}
	if !isRepoPath(load.NumenRoot+"/libs/core/kernel") || isRepoPath("example.com/other") {
		t.Error("isRepoPath mismatch")
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
