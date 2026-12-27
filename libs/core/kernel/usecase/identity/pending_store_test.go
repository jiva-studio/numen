package identity

import (
	"errors"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestCompleteRestore_WithoutAKeyStoreFindsNoPendingRestore(t *testing.T) {
	complete := &CompleteRestore{pending: newPendingStore(&changeSignal{})}
	if err := complete.Execute(t.Context(), "sync", nil); !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Errorf("Execute = %v, want ErrNoPendingRestore", err)
	}
}
