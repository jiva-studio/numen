package wiringonly

import (
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule, in the root and in the packages below it, rejects an import of the machine, of randomness and of
// cryptography, a call that prints, and a function with more decisions than wiring takes, and accepts a function
// that selects and connects.
func TestWiringOnlyRule_RejectsTechnologyPrintingAndDecisions(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"container/wire.go": `package container

import (
	"crypto/rand"
	"fmt"
	"os"
)

func Connect(a, b func() int) int { return a() + b() }

func Guard(a func() int) int {
	if a == nil {
		return 0
	}
	return a()
}

func Choose(values []int, limit int) int {
	total := 0
	for _, value := range values {
		if value > limit && value%2 == 0 {
			total += value
		}
	}
	return total
}

func Print() {
	fmt.Println(os.Args, rand.Reader)
}
`,
		"container/wire_other.go":         "package container\n\nfunc Other() {}\n",
		"container/internal/part/part.go": "package part\n\nimport \"os\"\n\nfunc Args() []string { return os.Args }\n",
		"other/other.go": `package other

import "os"

func Read() []string { return os.Args }
`,
	})
	found, functions := getWiringFindings(load.LoadFixture(t, dir), "fixture/container", "fixture/usecase")
	want := []string{
		"part.go:3 imports os",
		"wire.go:18 Choose has complexity 4",
		"wire.go:29 calls fmt.Println",
		"wire.go:4 imports crypto/rand",
		"wire.go:6 imports os",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) || functions != 6 {
		t.Errorf("the rule rejects %v with %d functions read, want %v with 6", got, functions, want)
	}
}

// The rule rejects a call of a method of a use case type in the root, in a package below it and inside a function
// literal, and passes building a use case with its constructor or a method that returns it, handing on its method value and calling a port interface a use case
// package declares.
func TestWiringOnlyRule_RejectsRunningAUseCase(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/save/save.go": `package save

type Store interface{ Put(string) }

type Save struct{ store Store }

func New(store Store) *Save { return &Save{store: store} }

func (s *Save) Execute(text string) { s.store.Put(text) }

func (s Save) Name() string { return "save" }

func (s Save) WithStore(store Store) Save { s.store = store; return s }
`,
		"container/wire.go": `package container

import "fixture/usecase/save"

func Build(store save.Store) func(string) {
	use := save.New(store)
	use.Execute("first")
	store.Put("direct")
	return use.Execute
}

func Later(store save.Store) func() {
	return func() { save.New(store).Execute("later") }
}

func Rebuild(use save.Save, store save.Store) save.Save { return use.WithStore(store) }
`,
		"container/internal/part/part.go": "package part\n\nimport \"fixture/usecase/save\"\n\nfunc Name(s save.Save) string { return s.Name() }\n",
	})
	found, _ := getWiringFindings(load.LoadFixture(t, dir), "fixture/container", "fixture/usecase")
	want := []string{
		"part.go:5 runs save.Save.Name",
		"wire.go:13 runs save.Save.Execute",
		"wire.go:7 runs save.Save.Execute",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
