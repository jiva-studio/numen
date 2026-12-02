// Package adapterbuildsnousecase is the check `go/adapter-builds-no-use-case`, run on the tree with the planted violations that prove it.
package adapterbuildsnousecase

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

const useCases = `package run

type Tasks struct{}

func NewTasks() *Tasks { return &Tasks{} }

func WithTimeout(seconds int) (*Tasks, error) { return &Tasks{}, nil }

func (t *Tasks) WithName(name string) *Tasks { return t }

type Result struct{ Count int }

func Summarize(tasks *Tasks) Result { return Result{} }

type Factory struct{ NewFill func() *Tasks }
`

// The rule rejects an adapter that calls a `New...` or `With...` function, method or function-valued field whose
// result, alone or in a tuple, is a type of a use case package, and accepts the construction of a type the adapter
// declares, a result of a use case that is not built by such a name, the composition root and a test.
func TestAdapterBuildsNoUseCaseRule_RejectsAConstructionOfAUseCaseType(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/run/run.go": useCases,
		"adapter/window/window.go": `package window

import "fixture/usecase/run"

type Window struct{ tasks *run.Tasks }

func NewWindow(tasks *run.Tasks) *Window {
	if tasks == nil {
		tasks = run.NewTasks()
	}
	return &Window{tasks: tasks}
}

func Open() (*run.Tasks, error) { return run.WithTimeout(3) }

func Name(tasks *run.Tasks) *run.Tasks { return tasks.WithName("window") }

func Fill(factory run.Factory) *run.Tasks { return factory.NewFill() }
`,
		"adapter/window/window_test.go": `package window

import "fixture/usecase/run"

func build() *run.Tasks { return run.NewTasks() }
`,
		"adapter/index/db.go": `package index

import (
	"fixture/adapter/index/note"
	"fixture/usecase/run"
)

func Open(tasks *run.Tasks) (*note.Cache, *note.Repository, run.Result) {
	return note.NewCache(), note.NewRepository(), run.Summarize(tasks)
}
`,
		"adapter/index/note/note.go": `package note

type Cache struct{}

func NewCache() *Cache { return &Cache{} }

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }
`,
		"internal/adapter/files/files.go": `package files

import "fixture/usecase/run"

func Open() *run.Tasks { return run.NewTasks() }
`,
		"internal/adapterlib/hub/hub.go": `package hub

import "fixture/usecase/run"

func Open() *run.Tasks { return run.NewTasks() }
`,
		"container/container.go": `package container

import "fixture/usecase/run"

func New() *run.Tasks { return run.NewTasks() }
`,
	})
	found, read := getUseCaseConstructions(load.LoadFixture(t, dir), newCoreScope("fixture"))
	want := []string{
		"files.go NewTasks builds run.Tasks",
		"hub.go NewTasks builds run.Tasks",
		"window.go NewFill builds run.Tasks",
		"window.go NewTasks builds run.Tasks",
		"window.go WithName builds run.Tasks",
		"window.go WithTimeout builds run.Tasks",
	}
	if got := load.FormatFindings(found); !slices.Equal(got, want) || read != 5 {
		t.Errorf("the rule rejects %v after reading %d adapter packages, want %v after reading 5", got, read, want)
	}
}

// A plugin backend is checked in `wire` and `internal/adapter`; its `service` is the composition root and may build use cases.
func TestAdapterBuildsNoUseCaseRule_ReadsWireAndAdaptersOfAPluginNotItsService(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"plugins/sample/backend/usecase/run/run.go": useCases,
		"plugins/sample/backend/wire/wire.go": `package wire

import "fixture/plugins/sample/backend/usecase/run"

func Open() *run.Tasks { return run.NewTasks() }
`,
		"plugins/sample/backend/internal/adapter/files/files.go": `package files

import "fixture/plugins/sample/backend/usecase/run"

func Open() *run.Tasks { return run.NewTasks() }
`,
		"plugins/sample/backend/service/service.go": `package service

import "fixture/plugins/sample/backend/usecase/run"

func New() *run.Tasks { return run.NewTasks() }
`,
	})
	found, read := getUseCaseConstructions(load.LoadFixture(t, dir), newPluginScope("fixture/plugins/"))
	want := []string{"files.go NewTasks builds run.Tasks", "wire.go NewTasks builds run.Tasks"}
	if got := load.FormatFindings(found); !slices.Equal(got, want) || read != 2 {
		t.Errorf("the rule rejects %v after reading %d packages, want %v after reading 2", got, read, want)
	}
}

func TestNoAdapterBuildsAUseCase(t *testing.T) {
	if testing.Short() {
		t.Skip("loads and type-checks the modules of the workspace")
	}
	modules := []string{"libs/core/kernel"}
	for _, dir := range load.ListPluginModules(t) {
		modules = append(modules, "plugins/"+filepath.Base(dir))
	}
	checkNoAdapterBuildsAUseCase(t, load.LoadWorkspace(t, modules...))
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
