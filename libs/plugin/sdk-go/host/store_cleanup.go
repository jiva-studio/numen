package host

import (
	"context"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

// MountStoreOwner registers the two phases of a protected deletion.
func MountStoreOwner(s *server.Server, owner string, prepare, finish func(context.Context, string) error) {
	mountStoreCall(s, protocol.PrepareStoreDelete, owner, prepare)
	mountStoreCall(s, protocol.FinishStoreDelete, owner, finish)
}

// MountStoreCleanup clears dependent state only for the named owner's store.
func MountStoreCleanup(s *server.Server, owner string, invalidate func(context.Context, string) error) {
	mountStoreCall(s, protocol.InvalidateStore, owner, invalidate)
}

func mountStoreCall(s *server.Server, path, owner string, run func(context.Context, string) error) {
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
		if err := run(r.Context(), string(id)); err != nil {
			http.Error(w, "store cleanup failed", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
