package host

import (
	"context"
	"errors"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

// MountStoreOwner registers the two phases of a protected deletion.
func MountStoreOwner(s *server.Server, owner string, prepare, finish func(context.Context, string) error) {
	mountStoreCall(s, protocol.PrepareStoreDelete, owner, prepare, nil)
	mountStoreCall(s, protocol.FinishStoreDelete, owner, finish, nil)
}

// MountStoreCleanup clears dependent state only for the named owner's store.
func MountStoreCleanup(s *server.Server, owner string, invalidate func(context.Context, string) error) {
	mountStoreCall(s, protocol.InvalidateStore, owner, invalidate, nil)
}

// MountStoreEntryCleanup clears the state that depends on one entry of the named owner's store in one vault.
func MountStoreEntryCleanup(s *server.Server, owner string, invalidate func(context.Context, string, string) error) {
	mountStoreCall(s, protocol.InvalidateStoreEntry, owner, nil, invalidate)
}

func mountStoreCall(s *server.Server, path, owner string, run func(context.Context, string) error, entry func(context.Context, string, string) error) {
	s.RegisterAuthenticated(http.MethodPost+" "+path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := GetRequestVault(r.Header)
		if id == "" || len(r.Header.Values(vaultHeader)) != 1 || len(r.Header.Values(protocol.StoreOwnerHeader)) != 1 {
			http.Error(w, "the vault and owner are required", http.StatusBadRequest)
			return
		}
		if r.Header.Get(protocol.StoreOwnerHeader) != owner {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := runStoreCall(r, string(id), run, entry); err != nil {
			http.Error(w, "store cleanup failed", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

func runStoreCall(r *http.Request, vaultID string, run func(context.Context, string) error, entry func(context.Context, string, string) error) error {
	ids := r.Header.Values(protocol.StoreEntryHeader)
	if entry != nil {
		if len(ids) != 1 || ids[0] == "" {
			return errors.New("a store entry is required")
		}
		return entry(r.Context(), vaultID, ids[0])
	}
	if len(ids) > 0 {
		return errors.New("a store entry cannot select a whole store")
	}
	return run(r.Context(), vaultID)
}
