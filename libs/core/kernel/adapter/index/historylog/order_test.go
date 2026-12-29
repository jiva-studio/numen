package historylog_test

import (
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// openBackdatedFixture records Heat.md, then Steam.md with the clock an hour back, so the order by row is not the
// order by time.
func openBackdatedFixture(t *testing.T) historyFixture {
	t.Helper()
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(t.Context(), t, "Heat.md", heatBefore+"Heat flows.\n")
	f.clock.Advance(-time.Hour)
	f.create(t.Context(), t, "Steam.md", steamNote)
	return f
}

func TestListChangesOrdersByTimeAndThenByRow(t *testing.T) {
	f := openBackdatedFixture(t)
	f.create(t.Context(), t, "Ice.md", coldNote)

	got := getPaths(f.listChanges(t, historydomain.Query{}))

	if want := []string{"Heat.md", "Ice.md", "Steam.md"}; !slices.Equal(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
}

func TestListChangesPagesByTime(t *testing.T) {
	f := openBackdatedFixture(t)

	first := f.listChanges(t, historydomain.Query{Limit: 1})
	second := f.listChanges(t, historydomain.Query{Limit: 1, Before: first[0].ID})

	if !slices.Equal(getPaths(first), []string{"Heat.md"}) || !slices.Equal(getPaths(second), []string{"Steam.md"}) {
		t.Errorf("the pages hold %v and %v", getPaths(first), getPaths(second))
	}
}

func TestHasChangeAfterIgnoresARowRecordedWithAnEarlierTime(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(t.Context(), t, "Heat.md", heatBefore+"Heat flows.\n")
	f.clock.Advance(-time.Hour)
	f.write(t.Context(), t, "Heat.md", heatBefore+"Heat rises.\n")
	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 2 || entries[0].ID < entries[1].ID {
		t.Fatalf("the entries of Heat.md are %+v, want the earlier time first", entries)
	}
	history := f.db.Vaults().History()

	for i, want := range []bool{true, false} {
		got, err := history.HasChangeAfter(t.Context(), f.vault.ID, "Heat.md", entries[i].GetPosition())
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("a change after entry %d: %v, want %v", i, got, want)
		}
	}
}

func TestAnUndoRecordedWithAnEarlierTimeDoesNotMarkTheChangeSet(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatBefore+"Heat flows.\n")
	f.clock.Advance(-time.Hour)
	ctx := vaultdomain.WithRevertedChangeSet(vaultdomain.WithChangeSet(t.Context(), "01UNDO"), heatRun)
	f.write(ctx, t, "Heat.md", heatBefore)

	if entries := f.changeSetEntries(t, heatRun); len(entries) != 1 || entries[0].IsReverted {
		t.Errorf("the change set is listed as %+v", entries)
	}
}

func TestReferencedHashesAreOrderedByTheTimeOfTheLastReference(t *testing.T) {
	f := openBackdatedFixture(t)

	got, err := f.db.Vaults().History().ListReferencedHashes(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	heat, steam := f.fileEntries(t, "Heat.md")[0], f.fileEntries(t, "Steam.md")[0]
	if want := []string{steam.HashAfter, heat.HashBefore, heat.HashAfter}; !slices.Equal(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
}
