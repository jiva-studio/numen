package servicebridge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

type cleanupHost struct {
	*servingHost
	calls []string
}

func (h *cleanupHost) IsPluginEnabled(id string) bool {
	return id == "owner"
}

func (h *cleanupHost) ClearPlugin(_ context.Context, vaultID domain.VaultID, owner string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, string(vaultID)+"/"+owner)
	return nil
}

func (h *cleanupHost) getCalls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

func TestStoreCleanupRequiresEveryAcknowledgementBeforeFinishing(t *testing.T) {
	h := &cleanupHost{servingHost: &servingHost{
		infos: []plugin.Info{
			{ID: "owner", Capabilities: []string{"store.owner"}},
			{ID: "agent", Capabilities: []string{"store.cleanup"}},
			{ID: "unrelated"},
		},
		endpoints: make(map[string]transport.Endpoint),
	}}
	var fail atomic.Bool
	fail.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Numen-Vault") != "one" || r.Header.Get(protocol.StoreOwnerHeader) != "owner" ||
			r.Header.Get("Authorization") != "Bearer token" || r.Method != http.MethodPost {
			t.Errorf("unexpected cleanup headers: %v", r.Header)
		}
		h.mu.Lock()
		h.calls = append(h.calls, r.URL.Path)
		h.mu.Unlock()
		if fail.Load() && r.URL.Path == protocol.InvalidateStore {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	h.endpoints["owner"] = endpointOf(t, server, "token")
	h.endpoints["agent"] = endpointOf(t, server, "token")
	cleanup := NewStoreCleanup(h, h, h)
	if err := cleanup.Delete(t.Context(), "one", "owner"); err == nil {
		t.Fatal("accepted an unsuccessful invalidation")
	}
	if calls := h.getCalls(); !slices.Equal(calls, []string{protocol.PrepareStoreDelete, protocol.InvalidateStore}) {
		t.Fatalf("failed cleanup: %v", calls)
	}
	fail.Store(false)
	h.mu.Lock()
	h.calls = nil
	h.mu.Unlock()
	if err := cleanup.Delete(t.Context(), "one", "owner"); err != nil {
		t.Fatal(err)
	}
	if calls := h.getCalls(); !slices.Equal(calls, []string{protocol.PrepareStoreDelete, protocol.InvalidateStore, "one/owner", protocol.FinishStoreDelete}) {
		t.Fatalf("retry: %v", calls)
	}
	if h.getReleasedCount() != 5 {
		t.Fatalf("released leases: %d", h.getReleasedCount())
	}
}
