package vault

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type vaultSelection struct {
	Switch
	selected *Access
	id       domain.VaultID
	err      error
	state    plugin.IndexState
}

func (s *vaultSelection) With(id domain.VaultID) (*Access, error) {
	s.id = id
	return s.selected, s.err
}

func (s *vaultSelection) GetVault() (domain.Vault, bool) {
	return domain.Vault{ID: "v1", Name: "Notes", Path: "/notes"}, s.id == "v1"
}

func (s *vaultSelection) EnsureIndexed(context.Context) (plugin.IndexState, error) {
	return s.state, s.err
}

func TestVaultHeaderSelectsTheNamedVaultOrReportsNotFound(t *testing.T) {
	t.Parallel()
	sw := &vaultSelection{selected: &Access{}}
	base := &Access{Switch: sw}
	access, err := Select(base, http.Header{})
	if err != nil || access != base || sw.id != "" {
		t.Errorf("default selection = %v, %v", access, err)
	}
	header := http.Header{}
	header.Set(Header, "v2")
	access, err = Select(base, header)
	if err != nil || access != sw.selected || sw.id != "v2" {
		t.Errorf("named selection = %v, %v, id = %q", access, err, sw.id)
	}
	sw.err = errors.New("unknown vault")
	handler := createFileCalls(getCaller(), base)
	req := connect.NewRequest(&v1.GetHostVaultRequest{})
	req.Header().Set(Header, "missing")
	if _, err := handler.GetHostVault(t.Context(), req); connect.CodeOf(err) != connect.CodeNotFound || !errors.Is(err, sw.err) {
		t.Errorf("unknown vault = %v", err)
	}
}

func TestHostVaultReportsVisibilityAndIndexState(t *testing.T) {
	t.Parallel()
	sw := &vaultSelection{}
	handler := createFileCalls(getCaller(), &Access{Switch: sw})
	ctx := t.Context()
	req := connect.NewRequest(&v1.GetHostVaultRequest{})
	got, err := handler.GetHostVault(ctx, req)
	if err != nil || got.Msg.GetError() != noVault {
		t.Errorf("hidden vault = %v, %v", got, err)
	}
	sw.id = "v1"
	got, err = handler.GetHostVault(ctx, req)
	if err != nil || got.Msg.GetId() != "v1" || got.Msg.GetName() != "Notes" || got.Msg.GetPath() != "/notes" {
		t.Errorf("active vault = %v, %v", got, err)
	}
	for status, want := range map[plugin.IndexStatus]v1.HostIndexState{
		plugin.Indexed:     v1.HostIndexState_HOST_INDEX_STATE_INDEXED,
		plugin.Indexing:    v1.HostIndexState_HOST_INDEX_STATE_INDEXING,
		plugin.IndexFailed: v1.HostIndexState_HOST_INDEX_STATE_FAILED,
	} {
		sw.state = plugin.IndexState{Status: status, Reason: "test"}
		index, err := handler.IndexVault(ctx, connect.NewRequest(&v1.IndexVaultRequest{}))
		if err != nil || index.Msg.GetState() != want || index.Msg.GetReason() != "test" {
			t.Errorf("index status %v = %v, %v", status, index, err)
		}
	}
	sw.err = plugin.ErrNoVault
	index, err := handler.IndexVault(ctx, connect.NewRequest(&v1.IndexVaultRequest{}))
	if err != nil || index.Msg.GetError() != noVault {
		t.Errorf("index failed = %v, %v", index, err)
	}
}

func TestVaultRouterRejectsAnUnknownProcedure(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	Mount(mux, getCaller(), shownAccess{})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/numen.v1.HostVaultService/Unknown", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	if response.Code != http.StatusNotFound {
		t.Errorf("unknown procedure = %d, want 404", response.Code)
	}
}

func TestWatchReportsMissingVaultAndUnavailableIndex(t *testing.T) {
	t.Parallel()
	handler := watchCalls{createFileCalls(getCaller(), nil).calls}
	req := connect.NewRequest(&v1.WatchIndexChangesRequest{})
	if err := handler.WatchIndexChanges(t.Context(), req, nil); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("watch without vault = %v", err)
	}
	handler.source = shownAccess{access: &Access{Watch: unavailableWatch{}}}
	if err := handler.WatchIndexChanges(t.Context(), req, nil); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("watch without index = %v", err)
	}
}

type unavailableWatch struct{}

func (unavailableWatch) WatchIndexChanges(context.Context) (<-chan struct{}, error) {
	return nil, errors.New("unavailable index")
}
