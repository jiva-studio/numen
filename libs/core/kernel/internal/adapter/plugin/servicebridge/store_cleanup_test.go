package servicebridge

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/shared/protocol"
)

type cleanupHost struct {
	*servingHost
	calls []string
}

func (h *cleanupHost) IsPluginEnabled(id string) bool {
	return id == "owner"
}

func (h *cleanupHost) getCalls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

func TestStoreCleanupRequiresEveryAcknowledgmentBeforeFinishing(t *testing.T) {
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
	cleanup := NewStoreCleanup(h, h)
	removeSources := func() error {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.calls = append(h.calls, "remove sources")
		return nil
	}
	if err := cleanup.Delete(t.Context(), "one", "owner", removeSources); err == nil {
		t.Fatal("accepted an unavailable dependency")
	}
	if calls := h.getCalls(); len(calls) != 0 || h.getReleasedCount() != 1 {
		t.Fatalf("an unavailable dependency reached the archive: %v", calls)
	}
	h.endpoints["agent"] = endpointOf(t, server, "token")
	if err := cleanup.Delete(t.Context(), "one", "owner", removeSources); err == nil {
		t.Fatal("accepted an unsuccessful invalidation")
	}
	if calls := h.getCalls(); !slices.Equal(calls, []string{protocol.PrepareStoreDelete, protocol.InvalidateStore}) {
		t.Fatalf("failed cleanup: %v", calls)
	}
	fail.Store(false)
	h.mu.Lock()
	h.calls = nil
	h.mu.Unlock()
	if err := cleanup.Delete(t.Context(), "one", "owner", removeSources); err != nil {
		t.Fatal(err)
	}
	if calls := h.getCalls(); !slices.Equal(calls, []string{protocol.PrepareStoreDelete, protocol.InvalidateStore, "remove sources", protocol.FinishStoreDelete}) {
		t.Fatalf("retry: %v", calls)
	}
	if h.getReleasedCount() != 5 {
		t.Fatalf("released leases: %d", h.getReleasedCount())
	}
}

func TestStoreEntryInvalidationCallsOnlyEntrySubscribers(t *testing.T) {
	h := &cleanupHost{servingHost: &servingHost{
		infos: []plugin.Info{
			{ID: "owner", Capabilities: []string{"store.owner"}},
			{ID: "bulk", Capabilities: []string{"store.cleanup"}},
			{ID: "agent", Capabilities: []string{"store.cleanup", "store.cleanup.entry"}},
		},
		endpoints: make(map[string]transport.Endpoint),
	}}
	var supportsEntry atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != protocol.InvalidateStoreEntry || r.Header.Get("Numen-Vault") != "one" ||
			r.Header.Get(protocol.StoreOwnerHeader) != "owner" || r.Header.Get(protocol.StoreEntryHeader) != "chat" {
			t.Errorf("unexpected cleanup: %s %v", r.URL.Path, r.Header)
		}
		if !supportsEntry.Load() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	h.endpoints["agent"] = endpointOf(t, server, "token")
	cleanup := NewStoreCleanup(h, h)
	if err := cleanup.InvalidateEntry(t.Context(), "one", "owner", "chat"); err == nil {
		t.Fatal("accepted a backend that only handles whole stores")
	}
	supportsEntry.Store(true)
	if err := cleanup.InvalidateEntry(t.Context(), "one", "owner", "chat"); err != nil {
		t.Fatal(err)
	}
	if got := h.getReleasedCount(); got != 2 {
		t.Fatalf("released leases: %d", got)
	}
}
