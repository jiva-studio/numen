package syncvault

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func (f *passFixture) addNoteToSend(filePath string) {
	f.scan.Changes = []transfer.Change{{Path: filePath, Size: 5}}
	f.addSmallFile(filePath, []byte("flour"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: filePath, Status: transfer.Committed}}
}

func TestPassRun_SendsANoteOnlyAfterTheKeyOfTheShareIsRotated(t *testing.T) {
	f := newPassFixture(t)
	f.addNoteToSend("Food/Bread.md")
	due := share.Root{ID: []byte{1}, Folder: "Food", Epoch: 0, Rotation: share.RotationMark{Epoch: 0, IsSet: true}}
	warning := healthkey.Create(share.RotationPendingKey, "vault-1")
	f.p.shares, f.shares.Shares = []share.Root{due}, []share.Root{due}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("pass with a share that waits for a key = %v, want the warning alone", err)
	}
	if len(f.commit.Inputs) != 0 {
		t.Errorf("commits = %+v, want none before the key is rotated", f.commit.Inputs)
	}
	if got := f.health.Reported[warning]; got.Text != "health.shareKeyPending" || got.Params["folders"] != `"Food"` || got.Severity != health.Warning {
		t.Errorf("warning = %+v, want the folder that waits for a key", got)
	}

	rotated := due
	rotated.Epoch = 1
	f.p = f.newPass()
	f.p.shares, f.shares.Shares = []share.Root{due}, []share.Root{rotated}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("pass after the rotation = %v", err)
	}
	if len(f.commit.Inputs) != 1 || len(f.commit.Inputs[0].Shares) != 1 || f.commit.Inputs[0].Shares[0].Epoch != 1 {
		t.Errorf("commits = %+v, want the note with the share at epoch 1", f.commit.Inputs)
	}
	if got, isRaised := f.health.Reported[warning]; isRaised {
		t.Errorf("warning = %+v after the rotation, want none", got)
	}
}

func TestPassRun_SendsANoteOfAClosedShareWithoutARotation(t *testing.T) {
	f := newPassFixture(t)
	f.addNoteToSend("Food/Bread.md")
	f.p.shares = []share.Root{{ID: []byte{1}, Folder: "Food", IsClosed: true, Rotation: share.RotationMark{Epoch: 0, IsSet: true}}}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatal(err)
	}

	if len(f.rotate.Roots) != 0 {
		t.Errorf("rotated shares = %+v, want none", f.rotate.Roots)
	}
	if len(f.commit.Inputs) != 1 || len(f.commit.Inputs[0].Files) != 1 || f.commit.Inputs[0].Files[0].Path != "Food/Bread.md" {
		t.Fatalf("commits = %+v, want the note", f.commit.Inputs)
	}
	if shares := f.commit.Inputs[0].Shares; len(shares) != 1 || !shares[0].IsClosed {
		t.Errorf("shares of the commit = %+v, want the closed one", shares)
	}
}
