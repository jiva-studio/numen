package host_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type failingArrangeHost struct {
	unimplementedHost
	rpcErr    error
	callError v1.ErrorCode
	detail    string
	linkCalls atomic.Int32
}

func (h *failingArrangeHost) RenameNote(
	context.Context, *connect.Request[v1.HostNoteServiceRenameNoteRequest],
) (*connect.Response[v1.HostNoteServiceRenameNoteResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.HostNoteServiceRenameNoteResponse{Error: h.callError, Detail: h.detail}), nil
}

func (h *failingArrangeHost) MoveNotes(
	context.Context, *connect.Request[v1.HostNoteServiceMoveNotesRequest],
) (*connect.Response[v1.HostNoteServiceMoveNotesResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	if h.callError != 0 {
		return connect.NewResponse(&v1.HostNoteServiceMoveNotesResponse{Error: h.callError}), nil
	}
	return connect.NewResponse(&v1.HostNoteServiceMoveNotesResponse{
		Moves: []*v1.HostNoteMove{
			{Move: &v1.MoveResult{From: "a.md", To: "sub/a.md"}, Error: v1.ErrorCode_ERROR_CODE_CONFLICT},
		},
	}), nil
}

func (h *failingArrangeHost) RemoveNotes(
	context.Context, *connect.Request[v1.HostNoteServiceRemoveNotesRequest],
) (*connect.Response[v1.HostNoteServiceRemoveNotesResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.HostNoteServiceRemoveNotesResponse{Error: h.callError}), nil
}

func (h *failingArrangeHost) ListVaultProblems(
	context.Context, *connect.Request[v1.ListVaultProblemsRequest],
) (*connect.Response[v1.ListVaultProblemsResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListVaultProblemsResponse{Error: h.callError}), nil
}

func (h *failingArrangeHost) ListVaults(
	context.Context, *connect.Request[v1.ListVaultsRequest],
) (*connect.Response[v1.ListVaultsResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.ListVaultsResponse{}), nil
}

func (h *failingArrangeHost) AddVault(
	context.Context, *connect.Request[v1.AddVaultRequest],
) (*connect.Response[v1.AddVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.AddVaultResponse{Error: h.callError, Detail: h.detail}), nil
}

func (h *failingArrangeHost) RenameVault(
	context.Context, *connect.Request[v1.RenameVaultRequest],
) (*connect.Response[v1.RenameVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.RenameVaultResponse{Error: h.callError, Detail: h.detail}), nil
}

func (h *failingArrangeHost) RemoveVault(
	context.Context, *connect.Request[v1.RemoveVaultRequest],
) (*connect.Response[v1.RemoveVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.RemoveVaultResponse{Error: h.callError, Detail: h.detail}), nil
}

func (h *failingArrangeHost) OpenVault(
	context.Context, *connect.Request[v1.OpenVaultRequest],
) (*connect.Response[v1.OpenVaultResponse], error) {
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.OpenVaultResponse{Error: h.callError, Detail: h.detail}), nil
}

func (h *failingArrangeHost) AddLinks(
	context.Context, *connect.Request[v1.HostLinkServiceAddLinksRequest],
) (*connect.Response[v1.HostLinkServiceAddLinksResponse], error) {
	h.linkCalls.Add(1)
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.HostLinkServiceAddLinksResponse{Error: h.callError}), nil
}

func (h *failingArrangeHost) UpdateLinks(
	context.Context, *connect.Request[v1.HostLinkServiceUpdateLinksRequest],
) (*connect.Response[v1.HostLinkServiceUpdateLinksResponse], error) {
	h.linkCalls.Add(1)
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.HostLinkServiceUpdateLinksResponse{Error: h.callError, Detail: h.detail}), nil
}

func (h *failingArrangeHost) RemoveLinks(
	context.Context, *connect.Request[v1.HostLinkServiceRemoveLinksRequest],
) (*connect.Response[v1.HostLinkServiceRemoveLinksResponse], error) {
	h.linkCalls.Add(1)
	if h.rpcErr != nil {
		return nil, h.rpcErr
	}
	return connect.NewResponse(&v1.HostLinkServiceRemoveLinksResponse{Error: h.callError, Detail: h.detail}), nil
}

func newFailingArrangeClient(t *testing.T, h *failingArrangeHost) *host.Host {
	t.Helper()
	server := httptest.NewServer(handler(h))
	t.Cleanup(server.Close)
	return host.NewHost(hostcall.Endpoint{BaseURL: server.URL, Token: "tok"})
}

func TestArrangeClientTransportErrorsMapNotFoundToUnknownVault(t *testing.T) {
	h := &failingArrangeHost{rpcErr: connect.NewError(connect.CodeNotFound, errors.New("missing vault"))}
	client := newFailingArrangeClient(t, h)
	ctx := t.Context()
	addr := domain.Address{Scheme: domain.SchemeName, Value: "Danube"}

	checks := []struct {
		name string
		err  error
	}{
		{"RenameNote", func() error { _, err := client.Notes.RenameNote(ctx, "a.md", "A"); return err }()},
		{"MoveNotes", func() error { _, err := client.Notes.MoveNotes(ctx, []string{"a.md"}, "sub"); return err }()},
		{"RemoveNotes", func() error { _, err := client.Notes.RemoveNotes(ctx, []string{"a.md"}); return err }()},
		{"GetProblems", func() error { _, err := client.Vaults.GetProblems(ctx, []string{"ambiguous"}); return err }()},
		{"GetVaultList", func() error { _, err := client.Vaults.GetVaultList(ctx); return err }()},
		{"AddManagedVault", func() error { _, err := client.Vaults.AddManagedVault(ctx, "/p", "N", "plug"); return err }()},
		{"RenameVault", func() error { _, err := client.Vaults.RenameVault(ctx, "v1", "N"); return err }()},
		{"RemoveVault", func() error { _, err := client.Vaults.RemoveVault(ctx, "v1"); return err }()},
		{"OpenVault", client.Vaults.OpenVault(ctx, "v1")},
		{"AddLinks", func() error { _, err := client.Links.AddLinks(ctx, []host.LinkAddition{{From: "a.md"}}); return err }()},
		{"UpdateLinks", func() error {
			_, err := client.Links.UpdateLinks(ctx, "a.md", addr, domain.Link{Role: domain.RoleRef}, domain.FileStat{})
			return err
		}()},
		{"RemoveLinks", func() error {
			_, err := client.Links.RemoveLinks(ctx, "a.md", addr, domain.RoleRef, domain.FileStat{})
			return err
		}()},
	}
	for _, tc := range checks {
		if !errors.Is(tc.err, host.ErrUnknownVault) {
			t.Errorf("%s error = %v, want ErrUnknownVault", tc.name, tc.err)
		}
	}
}

func TestArrangeClientResponseErrorsDetailClearingAndRoleCheck(t *testing.T) {
	ctx := t.Context()
	addr := domain.Address{Scheme: domain.SchemeName, Value: "Danube"}

	// Detail with no error code still returns nil error (addDetail err == nil guard).
	if err := newFailingArrangeClient(t, &failingArrangeHost{detail: "unused detail"}).Vaults.OpenVault(ctx, "v1"); err != nil {
		t.Errorf("OpenVault with empty error code and detail returned %v, want nil", err)
	}

	// Response-level error codes for MoveNotes, RemoveNotes, GetProblems.
	noVaultClient := newFailingArrangeClient(t, &failingArrangeHost{callError: v1.ErrorCode_ERROR_CODE_NO_VAULT})
	if _, err := noVaultClient.Notes.MoveNotes(ctx, []string{"a.md"}, "sub"); !errors.Is(err, host.ErrNoVault) {
		t.Errorf("MoveNotes error = %v, want ErrNoVault", err)
	}
	if _, err := noVaultClient.Notes.RemoveNotes(ctx, []string{"a.md"}); !errors.Is(err, host.ErrNoVault) {
		t.Errorf("RemoveNotes error = %v, want ErrNoVault", err)
	}
	if _, err := noVaultClient.Vaults.GetProblems(ctx, nil); !errors.Is(err, host.ErrNoVault) {
		t.Errorf("GetProblems error = %v, want ErrNoVault", err)
	}

	// Failed move clears non-empty To and IsMoved.
	moves, err := newFailingArrangeClient(t, &failingArrangeHost{}).Notes.MoveNotes(ctx, []string{"a.md"}, "sub")
	if err != nil || len(moves) != 1 {
		t.Fatalf("MoveNotes got (%+v, %v), want 1 item", moves, err)
	}
	if !errors.Is(moves[0].Err, host.ErrStale) || moves[0].Move.To != "" || moves[0].Move.IsMoved {
		t.Errorf("failed move = %+v, want cleared To and IsMoved=false", moves[0])
	}

	// Invalid link role fails before RPC for both UpdateLinks and RemoveLinks.
	h := &failingArrangeHost{}
	client := newFailingArrangeClient(t, h)
	if _, err := client.Links.UpdateLinks(ctx, "a.md", addr, domain.Link{Role: domain.LinkRole("bogus")}, domain.FileStat{}); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("UpdateLinks invalid role error = %v, want error naming bogus", err)
	}
	if _, err := client.Links.RemoveLinks(ctx, "a.md", addr, domain.LinkRole("bogus"), domain.FileStat{}); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("RemoveLinks invalid role error = %v, want error naming bogus", err)
	}
	if h.linkCalls.Load() != 0 {
		t.Errorf("invalid role still called RPC %d times", h.linkCalls.Load())
	}
}
