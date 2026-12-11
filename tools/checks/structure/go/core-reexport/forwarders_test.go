package corereexport

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// A field of a variable of the package, a conversion to a type of another package, a function that only returns and a
// call that passes the parameters in another order are not re-exports.
func TestReexportRule_AcceptsWhatOnlyLooksLikeAForwarder(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"port/port.go": `package port

type Name string

type Reader interface{ Read() string }

func Pair(first, second string) Reader { return nil }
`,
		"contract/contract.go": `package contract

import "fixture/port"

var shelf = struct{ Title string }{Title: "Reading list"}

var Title = shelf.Title

func Rename(title string) port.Name { return port.Name(title) }

func Stop() { return }

func Pair(first, second string) port.Reader { return port.Pair(second, first) }
`,
	})
	found, _ := getReexports(load.LoadFixture(t, dir), func(path string) bool { return strings.HasPrefix(path, "fixture/") })
	if got := load.FormatFindings(found); len(got) != 0 {
		t.Errorf("the rule rejects %v, want nothing", got)
	}
}
