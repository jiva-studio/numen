package history_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

const (
	agentsPlugin = "md.numen.agents.tools.vault"
	heatRun      = "01JRUNHEAT0000000000000000"
	mergeWindow  = 10 * time.Second
	maxNoteSize  = 1 << 20
)

// byVaultProvider is a write of a plugin whose manifest declares the capability vault.provider: it copies the
// writes of other devices into the vault. byOtherAuthor is a write of the person or of any other plugin.
const (
	byVaultProvider = true
	byOtherAuthor   = false
)

func getNoon() time.Time { return time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC) }

func getSave(path string, at time.Time) history.Entry {
	return history.Entry{Kind: history.KindWrite, Path: path, HashBefore: "a", HashAfter: "b", Time: at}
}

func getAgentWrite(path string, at time.Time) history.Entry {
	entry := getSave(path, at)
	entry.Caller, entry.ChangeSet = agentsPlugin, heatRun
	return entry
}

func TestAWriteOfThePersonOrAnotherPluginIsRecorded(t *testing.T) {
	for _, path := range []string{"Heat.md", "Physics/Heat.md"} {
		if !history.IsRecorded(byOtherAuthor, path) {
			t.Errorf("a write of %s by the person or an agent is not recorded", path)
		}
	}
}

func TestAWriteOfAVaultProviderIsNotRecorded(t *testing.T) {
	for _, path := range []string{"Heat.md", "Physics/Heat.md"} {
		if history.IsRecorded(byVaultProvider, path) {
			t.Errorf("a write of %s by a plugin that declares vault.provider is recorded", path)
		}
	}
}

func TestAWriteInsideTheServiceFolderIsNotRecorded(t *testing.T) {
	for _, path := range []string{".numen/workspace.json", ".numen/plugins/md.numen.agents.tools.vault/state.json"} {
		if history.IsRecorded(byOtherAuthor, path) {
			t.Errorf("a write of %s is recorded", path)
		}
	}
}

func TestSavesOfThePersonWithinTenSecondsMerge(t *testing.T) {
	last := getSave("Heat.md", getNoon())

	for _, after := range []time.Duration{time.Second, 5 * time.Second, 10 * time.Second} {
		if !history.CanMerge(last, getSave("Heat.md", getNoon().Add(after)), mergeWindow) {
			t.Errorf("a save %v after the last one does not merge", after)
		}
	}
}

func TestASaveOfThePersonElevenSecondsLaterDoesNotMerge(t *testing.T) {
	if history.CanMerge(getSave("Heat.md", getNoon()), getSave("Heat.md", getNoon().Add(11*time.Second)), mergeWindow) {
		t.Error("a save 11 s after the last one merges")
	}
}

func TestASaveBackToTheStateBeforeTheLastDoesNotMerge(t *testing.T) {
	back := getSave("Heat.md", getNoon().Add(2*time.Second))
	back.HashBefore, back.HashAfter = "b", "a"

	if history.CanMerge(getSave("Heat.md", getNoon()), back, mergeWindow) {
		t.Error("a save back to the content before the last save merges into it")
	}
}

func TestASaveMergesWithinTheWindowGiven(t *testing.T) {
	last := getSave("Heat.md", getNoon())
	next := getSave("Heat.md", getNoon().Add(30*time.Second))

	if !history.CanMerge(last, next, time.Minute) {
		t.Error("a save 30 s after the last one does not merge within a window of a minute")
	}
	if history.CanMerge(last, next, mergeWindow) {
		t.Error("a save 30 s after the last one merges within a window of 10 s")
	}
}

func TestASaveEarlierThanTheLastDoesNotMerge(t *testing.T) {
	if history.CanMerge(getSave("Heat.md", getNoon()), getSave("Heat.md", getNoon().Add(-time.Second)), mergeWindow) {
		t.Error("a save earlier than the last one merges into it")
	}
}

func TestSavesOfTwoNotesDoNotMerge(t *testing.T) {
	if history.CanMerge(getSave("Heat.md", getNoon()), getSave("Cold.md", getNoon().Add(time.Second)), mergeWindow) {
		t.Error("saves of two notes merge")
	}
}

func TestWritesOfAnAgentNeverMerge(t *testing.T) {
	if history.CanMerge(getAgentWrite("Heat.md", getNoon()), getAgentWrite("Heat.md", getNoon().Add(time.Second)), mergeWindow) {
		t.Error("two writes of an agent run merge")
	}
}

func TestASaveOfThePersonDoesNotMergeIntoAnAgentWrite(t *testing.T) {
	if history.CanMerge(getAgentWrite("Heat.md", getNoon()), getSave("Heat.md", getNoon().Add(2*time.Second)), mergeWindow) {
		t.Error("a save of the person merges into a write of an agent")
	}
}

func TestAnAgentWriteDoesNotMergeIntoASaveOfThePerson(t *testing.T) {
	if history.CanMerge(getSave("Heat.md", getNoon()), getAgentWrite("Heat.md", getNoon().Add(2*time.Second)), mergeWindow) {
		t.Error("a write of an agent merges into a save of the person")
	}
}

func TestAMoveDoesNotMergeIntoASave(t *testing.T) {
	move := history.Entry{Kind: history.KindMove, PathBefore: "Heat.md", Path: "Physics/Heat.md", Time: getNoon().Add(time.Second)}

	if history.CanMerge(getSave("Heat.md", getNoon()), move, mergeWindow) {
		t.Error("a move merges into a save")
	}
}

func TestTheContentOfANoteUpToOneMegabyteIsStored(t *testing.T) {
	for _, size := range []int64{0, 3000, 1 << 20} {
		if !history.IsContentKept("Heat.md", size, maxNoteSize) {
			t.Errorf("the content of a note of %d bytes is not kept", size)
		}
	}
}

func TestTheContentOfANotePastOneMegabyteIsNotStored(t *testing.T) {
	if history.IsContentKept("Heat.md", 1<<20+1, maxNoteSize) {
		t.Error("the content of a note past 1 MB is kept")
	}
}

func TestTheContentOfANoteIsStoredUpToTheMaxSizeGiven(t *testing.T) {
	if !history.IsContentKept("Heat.md", 3<<20, 4<<20) {
		t.Error("a note of 3 MB is not kept with a limit of 4 MB")
	}
	if history.IsContentKept("Heat.md", 3000, 2000) {
		t.Error("a note of 3000 bytes is kept with a limit of 2000 bytes")
	}
}

func TestTheContentOfAFileThatIsNotTextIsNotStored(t *testing.T) {
	for _, path := range []string{"Lectures/Heat.pdf", "Images/Kettle.png", "Recordings/Lecture.m4a"} {
		if history.IsContentKept(path, 3000, maxNoteSize) {
			t.Errorf("the content of %s is kept", path)
		}
	}
}

func TestQueryLimitIsWithinOneAndTheMaximum(t *testing.T) {
	cases := map[int]int{0: history.MaxPageSize, -3: history.MaxPageSize, 1: 1, 50: 50, history.MaxPageSize + 1: history.MaxPageSize}
	for limit, want := range cases {
		if got := (history.Query{Limit: limit}).GetLimit(); got != want {
			t.Errorf("a query with limit %d holds %d entries, want %d", limit, got, want)
		}
	}
}

func TestARevertThatIsNotRevertedMarksTheChangeSet(t *testing.T) {
	at := func(minute int, id history.EntryID) history.Position {
		return history.Position{Time: getNoon().Add(time.Duration(minute) * time.Minute), ID: id}
	}
	undo := history.Revert{ChangeSet: "undo", Reverts: "run", Last: at(2, 2)}
	redo := history.Revert{ChangeSet: "redo", Reverts: "undo", Last: at(3, 3)}
	again := history.Revert{ChangeSet: "again", Reverts: "redo", Last: at(4, 4)}
	cases := []struct {
		name    string
		reverts []history.Revert
		want    bool
	}{
		{"nothing reverts it", nil, false},
		{"undone", []history.Revert{undo}, true},
		{"the undo is undone", []history.Revert{undo, redo}, false},
		{"the undo of the undo is undone", []history.Revert{undo, redo, again}, true},
		{"undone once more", []history.Revert{undo, redo, {ChangeSet: "second", Reverts: "run", Last: at(5, 5)}}, true},
		{"written after the undo", []history.Revert{{ChangeSet: "undo", Reverts: "run", Last: at(0, 2)}}, false},
		{"undone at the same instant", []history.Revert{{ChangeSet: "undo", Reverts: "run", Last: at(1, 2)}}, true},
		{"undone later in a lower row", []history.Revert{{ChangeSet: "undo", Reverts: "run", Last: at(2, 0)}}, true},
	}
	for _, c := range cases {
		entries := []history.Entry{{ID: 1, Time: getNoon().Add(time.Minute), ChangeSet: "run"}}

		history.MarkReverted(entries, c.reverts)

		if entries[0].IsReverted != c.want {
			t.Errorf("%s: reverted is %v, want %v", c.name, entries[0].IsReverted, c.want)
		}
	}
}
