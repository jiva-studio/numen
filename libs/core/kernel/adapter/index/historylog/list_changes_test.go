package historylog_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	coldNote   = "# Cold\nCold is the absence of heat.\n"
	steamNote  = "# Steam\nWater above its boiling point.\n"
	clipPlugin = "md.numen.importers.clip"
	otherVault = domain.VaultID("01JVAULTCHEMISTRY000000000")
)

func openChangesFixture(t *testing.T) historyFixture {
	t.Helper()
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore, "Lab/Cold.md": coldNote})
	f.write(t.Context(), t, "Heat.md", heatAfter)
	f.clock.Advance(time.Minute)
	f.write(asAgent(t.Context(), heatRun), t, "Lab/Cold.md", coldNote+"Below freezing.\n")
	f.clock.Advance(time.Minute)
	f.create(vaultdomain.WithCaller(t.Context(), clipPlugin), t, "Steam.md", steamNote)
	f.clock.Advance(time.Minute)
	f.move(t.Context(), t, "Heat.md", "Physics/Heat.md")
	return f
}

func (f historyFixture) listChanges(t *testing.T, q historydomain.Query) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListChanges(t.Context(), f.vault.ID, q)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func getPaths(entries []historydomain.Entry) []string {
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		paths = append(paths, e.Path)
	}
	return paths
}

func TestListChangesReturnsTheEntriesOfTheVaultNewestFirst(t *testing.T) {
	f := openChangesFixture(t)

	got := f.listChanges(t, historydomain.Query{})

	want := []string{"Physics/Heat.md", "Steam.md", "Lab/Cold.md", "Heat.md"}
	if !slices.Equal(getPaths(got), want) {
		t.Fatalf("listed %v, want %v", getPaths(got), want)
	}
	move := got[0]
	if move.Kind != historydomain.KindMove || move.PathBefore != "Heat.md" || move.ID <= got[1].ID {
		t.Errorf("the move was listed as %+v", move)
	}
	if agent := got[2]; agent.Caller != agentsPlugin || agent.ChangeSet != heatRun {
		t.Errorf("the write of the agent was listed as %+v", agent)
	}
}

func TestListChangesPagesOlderThanTheLastEntryShown(t *testing.T) {
	f := openChangesFixture(t)

	first := f.listChanges(t, historydomain.Query{Limit: 2})
	second := f.listChanges(t, historydomain.Query{Limit: 2, Before: first[len(first)-1].ID})

	if !slices.Equal(getPaths(first), []string{"Physics/Heat.md", "Steam.md"}) {
		t.Errorf("the first page holds %v", getPaths(first))
	}
	if !slices.Equal(getPaths(second), []string{"Lab/Cold.md", "Heat.md"}) {
		t.Errorf("the second page holds %v", getPaths(second))
	}
}

func TestListChangesKeepsTheEntriesWhosePathContainsTheSearchIgnoringCase(t *testing.T) {
	f := openChangesFixture(t)

	got := f.listChanges(t, historydomain.Query{Path: "heat"})

	if !slices.Equal(getPaths(got), []string{"Physics/Heat.md", "Heat.md"}) {
		t.Errorf("a search for heat listed %v", getPaths(got))
	}
}

func TestListChangesKeepsTheEntriesOfTheSource(t *testing.T) {
	f := openChangesFixture(t)
	cases := []struct {
		name  string
		query historydomain.Query
		want  []string
	}{
		{"the person", historydomain.Query{Source: historydomain.SourcePerson}, []string{"Physics/Heat.md", "Heat.md"}},
		{"agents", historydomain.Query{Source: historydomain.SourceAgent}, []string{"Lab/Cold.md"}},
		{"plugins", historydomain.Query{Source: historydomain.SourcePlugin}, []string{"Steam.md"}},
		{"one plugin", historydomain.Query{Source: historydomain.SourcePlugin, Caller: clipPlugin}, []string{"Steam.md"}},
		{"another plugin", historydomain.Query{Source: historydomain.SourcePlugin, Caller: agentsPlugin}, []string{}},
	}
	for _, c := range cases {
		if got := getPaths(f.listChanges(t, c.query)); !slices.Equal(got, c.want) {
			t.Errorf("the writes of %s listed %v, want %v", c.name, got, c.want)
		}
	}
}

func TestListChangesReturnsNothingOfAnotherVault(t *testing.T) {
	f := openChangesFixture(t)
	entries, err := f.db.Vaults().History().ListChanges(t.Context(), otherVault, historydomain.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("another vault listed %v", getPaths(entries))
	}
}

func TestFindEntryReturnsTheEntryOfTheVaultWithTheID(t *testing.T) {
	f := openChangesFixture(t)
	listed := f.listChanges(t, historydomain.Query{})

	got, err := f.db.Vaults().History().FindEntry(t.Context(), f.vault.ID, listed[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != listed[1] {
		t.Errorf("found %+v, want %+v", got, listed[1])
	}
	if _, err := f.db.Vaults().History().FindEntry(t.Context(), otherVault, listed[1].ID); !errors.Is(err, historydomain.ErrEntryNotFound) {
		t.Errorf("an entry of another vault answered %v, want ErrEntryNotFound", err)
	}
}

func TestHasChangeAfterCountsAWriteToThePathAndAMoveFromIt(t *testing.T) {
	f := openChangesFixture(t)
	listed := f.listChanges(t, historydomain.Query{})
	heatWrite, coldWrite := listed[3], listed[2]
	history := f.db.Vaults().History()

	cases := []struct {
		path  string
		after historydomain.Position
		want  bool
	}{
		{"Heat.md", heatWrite.GetPosition(), true},
		{"Lab/Cold.md", coldWrite.GetPosition(), false},
		{"Physics/Heat.md", listed[0].GetPosition(), false},
	}
	for _, c := range cases {
		got, err := history.HasChangeAfter(t.Context(), f.vault.ID, c.path, c.after)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("a change of %s after %d: %v, want %v", c.path, c.after.ID, got, c.want)
		}
	}
	if got, err := history.HasChangeAfter(t.Context(), otherVault, "Heat.md", heatWrite.GetPosition()); err != nil || got {
		t.Errorf("a change of Heat.md in another vault: %v, %v", got, err)
	}
}

func TestHasChangeAfterCountsAMoveOfAFolderAboveThePath(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Lab/Cold.md": coldNote, "Laboratory/Ice.md": coldNote})
	f.write(t.Context(), t, "Lab/Cold.md", coldNote+"Below freezing.\n")
	f.write(t.Context(), t, "Laboratory/Ice.md", coldNote+"Below freezing.\n")
	f.clock.Advance(time.Minute)
	f.move(t.Context(), t, "Lab", "Archive")
	cold, ice := f.fileEntries(t, "Lab/Cold.md"), f.fileEntries(t, "Laboratory/Ice.md")
	history := f.db.Vaults().History()

	if got, err := history.HasChangeAfter(t.Context(), f.vault.ID, "Lab/Cold.md", cold[0].GetPosition()); err != nil || !got {
		t.Errorf("a move of the folder Lab after the write of Lab/Cold.md: %v, %v", got, err)
	}
	if got, err := history.HasChangeAfter(t.Context(), f.vault.ID, "Laboratory/Ice.md", ice[0].GetPosition()); err != nil || got {
		t.Errorf("a move of the folder Lab counts for Laboratory/Ice.md: %v, %v", got, err)
	}
}

func TestListChangesCountsTheEntriesOfAnUndoAsThePersons(t *testing.T) {
	f := openChangesFixture(t)
	ctx := vaultdomain.WithRevertedChangeSet(vaultdomain.WithChangeSet(t.Context(), "01UNDO"), heatRun)
	f.write(ctx, t, "Lab/Cold.md", coldNote)

	person := f.listChanges(t, historydomain.Query{Source: historydomain.SourcePerson})
	agent := f.listChanges(t, historydomain.Query{Source: historydomain.SourceAgent})

	if !slices.Equal(getPaths(person), []string{"Lab/Cold.md", "Physics/Heat.md", "Heat.md"}) {
		t.Errorf("the source of the person listed %v", getPaths(person))
	}
	if !slices.Equal(getPaths(agent), []string{"Lab/Cold.md"}) || !agent[0].IsReverted {
		t.Errorf("the source of the agent listed %+v", agent)
	}
}
