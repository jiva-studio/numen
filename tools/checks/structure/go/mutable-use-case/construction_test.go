package mutableusecase

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// The rule rejects a With method that assigns a field after another target, accepts one that assigns the receiver
// itself or a field of another value, and counts the use cases of two packages but not of an adapter.
func TestWithMethodRule_RejectsOnlyAnAssignmentThroughTheReceiver(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/find/find.go": `package find

type Find struct{ limit int }

func (*Find) Execute() {}

func (f *Find) WithReset() { f = nil }

func (f *Find) WithOther(limit int) {
	other := &Find{}
	other.limit = limit
}

func (f *Find) WithPair(limit int) {
	var previous int
	previous, f.limit = f.limit, limit
	_ = previous
}
`,
		"usecase/sort/sort.go": `package sort

type Sort struct{}

func (Sort) Execute() {}
`,
		"adapter/search/search.go": `package search

type Search struct{ limit int }

func (*Search) Execute() {}

func (s *Search) WithLimit(limit int) { s.limit = limit }
`,
	})
	found, useCases := listMutatingWithMethods(load.LoadFixture(t, dir))
	want := []string{"find.go:14 Find.WithPair changes the use case after construction"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
	if useCases != 2 {
		t.Errorf("%d use cases read, want 2", useCases)
	}
}

// A method whose name starts with New assigns a function field late, a package variable is no field, and the function
// fields of two packages are counted.
func TestFunctionFieldRule_RejectsALateAssignmentInAMethodNamedLikeAConstructor(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"adapter/store/store.go": `package store

type Store struct {
	Notify func()
}

var Default func()

func (s *Store) NewSession() { s.Notify = nil }
`,
		"adapter/index/index.go": `package index

type Index struct {
	Refresh func()
}
`,
		"container/wire.go": `package container

import "fixture/adapter/store"

func Wire() { store.Default = nil }
`,
	})
	found, fields := listLateFunctionFields(load.LoadFixture(t, dir))
	want := []string{"store.go:9 assigns the function field Notify after construction"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) {
		t.Errorf("the rule rejects %v, want %v", got, want)
	}
	if fields != 2 {
		t.Errorf("%d function fields read, want 2", fields)
	}
}

// A constructor returns an error only when it returns more than one value and the last is an error; methods and other
// functions are no constructors.
func TestCountConstructors_CountsOnlyFunctionsNamedNew(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"adapter/store/store.go": `package store

import "errors"

type Store struct{}

func NewStore() {}

func NewChecked() error { return errors.New("store is closed") }

func NewPair() (int, string) { return 0, "" }

func NewOpened() (*Store, error) { return &Store{}, nil }

func (s *Store) NewSession() (*Store, error) { return s, nil }

func Build() (*Store, error) { return &Store{}, nil }
`,
	})
	withError, withoutError := countConstructors(load.LoadFixture(t, dir)[0])
	if withError != 1 || withoutError != 3 {
		t.Errorf("%d constructors with an error and %d without, want 1 and 3", withError, withoutError)
	}
}
