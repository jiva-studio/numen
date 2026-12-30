package history_test

import (
	"context"
	"testing"
	"time"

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

type contentRemoval struct {
	*historyobjects.Objects
	beforeRemove func()
}

func (r contentRemoval) RemoveContent(ctx context.Context, hash string) error {
	r.beforeRemove()
	return r.Objects.RemoveContent(ctx, hash)
}

func TestSaveDuringHistoryCleanupKeepsContent(t *testing.T) {
	for _, cleanup := range []string{"delete", "trim"} {
		t.Run(cleanup, func(t *testing.T) {
			f := openHistoryFixture(t, nil)
			const text = "Water at noon.\n"
			f.write(t.Context(), t, "First.md", text)
			f.clock.Set(testsupport.GetMachine().Now().Add(2 * time.Hour))
			second := f
			second.vault = vaulttest.NewVault(t, nil)
			second.objects = historyobjects.New(f.historyDir)
			second.writers.History = historylog.NewRecorder(f.db.Vaults().History(), second.objects, f.clock,
				testsupport.GetMachineEntropy(), testsupport.NewHistoryLimits())
			removal := contentRemoval{Objects: f.objects, beforeRemove: func() {
				second.write(t.Context(), t, "Second.md", text)
			}}
			switch cleanup {
			case "delete":
				deletes := textversion.NewHistoryData(textversion.HistoryDataDeps{
					Files: derivedfile.DataFiles{}, Entries: f.db.Vaults().HistoryFiles(), References: f.db.Vaults().History(),
					Contents: removal, Timer: f.clock, Report: func(domain.VaultID) {},
				})
				if err := deletes.RemoveData(t.Context(), f.vault); err != nil {
					t.Fatal(err)
				}
			case "trim":
				trim := f.newTrim(removal, historydomain.Limits{Age: time.Hour, Size: unlimited})
				if err := trim.Execute(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			entries := second.fileEntries(t, "Second.md")
			if len(entries) != 1 || entries[0].HashAfter != domain.HashContent([]byte(text)) {
				t.Fatalf("entries of the second vault: %+v", entries)
			}
			if !second.isContentKept(t, entries[0].HashAfter) {
				t.Error("the save names a text that is gone")
			}
		})
	}
}
