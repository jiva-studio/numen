package history_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type contentRace struct {
	*testsupport.ManualClock
	waiting chan struct{}
	release chan struct{}
	result  chan error
}

func newContentRace(clock *testsupport.ManualClock) *contentRace {
	return &contentRace{
		ManualClock: clock, waiting: make(chan struct{}), release: make(chan struct{}), result: make(chan error, 1),
	}
}

// Wait reports contention and lets the second operation retry once the first has returned.
func (r *contentRace) Wait(ctx context.Context, _ time.Duration) error {
	close(r.waiting)
	select {
	case <-r.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *contentRace) interrupt(ctx context.Context, second func() error) error {
	go func() { r.result <- second() }()
	select {
	case <-r.waiting:
		return nil
	case err := <-r.result:
		return errors.Join(errors.New("second operation finished before the first released the claim"), err)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *contentRace) finish(t *testing.T, err error) {
	t.Helper()
	close(r.release)
	select {
	case <-r.waiting:
		if secondErr := <-r.result; secondErr != nil {
			t.Fatal(secondErr)
		}
	default:
		if err == nil {
			t.Fatal("the second operation did not contend for the claim")
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

type contentRemoval struct {
	*historyobjects.Objects
	beforeRemove func(context.Context) error
}

func (r contentRemoval) RemoveContent(ctx context.Context, hash string) error {
	if r.beforeRemove != nil {
		if err := r.beforeRemove(ctx); err != nil {
			return err
		}
	}
	return r.Objects.RemoveContent(ctx, hash)
}

type contentWrite struct {
	*historyobjects.Objects
	afterPut func(context.Context) error
}

func (w contentWrite) PutContent(ctx context.Context, content []byte) (string, error) {
	hash, err := w.Objects.PutContent(ctx, content)
	if err != nil {
		return "", err
	}
	if w.afterPut == nil {
		return hash, nil
	}
	return hash, w.afterPut(ctx)
}

func (f historyFixture) deleteHistory(ctx context.Context, contents textversion.HistoryContents) error {
	deletes := textversion.NewHistoryData(textversion.HistoryDataDeps{
		Files: derivedfile.DataFiles{}, Entries: f.db.Vaults().HistoryFiles(), References: f.db.Vaults().History(),
		Contents: contents, Timer: f.clock, Report: func(domain.VaultID) {},
	})
	return deletes.RemoveData(ctx, f.vault)
}

func (f historyFixture) trimHistory(ctx context.Context, contents history.ContentStore) error {
	return f.newTrim(contents, historydomain.Limits{Age: time.Hour, Size: unlimited}).Execute(ctx)
}

func (f historyFixture) recordHistory(ctx context.Context, contents historylog.Contents, text string) error {
	recorder := historylog.NewRecorder(f.db.Vaults().History(), contents, f.clock,
		testsupport.GetMachineEntropy(), testsupport.NewHistoryLimits())
	return recorder.Record(ctx, historydomain.Change{
		Vault: f.vault.ID, Kind: historydomain.KindCreate, Path: "Second.md",
		After: historydomain.Version{Content: []byte(text), Hash: domain.HashContent([]byte(text)), HasContent: true},
	})
}

func (f historyFixture) importHistory(ctx context.Context, contents history.ContentKeeper) error {
	states, files := f.db.Vaults().HistoryFiles(), derivedfile.DataFiles{}
	read := history.NewReadFiles(history.ReadFilesDeps{
		Lock: history.NewFilesLock(files), Files: files, Format: historyfile.Codec{}, States: states, Entries: states,
		Contents: contents, Clock: f.clock, Limits: testsupport.NewHistoryLimits(),
	})
	return read.Execute(ctx, f.vault, func(error) {})
}

func TestSaveDuringHistoryCleanupKeepsContent(t *testing.T) {
	for _, cleanup := range []string{"delete", "trim"} {
		for _, write := range []string{"record", "import"} {
			for _, first := range []string{"cleanup", "save"} {
				t.Run(cleanup+"/"+write+"/"+first, func(t *testing.T) {
					testHistoryCleanup(t, cleanup, write, first)
				})
			}
		}
	}
}

func testHistoryCleanup(t *testing.T, cleanup, write, first string) {
	t.Helper()
	ctx := t.Context()
	const text = "Water at noon.\n"
	f := openHistoryFixture(t, nil)
	f.write(ctx, t, "First.md", text)
	f.clock.Set(testsupport.GetMachine().Now().Add(2 * time.Hour))
	race := newContentRace(f.clock)
	second := f
	second.vault = vaulttest.NewVault(t, nil)
	second.objects = historyobjects.New(f.historyDir, f.clock)
	var err error
	second.db, err = index.Open(ctx, f.indexPath, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, second.db)
	if write == "import" {
		phone := openDevice(t)
		phone.clock.Set(f.clock.Now())
		phone.write(ctx, t, "Second.md", text)
		phone.flush(t)
		phone.sendTo(t, device{historyFixture: second})
	}
	save := func(contents contentWrite) error {
		if write == "import" {
			return second.importHistory(ctx, contents)
		}
		return second.recordHistory(ctx, contents, text)
	}
	remove := func(contents contentRemoval) error {
		if cleanup == "delete" {
			return f.deleteHistory(ctx, contents)
		}
		return f.trimHistory(ctx, contents)
	}
	if first == "cleanup" {
		objects := historyobjects.New(f.historyDir, race)
		race.finish(t, remove(contentRemoval{Objects: f.objects, beforeRemove: func(ctx context.Context) error {
			return race.interrupt(ctx, func() error { return save(contentWrite{Objects: objects}) })
		}}))
	} else {
		objects := historyobjects.New(f.historyDir, race)
		race.finish(t, save(contentWrite{Objects: second.objects, afterPut: func(ctx context.Context) error {
			return race.interrupt(ctx, func() error { return remove(contentRemoval{Objects: objects}) })
		}}))
	}
	entries := second.fileEntries(t, "Second.md")
	if len(entries) != 1 || entries[0].HashAfter != domain.HashContent([]byte(text)) {
		t.Fatalf("entries of the second vault: %+v", entries)
	}
	if !second.isContentKept(t, entries[0].HashAfter) {
		t.Error("the save names a text that is gone")
	}
}
