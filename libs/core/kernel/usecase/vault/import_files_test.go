package vault_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type writeGate struct {
	isClosing       bool
	begun, finished int
}

func (g *writeGate) BeginWrite() bool {
	g.begun++
	return !g.isClosing
}

func (g *writeGate) FinishWrite() { g.finished++ }

type taskList struct {
	added   []work.Task
	removed []string
}

func (l *taskList) AddTask(task work.Task) { l.added = append(l.added, task) }

func (l *taskList) RemoveTask(id string) { l.removed = append(l.removed, id) }

type changeFeed struct{ published []window.Change }

func (f *changeFeed) Publish(change window.Change) { f.published = append(f.published, change) }

type dropScene struct {
	importFiles vaults.ImportFiles
	gate        *writeGate
	tasks       *taskList
	changes     *changeFeed
}

func newDropScene(writers vaultport.FolderWriters, files vaults.ImportedFiles) dropScene {
	scene := dropScene{gate: &writeGate{}, tasks: &taskList{}, changes: &changeFeed{}}
	scene.importFiles = vaults.NewImportFiles(vaults.NewImport(writers, files), scene.gate, scene.tasks, scene.changes)
	return scene
}

func newWritableDropScene() dropScene {
	return newDropScene(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, aFolderOfTwo())
}

func TestDropAllocatesNamesForConflictingFiles(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	scene := newWritableDropScene()
	files := []string{"content://held/2", "content://held/2", "content://held/2"}
	got := scene.importFiles.ExecuteWithUniqueNames(t.Context(), v, "photos", files)
	want := []string{"photos/Cover.png", "photos/Cover-2.png", "photos/Cover-3.png"}
	if !slices.Equal(got, want) {
		t.Fatalf("imported %v, want %v", got, want)
	}
}

func TestADropShowsItsTaskWhileItRunsAndPublishesWhatArrivedInTheFolder(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	scene := newWritableDropScene()

	direct := scene.importFiles.Execute(t.Context(), v, "", []string{"content://held/2", "content://held/1"})

	added := scene.tasks.added
	if len(added) != 1 || added[0].ID != "import-files " || added[0].Title != "task.importFiles" || added[0].Error != "" {
		t.Errorf("the tasks added are %+v, want the import shown once", added)
	}
	if !slices.Equal(scene.tasks.removed, []string{"import-files "}) {
		t.Errorf("the tasks removed are %v, want the import taken away", scene.tasks.removed)
	}
	want := []string{"Cover.png", "scans"}
	if !slices.Equal(direct, want) {
		t.Errorf("the drop returned %v, want %v", direct, want)
	}
	if len(scene.changes.published) != 1 || !slices.Equal(scene.changes.published[0].Paths, want) {
		t.Errorf("the changes published are %+v, want one naming %v", scene.changes.published, want)
	}
	if scene.gate.begun != 1 || scene.gate.finished != 1 {
		t.Errorf("the gate saw %d writes begun and %d finished, want 1 and 1", scene.gate.begun, scene.gate.finished)
	}
}

func TestADropOfOneFilePublishesThatFile(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	scene := newWritableDropScene()

	scene.importFiles.Execute(t.Context(), v, "", []string{"content://held/3"})

	if len(scene.changes.published) != 1 || !slices.Equal(scene.changes.published[0].Paths, []string{"Kelvin.md"}) {
		t.Errorf("the changes published are %+v, want one naming Kelvin.md", scene.changes.published)
	}
}

func TestADropThatCannotStartDoesNothing(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	cases := map[string]struct {
		vault     domain.Vault
		paths     []string
		isClosing bool
		begun     int
	}{
		"no path":          {vault: v},
		"no vault":         {vault: domain.Vault{Path: t.TempDir()}, paths: []string{"content://held/3"}},
		"a closing window": {vault: v, paths: []string{"content://held/3"}, isClosing: true, begun: 1},
	}

	for name, c := range cases {
		scene := newWritableDropScene()
		scene.gate.isClosing = c.isClosing

		scene.importFiles.Execute(t.Context(), c.vault, "", c.paths)

		if len(scene.tasks.added) != 0 || len(scene.changes.published) != 0 {
			t.Errorf("%s: the drop added tasks %+v and published %+v", name, scene.tasks.added, scene.changes.published)
		}
		if scene.gate.begun != c.begun || scene.gate.finished != 0 {
			t.Errorf("%s: the gate saw %d writes begun and %d finished, want %d and 0", name, scene.gate.begun, scene.gate.finished, c.begun)
		}
	}
}

func TestAFailedDropShowsTheErrorOnItsTask(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	unwritten := errors.New("the vault cannot be written")
	scene := newDropScene(unwritable{err: unwritten}, aFolderOfTwo())

	scene.importFiles.Execute(t.Context(), v, "scans", []string{"content://held/3"})

	if len(scene.tasks.added) != 2 || scene.tasks.added[1].Error != "task.importFiles.failed" ||
		!errors.Is(scene.tasks.added[1].Cause, unwritten) || scene.tasks.added[1].ID != "import-files scans" {
		t.Errorf("the tasks added are %+v, want the task again with the reason", scene.tasks.added)
	}
	if len(scene.tasks.removed) != 0 || len(scene.changes.published) != 0 {
		t.Errorf("the failed drop removed %v and published %+v", scene.tasks.removed, scene.changes.published)
	}
	if scene.gate.finished != 1 {
		t.Errorf("the gate saw %d writes finished, want 1", scene.gate.finished)
	}
}

type unclosable struct{ io.Reader }

func (unclosable) Close() error { return errBadClose }

var errBadClose = errors.New("the file cannot be closed")

type unclosableFiles struct{ handedOver }

func (f unclosableFiles) Open(ctx context.Context, handle string) (io.ReadCloser, error) {
	file, err := f.handedOver.Open(ctx, handle)
	if err != nil {
		return nil, err
	}
	return unclosable{Reader: file}, nil
}

func TestADropWithAFileThatFailsShowsTheFailureOnItsTask(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	scene := newDropScene(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, unclosableFiles{aFolderOfTwo()})

	scene.importFiles.Execute(t.Context(), v, "", []string{"content://held/3"})

	if len(scene.tasks.added) != 2 || scene.tasks.added[1].Error == "" || scene.tasks.added[1].Params["names"] != "Kelvin.md" ||
		!errors.Is(scene.tasks.added[1].Cause, errBadClose) {
		t.Errorf("the tasks added are %+v, want the task again naming Kelvin.md", scene.tasks.added)
	}
	if len(scene.tasks.removed) != 0 {
		t.Errorf("the drop with a failure removed its task %v", scene.tasks.removed)
	}
}

func TestAFileThatCannotBeClosedIsReportedAsAFailure(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, unclosableFiles{aFolderOfTwo()})

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/3"})

	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || brought.Errors[0].Name != "Kelvin.md" || !errors.Is(brought.Errors[0].Why, errBadClose) {
		t.Errorf("the failures are %+v, want Kelvin.md failing to close", brought.Errors)
	}
}
