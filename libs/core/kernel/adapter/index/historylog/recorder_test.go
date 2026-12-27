package historylog_test

import (
	"strings"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	heatBefore = "# Heat\nHeat flows from the warmer body.\n"
	heatAfter  = "# Heat\nHeat flows from the warmer body to the colder one.\n"
	heatLater  = "# Heat\nHeat flows from the warmer body to the colder one, never back.\n"
	heatLast   = "# Heat\nHeat flows downhill in temperature.\n"
)

func TestAnEditorWriteRecordsTheContentBeforeAndAfter(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(t.Context(), t, "Heat.md", heatAfter)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 {
		t.Fatalf("%d entries for one write: %+v", len(entries), entries)
	}
	got := entries[0]
	if got.Kind != historydomain.KindWrite || got.Path != "Heat.md" {
		t.Errorf("the write was recorded as %q of %q", got.Kind, got.Path)
	}
	if got.HashBefore != domain.HashContent([]byte(heatBefore)) || got.HashAfter != domain.HashContent([]byte(heatAfter)) {
		t.Errorf("the write was recorded from %s to %s", got.HashBefore, got.HashAfter)
	}
	if got.Caller != "" || got.ChangeSet != "" {
		t.Errorf("a write of the person was recorded as %q in run %q", got.Caller, got.ChangeSet)
	}
	if !got.Time.Equal(f.clock.Now()) {
		t.Errorf("the write was recorded at %v, want %v", got.Time, f.clock.Now())
	}
	if before := f.readContent(t, got.HashBefore); before != heatBefore {
		t.Errorf("the content before reads %q", before)
	}
	if after := f.readContent(t, got.HashAfter); after != heatAfter {
		t.Errorf("the content after reads %q", after)
	}
}

func TestAPluginWriteRecordsThePluginAndTheRun(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)

	entries := f.changeSetEntries(t, heatRun)
	if len(entries) != 1 {
		t.Fatalf("%d entries in the run for one write: %+v", len(entries), entries)
	}
	if got := entries[0]; got.Caller != agentsPlugin || got.ChangeSet != heatRun || got.Path != "Heat.md" {
		t.Errorf("the write of the agent was recorded as %+v", got)
	}
	if got := f.readContent(t, entries[0].HashBefore); got != heatBefore {
		t.Errorf("the content before reads %q", got)
	}
}

func TestAWriteByAVaultProviderIsNotRecorded(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(asVaultProvider(t.Context()), t, "Heat.md", heatAfter)

	if entries := f.fileEntries(t, "Heat.md"); len(entries) != 0 {
		t.Errorf("a write by a plugin that declares vault.provider was recorded: %+v", entries)
	}
}

func TestAWriteByTheSamePluginWithoutTheDeclarationIsRecorded(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(vaultdomain.WithCaller(t.Context(), mirrorPlugin), t, "Heat.md", heatAfter)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 || entries[0].Caller != mirrorPlugin {
		t.Errorf("a write by a plugin that does not declare vault.provider was recorded as %+v", entries)
	}
}

func TestWhatAVaultProviderLeftIsTheBeforeOfTheNextWrite(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asVaultProvider(t.Context()), t, "Heat.md", heatAfter)

	f.write(t.Context(), t, "Heat.md", heatLater)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 {
		t.Fatalf("%d entries, want the write of the person only: %+v", len(entries), entries)
	}
	if got := f.readContent(t, entries[0].HashBefore); got != heatAfter {
		t.Errorf("the content before reads %q, want what the vault provider left", got)
	}
}

func TestAChangeByAnotherProgramIsNotRecordedAndIsTheBeforeOfTheNextWrite(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.writeOutside(t, "Heat.md", heatAfter)

	if entries := f.fileEntries(t, "Heat.md"); len(entries) != 0 {
		t.Fatalf("a change by another program was recorded: %+v", entries)
	}

	f.write(t.Context(), t, "Heat.md", heatLater)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 {
		t.Fatalf("%d entries, want the write of the person only: %+v", len(entries), entries)
	}
	if got := f.readContent(t, entries[0].HashBefore); got != heatAfter {
		t.Errorf("the content before reads %q, want what the other program left", got)
	}
}

func TestACreatedNoteIsRecordedWithNothingBefore(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.create(asAgent(t.Context(), heatRun), t, "Warm.md", "# Warm\n")

	entries := f.changeSetEntries(t, heatRun)
	if len(entries) != 1 {
		t.Fatalf("%d entries for one creation: %+v", len(entries), entries)
	}
	got := entries[0]
	if got.Kind != historydomain.KindCreate || got.Path != "Warm.md" || got.HashBefore != "" || got.HashAfter != domain.HashContent([]byte("# Warm\n")) {
		t.Errorf("the creation was recorded as %+v", got)
	}
}

func TestAMoveIsRecordedWithBothPaths(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.move(asAgent(t.Context(), heatRun), t, "Heat.md", "Physics/Heat.md")

	entries := f.changeSetEntries(t, heatRun)
	if len(entries) != 1 {
		t.Fatalf("%d entries for one move: %+v", len(entries), entries)
	}
	got, hash := entries[0], domain.HashContent([]byte(heatBefore))
	if got.Kind != historydomain.KindMove || got.PathBefore != "Heat.md" || got.Path != "Physics/Heat.md" || got.HashBefore != hash || got.HashAfter != hash {
		t.Errorf("the move was recorded as %+v", got)
	}
}

func TestAMoveIntoTheTrashIsRecordedAsARemoval(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.move(asAgent(t.Context(), heatRun), t, "Heat.md", ".trash/Heat.md")

	entries := f.changeSetEntries(t, heatRun)
	if len(entries) != 1 {
		t.Fatalf("%d entries for one removal: %+v", len(entries), entries)
	}
	if got := entries[0]; got.Kind != historydomain.KindRemove || got.PathBefore != "Heat.md" || got.Path != ".trash/Heat.md" {
		t.Errorf("the removal was recorded as %+v", got)
	}
}

func TestSavesOfThePersonWithinTenSecondsMerge(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(t.Context(), t, "Heat.md", heatAfter)
	f.clock.Advance(5 * time.Second)
	f.write(t.Context(), t, "Heat.md", heatLater)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 {
		t.Fatalf("two saves 5 s apart made %d entries: %+v", len(entries), entries)
	}
	if entries[0].HashBefore != domain.HashContent([]byte(heatBefore)) || entries[0].HashAfter != domain.HashContent([]byte(heatLater)) {
		t.Errorf("the merged entry goes from %s to %s, want from the first before to the last after", entries[0].HashBefore, entries[0].HashAfter)
	}

	f.clock.Advance(11 * time.Second)
	f.write(t.Context(), t, "Heat.md", heatLast)

	entries = f.fileEntries(t, "Heat.md")
	if len(entries) != 2 {
		t.Fatalf("a save 11 s after the last one made %d entries in all: %+v", len(entries), entries)
	}
	if entries[1].HashBefore != domain.HashContent([]byte(heatLater)) || entries[1].HashAfter != domain.HashContent([]byte(heatLast)) {
		t.Errorf("the second entry goes from %s to %s", entries[1].HashBefore, entries[1].HashAfter)
	}
}

func TestWritesOfAnAgentRunAreNeverMerged(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	ctx := asAgent(t.Context(), heatRun)

	f.write(ctx, t, "Heat.md", heatAfter)
	f.clock.Advance(time.Second)
	f.write(ctx, t, "Heat.md", heatLater)

	if entries := f.changeSetEntries(t, heatRun); len(entries) != 2 {
		t.Errorf("two writes of a run made %d entries: %+v", len(entries), entries)
	}
}

func TestASaveOfThePersonIsNotMergedIntoAnAgentWrite(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.clock.Advance(2 * time.Second)
	f.write(t.Context(), t, "Heat.md", heatLater)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 2 {
		t.Fatalf("an agent write and a save 2 s later made %d entries: %+v", len(entries), entries)
	}
	if run := f.changeSetEntries(t, heatRun); len(run) != 1 || run[0].HashAfter != domain.HashContent([]byte(heatAfter)) {
		t.Errorf("the entry of the run became %+v", run)
	}
}

func TestAWriteOfANotePastOneMegabyteIsRecordedWithoutItsContent(t *testing.T) {
	large := "# Heat\n" + strings.Repeat("Heat flows from the warmer body. ", 1<<15)
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})

	f.write(t.Context(), t, "Heat.md", large)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 || entries[0].HashAfter != domain.HashContent([]byte(large)) {
		t.Fatalf("the write of a large note was recorded as %+v", entries)
	}
	if f.isContentKept(t, entries[0].HashAfter) {
		t.Error("the content of a note past 1 MB is kept")
	}
	if got := f.readContent(t, entries[0].HashBefore); got != heatBefore {
		t.Errorf("the content before reads %q", got)
	}
}

func TestSavesOfThePersonMergeWithinTheWindowInForce(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.limits.Limits.MergeWindow = time.Minute

	f.write(t.Context(), t, "Heat.md", heatAfter)
	f.clock.Advance(30 * time.Second)
	f.write(t.Context(), t, "Heat.md", heatLater)

	if entries := f.fileEntries(t, "Heat.md"); len(entries) != 1 {
		t.Fatalf("two saves 30 s apart with a window of a minute made %d entries: %+v", len(entries), entries)
	}

	f.limits.Limits.MergeWindow = 5 * time.Second
	f.clock.Advance(10 * time.Second)
	f.write(t.Context(), t, "Heat.md", heatLast)

	if entries := f.fileEntries(t, "Heat.md"); len(entries) != 2 {
		t.Errorf("a save 10 s later with a window of 5 s made %d entries in all: %+v", len(entries), entries)
	}
}

func TestAWriteKeepsTheContentOfANoteWithinTheSizeInForce(t *testing.T) {
	large := "# Heat\n" + strings.Repeat("Heat flows from the warmer body. ", 1<<15)
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.limits.Limits.MaxContentSize = 2 << 20

	f.write(t.Context(), t, "Heat.md", large)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 1 || !f.isContentKept(t, entries[0].HashAfter) {
		t.Errorf("a note of about 1 MB is not kept with a limit of 2 MB: %+v", entries)
	}

	f.limits.Limits.MaxContentSize = 1 << 10
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Heat.md", "# Heat\n"+strings.Repeat("Heat flows from the warmer body. ", 64))

	entries = f.fileEntries(t, "Heat.md")
	if len(entries) != 2 || f.isContentKept(t, entries[1].HashAfter) {
		t.Errorf("a note past a limit of 1 KB is kept: %+v", entries)
	}
}
