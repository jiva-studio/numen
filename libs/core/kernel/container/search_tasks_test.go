package container_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// taskList is the list of background tasks of a window.
type taskList struct {
	mu    sync.Mutex
	tasks []work.Task
}

func (l *taskList) AddTask(task work.Task) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tasks = slices.DeleteFunc(l.tasks, func(one work.Task) bool { return one.ID == task.ID })
	l.tasks = append(l.tasks, task)
}

func (l *taskList) RemoveTask(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tasks = slices.DeleteFunc(l.tasks, func(one work.Task) bool { return one.ID == id })
}

func (l *taskList) getTitles() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	titles := make([]string, len(l.tasks))
	for i, one := range l.tasks {
		titles[i] = one.Title
	}
	return titles
}

// orchard is a model of eight dimensions that embeds a query with the function of the test.
type orchard struct {
	embedQuery func(ctx context.Context) ([][]float32, error)
}

func (orchard) Describe() searchsource.Description {
	return searchsource.Description{Name: "orchard-small", Width: 8, SourceRecipe: "mean"}
}

func (m orchard) Embed(ctx context.Context, _ []string) ([][]float32, error) { return m.embedQuery(ctx) }

// newOrchardSource is a search source that embeds a query with the function and finds no chunk near it.
func newOrchardSource(embedQuery func(ctx context.Context) ([][]float32, error)) *sourcefake.Source {
	return sourcefake.Wrap(orchard{embedQuery: embedQuery}).UseNearest(
		func(context.Context, domain.VaultID, sourcedomain.NearestQuery) ([]searchsource.Match, error) { return nil, nil },
	)
}

func searchFromPlugin(t *testing.T, source *sourcefake.Source) []string {
	t.Helper()
	cfg, vault := makeScannedVault(t)
	tasks := &taskList{}
	searching := container.PluginSearch(cfg, read(t, cfg), source, editor.SearchTasks{Tasks: tasks})
	found, err := searching.SearchText(t.Context(), vault, plugin.SearchResultQuery{Query: "disorder"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Path != "Entropy.md" {
		t.Fatalf("the words answered with %+v", found)
	}
	return tasks.getTitles()
}

// A search source that misses the timeout of one search, as one busy indexing a large vault does, leaves the
// answer to the words and adds no task.
func TestASearchSourceSlowerThanTheSearchAddsNoTask(t *testing.T) {
	slow := newOrchardSource(func(ctx context.Context) ([][]float32, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if titles := searchFromPlugin(t, slow); len(titles) != 0 {
		t.Fatalf("a search the source was too slow for added the tasks %q", titles)
	}
}

// A search source that fails leaves the search to the words, and the task list says so.
func TestAFailingSearchSourceIsASearchByWordsOnly(t *testing.T) {
	failing := newOrchardSource(func(context.Context) ([][]float32, error) {
		return nil, errors.New("dial tcp: network is unreachable")
	})
	if titles := searchFromPlugin(t, failing); !slices.Equal(titles, []string{"Search by words only"}) {
		t.Fatalf("a failing source added the tasks %q, want only the search by words", titles)
	}
}

// A similarity floor stored in an index that cannot be read is the task "Read search floor".
func TestAFloorThatCannotBeReadIsReported(t *testing.T) {
	cfg, vault := makeScannedVault(t)
	db := read(t, cfg)
	raw, err := sql.Open("sqlite", db.File)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, raw)
	if _, err := raw.ExecContext(t.Context(), `DROP TABLE search_floors`); err != nil {
		t.Fatal(err)
	}
	source := newOrchardSource(func(context.Context) ([][]float32, error) { return nil, nil })
	tasks := &taskList{}
	searching := container.PluginSearch(cfg, db, source, editor.SearchTasks{Tasks: tasks})

	if _, err := searching.GetSearchFloor(t.Context(), vault, source.Describe().Recipe()); err != nil {
		t.Fatal(err)
	}
	if titles := tasks.getTitles(); !slices.Equal(titles, []string{"Read search floor"}) {
		t.Fatalf("an unreadable floor added the tasks %q", titles)
	}
}
