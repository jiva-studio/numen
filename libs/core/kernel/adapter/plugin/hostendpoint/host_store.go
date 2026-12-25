package hostendpoint

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"io/fs"
	"net/http"
	"strings"
	"unicode"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const noStoreVault = v1.ErrorCode_ERROR_CODE_NO_VAULT

// storeEndpoint answers HostStoreService: each plugin's own folder in the store of a vault.
type storeEndpoint struct {
	endpoint *Endpoint
}

var _ numenv1connect.HostStoreServiceHandler = (*storeEndpoint)(nil)

func (e *storeEndpoint) begin(header http.Header) (*vault.Access, string, error) {
	pluginID, err := e.endpoint.Authenticate(header.Get("Authorization"))
	if err != nil {
		return nil, "", err
	}
	vault, err := e.endpoint.getVault(header)
	return vault, pluginID, err
}

func (e *storeEndpoint) InvalidateStoreEntry(
	ctx context.Context, req *connect.Request[v1.InvalidateStoreEntryRequest],
) (*connect.Response[v1.InvalidateStoreEntryResponse], error) {
	header := req.Header()
	entryID := req.Msg.GetEntryId()
	if !hasOneVault(header) || !isStoreEntryID(entryID) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("a vault and one store entry are required"))
	}
	access, owner, err := e.begin(header)
	if err != nil {
		return nil, err
	}
	entries := e.endpoint.callers.StoreEntries
	if entries == nil || !entries.IsOwner(owner) {
		return nil, connect.NewError(connect.CodePermissionDenied, errProcedureRefused)
	}
	vaultID, err := getRequestedVault(access, header)
	if err != nil {
		return nil, err
	}
	if err := entries.InvalidateEntry(ctx, vaultID, owner, entryID); err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	return connect.NewResponse(&v1.InvalidateStoreEntryResponse{}), nil
}

func hasOneVault(header http.Header) bool {
	return len(header.Values(vault.Header)) == 1 && header.Get(vault.Header) != ""
}

// The host sends the entry ID to the dependents in an HTTP header.
func isStoreEntryID(id string) bool {
	return id != "" && strings.TrimSpace(id) == id && !strings.ContainsFunc(id, unicode.IsControl)
}

func getRequestedVault(access *vault.Access, header http.Header) (domain.VaultID, error) {
	if access == nil {
		return "", connect.NewError(connect.CodeNotFound, plugin.ErrNoVault)
	}
	v, ok := access.Switch.GetVault()
	if !ok || string(v.ID) != header.Get(vault.Header) {
		return "", connect.NewError(connect.CodeNotFound, plugin.ErrNoVault)
	}
	return v.ID, nil
}

func (e *storeEndpoint) openReader(ctx context.Context, header http.Header) (vault.StoreReader, v1.ErrorCode, error) {
	vault, pluginID, err := e.begin(header)
	if err != nil {
		return nil, 0, err
	}
	if vault == nil {
		return nil, noStoreVault, nil
	}
	store, err := vault.Storage.OpenStore(pluginID)
	if err != nil {
		code, err := answerStore(ctx, err)
		return nil, code, err
	}
	return store, 0, nil
}

func (e *storeEndpoint) openWriter(ctx context.Context, header http.Header) (vault.StoreWriter, v1.ErrorCode, error) {
	vault, pluginID, err := e.begin(header)
	if err != nil {
		return nil, 0, err
	}
	if vault == nil {
		return nil, noStoreVault, nil
	}
	store, err := vault.Storage.OpenStoreWriter(pluginID)
	if err != nil {
		code, err := answerStore(ctx, err)
		return nil, code, err
	}
	return store, 0, nil
}

func answerStore(ctx context.Context, err error) (v1.ErrorCode, error) {
	if err == nil {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	switch {
	case errors.Is(err, plugin.ErrNoVault):
		return noStoreVault, nil
	case errors.Is(err, vaultdomain.ErrLockedByAnother):
		return v1.ErrorCode_ERROR_CODE_LOCKED, nil
	case errors.Is(err, vaultdomain.ErrOutside):
		return v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT, nil
	case errors.Is(err, fs.ErrNotExist):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, nil
	}
	return 0, connect.NewError(connect.CodeInternal, err)
}

func (e *storeEndpoint) ReadStoreFile(
	ctx context.Context, req *connect.Request[v1.ReadStoreFileRequest],
) (*connect.Response[v1.ReadStoreFileResponse], error) {
	store, code, err := e.openReader(ctx, req.Header())
	if err != nil || store == nil {
		return connect.NewResponse(&v1.ReadStoreFileResponse{Error: code}), err
	}
	content, err := store.Read(ctx, req.Msg.GetName())
	code, err = answerStore(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.ReadStoreFileResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.ReadStoreFileResponse{Content: content}), nil
}

func (e *storeEndpoint) AppendStoreFile(
	ctx context.Context, req *connect.Request[v1.AppendStoreFileRequest],
) (*connect.Response[v1.AppendStoreFileResponse], error) {
	store, code, err := e.openWriter(ctx, req.Header())
	if err != nil || store == nil {
		return connect.NewResponse(&v1.AppendStoreFileResponse{Error: code}), err
	}
	code, err = answerStore(ctx, store.Append(ctx, req.Msg.GetName(), req.Msg.GetContent()))
	return connect.NewResponse(&v1.AppendStoreFileResponse{Error: code}), err
}

func (e *storeEndpoint) ListStoreFiles(
	ctx context.Context, req *connect.Request[v1.ListStoreFilesRequest],
) (*connect.Response[v1.ListStoreFilesResponse], error) {
	store, code, err := e.openReader(ctx, req.Header())
	if err != nil || store == nil {
		return connect.NewResponse(&v1.ListStoreFilesResponse{Error: code}), err
	}
	found, err := store.List(ctx)
	code, err = answerStore(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.ListStoreFilesResponse{Error: code}), err
	}
	files := make([]*v1.HostStoreFile, 0, len(found))
	for _, one := range found {
		files = append(files, &v1.HostStoreFile{Name: one.Name, Size: one.Size})
	}
	return connect.NewResponse(&v1.ListStoreFilesResponse{Files: files}), nil
}

func (e *storeEndpoint) WriteStoreFile(
	ctx context.Context, req *connect.Request[v1.WriteStoreFileRequest],
) (*connect.Response[v1.WriteStoreFileResponse], error) {
	store, code, err := e.openWriter(ctx, req.Header())
	if err != nil || store == nil {
		return connect.NewResponse(&v1.WriteStoreFileResponse{Error: code}), err
	}
	code, err = answerStore(ctx, store.Write(ctx, req.Msg.GetName(), req.Msg.GetContent()))
	return connect.NewResponse(&v1.WriteStoreFileResponse{Error: code}), err
}

func (e *storeEndpoint) DeleteStoreFile(
	ctx context.Context, req *connect.Request[v1.DeleteStoreFileRequest],
) (*connect.Response[v1.DeleteStoreFileResponse], error) {
	store, code, err := e.openWriter(ctx, req.Header())
	if err != nil || store == nil {
		return connect.NewResponse(&v1.DeleteStoreFileResponse{Error: code}), err
	}
	code, err = answerStore(ctx, store.Delete(ctx, req.Msg.GetName()))
	return connect.NewResponse(&v1.DeleteStoreFileResponse{Error: code}), err
}

func (e *storeEndpoint) RenameStoreFile(
	ctx context.Context, req *connect.Request[v1.RenameStoreFileRequest],
) (*connect.Response[v1.RenameStoreFileResponse], error) {
	store, code, err := e.openWriter(ctx, req.Header())
	if err != nil || store == nil {
		return connect.NewResponse(&v1.RenameStoreFileResponse{Error: code}), err
	}
	code, err = answerStore(ctx, store.Rename(ctx, req.Msg.GetFrom(), req.Msg.GetTo()))
	return connect.NewResponse(&v1.RenameStoreFileResponse{Error: code}), err
}
