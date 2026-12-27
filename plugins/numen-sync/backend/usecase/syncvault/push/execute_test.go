package push

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func (f *fixture) push(t *testing.T) (ports.PushResult, error) {
	t.Helper()
	return f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID, Shares: nil, Conflicts: nil})
}

func TestExecute_DoesNotReadTheKeysAgainWhenThePushFails(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}
	full := errors.New("the disk is full")
	f.state.WriteRecsErr = full

	if _, err := f.push(t); !errors.Is(err, full) {
		t.Fatalf("Execute err = %v, want %v", err, full)
	}
	if f.shares.Calls != 0 {
		t.Errorf("shares read %d times, want none", f.shares.Calls)
	}
}

func TestExecute_ReportsARetryOfASinglePush(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Plan.md", Size: 4}}
	f.addSmallFile("Plan.md", []byte("plan"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "Plan.md", Status: transfer.PathTaken}}

	result, err := f.push(t)

	if err != nil || !result.IsRetry || !result.IsSent || result.IsAccepted {
		t.Errorf("Execute = (%+v, %v), want a sent and refused push to retry", result, err)
	}
}

func TestExecute_ReportsTheCommittedFileAccepted(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Plan.md", Size: 4}}
	f.addSmallFile("Plan.md", []byte("plan"))
	f.commit.Answer = commitAll

	result, err := f.push(t)

	if err != nil || !result.IsAccepted || result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want an accepted push without a retry", result, err)
	}
	if f.state.UpdateCalls != 0 {
		t.Errorf("link updated %d times with no failure to keep, want none", f.state.UpdateCalls)
	}
}

func TestExecute_KeepsTheRetryOfTheFirstPush(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}, {Path: "Shared/List.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.addSmallFile("Shared/List.md", []byte("list"))
	f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}, {Path: "Shared/List.md", Status: transfer.PathTaken}}, nil
		}
		return commitAll(call, in)
	}

	if result, err := f.push(t); err != nil || !result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want a retry", result, err)
	}
}

func TestExecute_ReportsNoRetryWhenTheSecondPushIsAccepted(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}, nil
		}
		return commitAll(call, in)
	}

	result, err := f.push(t)

	if err != nil || result.IsRetry || !result.IsAccepted || f.shares.Calls != 1 {
		t.Errorf("Execute = (%+v, %v), shares read %d times, want one read and an accepted push", result, err, f.shares.Calls)
	}
}

func TestExecute_ReportsTheSecondPushSentWhenItFindsNothing(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.commit.Answer = func(int, ports.CommitInput) ([]ports.CommitOutcome, error) {
		f.scan.Changes = nil
		return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}, nil
	}

	result, err := f.push(t)

	if err != nil || !result.IsSent {
		t.Errorf("Execute = (%+v, %v), want the pass sent", result, err)
	}
}

func TestExecute_ReturnsTheErrorOfTheSecondPush(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	failed := errors.New("the server is unavailable")
	f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}, nil
		}
		return nil, failed
	}

	if _, err := f.push(t); !errors.Is(err, failed) {
		t.Errorf("Execute err = %v, want %v", err, failed)
	}
}

func TestExecute_ReportsNoRetryWhenTheChangesCannotBeRead(t *testing.T) {
	f := newFixture(t)
	f.state.ReadRecsErr = errors.New("the records cannot be read")

	if result, err := f.push(t); err == nil || result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want an error and no retry", result, err)
	}
}

func TestExecute_StopsWhenTheKeyOfTheVaultCannotBeOpened(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Plan.md", Size: 4}}
	f.addSmallFile("Plan.md", []byte("plan"))
	locked := errors.New("the keychain is locked")
	f.crypto.OpenErr = locked

	if result, err := f.push(t); !errors.Is(err, locked) || result.IsRetry {
		t.Fatalf("Execute = (retry %v, %v), want (false, %v)", result.IsRetry, err, locked)
	}
	if len(f.commit.Inputs) != 0 {
		t.Errorf("commits = %d, want none", len(f.commit.Inputs))
	}
}

func TestExecute_KeepsTheRetryOfTheMoves(t *testing.T) {
	f := newFixture(t)
	f.detect.Scan.Moves = []transfer.Move{{Record: transfer.FileRecord{FileID: []byte{1}, Path: "Old.md"}, To: "New.md"}}
	f.move.Outcomes = []ports.CommitOutcome{{Path: "New.md", Status: transfer.PathTaken}}

	if result, err := f.push(t); err != nil || !result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want a retry", result, err)
	}
}

func TestExecute_GuardsEveryRemoval(t *testing.T) {
	f := newFixture(t)
	f.detect.Scan.Removals = []transfer.FileRecord{
		{FileID: []byte{1}, Path: "Plan.md", BaseHash: "plan"},
		{FileID: []byte{2}, Path: "List.md", BaseHash: "list"},
	}
	f.guard.Verdict = transfer.Pause

	if _, err := f.push(t); err != nil {
		t.Fatal(err)
	}

	want := []transfer.Removal{{FileID: []byte{1}, Path: "Plan.md", BaseHash: "plan"}, {FileID: []byte{2}, Path: "List.md", BaseHash: "list"}}
	got := f.guard.Inputs[0].Candidates
	if len(got) != len(want) {
		t.Fatalf("candidates = %+v, want %+v", got, want)
	}
	for i := range want {
		if !bytes.Equal(got[i].FileID, want[i].FileID) || got[i].Path != want[i].Path || got[i].BaseHash != want[i].BaseHash || got[i].RevID != nil {
			t.Errorf("candidate %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestOpenVault_ReturnsTheErrorOfTheLink(t *testing.T) {
	f := newFixture(t)
	errLink := errors.New("the link is missing")
	f.state.ReadLinkErr = errLink

	if _, err := f.openVault(t); !errors.Is(err, errLink) {
		t.Errorf("openVault err = %v, want %v", err, errLink)
	}
}

func TestSendMoves_KeepsTheRecords(t *testing.T) {
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}}

	t.Run("no move", func(t *testing.T) {
		f := newFixture(t)
		got, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, records, nil)
		if err != nil || isRetry || len(got) != 1 || len(f.move.Inputs) != 0 {
			t.Errorf("sendMoves = (%+v, %v, %v) with %d calls, want the record of Plan.md and no call", got, isRetry, err, len(f.move.Inputs))
		}
	})

	t.Run("the moves fail", func(t *testing.T) {
		f := newFixture(t)
		failed := errors.New("the server is unavailable")
		f.move.Err = failed
		got, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, records, []transfer.Move{{Record: records[0], To: "Plans.md"}})
		if !errors.Is(err, failed) || isRetry || len(got) != 1 {
			t.Errorf("sendMoves = (%+v, %v, %v), want the record of Plan.md, no retry and %v", got, isRetry, err, failed)
		}
	})
}

func TestSendMoves_LearnsTheStaleKeyWithoutARetry(t *testing.T) {
	f := newFixture(t)
	f.move.Outcomes = []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}

	_, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, nil, []transfer.Move{{To: "Shared/Plan.md"}})

	if err != nil || isRetry || !f.p.isStaleEpoch {
		t.Errorf("sendMoves = (retry %v, %v), stale %v, want no retry and the stale key", isRetry, err, f.p.isStaleEpoch)
	}
}

func TestSendRemovals_KeepsTheRecords(t *testing.T) {
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}}

	t.Run("no removal", func(t *testing.T) {
		f := newFixture(t)
		got, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, records, nil)
		if err != nil || isRetry || len(got) != 1 || len(f.remove.Inputs) != 0 {
			t.Errorf("sendRemovals = (%+v, %v, %v) with %d calls, want the record of Plan.md and no call", got, isRetry, err, len(f.remove.Inputs))
		}
	})

	t.Run("the removals fail", func(t *testing.T) {
		f := newFixture(t)
		failed := errors.New("the server is unavailable")
		f.remove.Err = failed
		got, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, records, records)
		if !errors.Is(err, failed) || isRetry || len(got) != 1 {
			t.Errorf("sendRemovals = (%+v, %v, %v), want the record of Plan.md, no retry and %v", got, isRetry, err, failed)
		}
	})
}

func TestSendRemovals_LearnsTheStaleKey(t *testing.T) {
	f := newFixture(t)
	record := transfer.FileRecord{FileID: []byte{1}, Path: "Shared/Plan.md"}
	f.remove.Outcomes = []ports.CommitOutcome{{FileID: []byte{1}, Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}

	if _, _, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{record}, []transfer.FileRecord{record}); err != nil {
		t.Fatal(err)
	}
	if !f.p.isStaleEpoch {
		t.Error("isStaleEpoch = false, want true")
	}
}

func TestSendRemovals_TellsEachAnswer(t *testing.T) {
	plan := transfer.FileRecord{FileID: []byte{1}, Path: "Plan.md"}
	list := transfer.FileRecord{FileID: []byte{2}, Path: "List.md"}
	removedHead := &note.StoredRevision{ID: []byte{9}, Revision: &note.Revision{IsDeleted: true}}
	editedHead := &note.StoredRevision{ID: []byte{9}, Revision: &note.Revision{IsDeleted: false}}
	tests := []struct {
		name       string
		outcomes   []ports.CommitOutcome
		isAccepted bool
		isRetry    bool
		kept       int
	}{
		{
			name:       "an accepted removal before a refused one",
			outcomes:   []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.Committed}, {FileID: []byte{2}, Status: transfer.PathTaken}},
			isAccepted: true, isRetry: true, kept: 1,
		},
		{
			name:     "a path taken",
			outcomes: []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.PathTaken, Head: removedHead}},
			isRetry:  true, kept: 2,
		},
		{
			name:     "a file edited on the server",
			outcomes: []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.ParentMismatch, Head: editedHead}},
			isRetry:  true, kept: 2,
		},
		{
			name:     "a file too large",
			outcomes: []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.TooLarge}},
			kept:     2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.remove.Outcomes = tt.outcomes

			got, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{plan, list}, []transfer.FileRecord{plan, list})

			if err != nil || isRetry != tt.isRetry || f.p.isAccepted != tt.isAccepted || len(got) != tt.kept {
				t.Errorf("sendRemovals = (%d records, retry %v, %v), accepted %v, want (%d, %v, nil), %v",
					len(got), isRetry, err, f.p.isAccepted, tt.kept, tt.isRetry, tt.isAccepted)
			}
		})
	}
}
