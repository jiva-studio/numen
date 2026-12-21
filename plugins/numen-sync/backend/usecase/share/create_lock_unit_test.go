package share

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
)

func TestCreateShare_RewrapAfterTheRunningPass(t *testing.T) {
	t.Parallel()
	env := newShareEnv(t)
	shopping := []byte{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3}
	sent := env.makeStoredRevision(t, shopping, "Food/Shopping list.md", 1, 0, env.vaultKey0)
	env.locker.finish = func() {
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{sent}, HasMore: false}}
	}

	if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food"); err != nil {
		t.Fatalf("CreateShare err = %v", err)
	}

	if len(env.revs.batches) != 1 || len(env.revs.batches[0]) != 1 || !bytes.Equal(env.revs.batches[0][0].FileID, shopping) {
		t.Fatalf("rewrapped = %+v, want the shopping list the pass sent", env.revs.batches)
	}
	if env.locker.isHeld {
		t.Error("the vault is still held after the share was made")
	}
}
