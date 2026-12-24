package settings

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

// PluginData is the folders plugins keep in a vault's store.
type PluginData interface {
	GetPluginData(ctx context.Context, v domain.Vault, pluginID string) (plugin.DataSize, error)
	DeleteConfirmed(ctx context.Context, v domain.Vault, pluginID string, isConfirmed bool) error
}

// VaultProvider names the vault the window shows. A window showing none returns a vault with no ID.
type VaultProvider interface {
	GetCurrentVault() domain.Vault
}

// PluginFolders answers the calls about the folders plugins keep in the shown vault.
type PluginFolders struct {
	data   PluginData
	vaults VaultProvider
}

// NewPluginFolders is the handler of PluginDataService over the folders of plugins in the shown vault.
func NewPluginFolders(data PluginData, vaults VaultProvider) *PluginFolders {
	return &PluginFolders{data: data, vaults: vaults}
}

// GetPluginData is the size of a plugin's folder in the shown vault. A window
// showing no vault answers an empty folder.
func (h *PluginFolders) GetPluginData(
	ctx context.Context, r *connect.Request[v1.GetPluginDataRequest],
) (*connect.Response[v1.GetPluginDataResponse], error) {
	v := h.vaults.GetCurrentVault()
	if v.ID == "" {
		return connect.NewResponse(&v1.GetPluginDataResponse{}), nil
	}
	size, err := h.data.GetPluginData(ctx, v, r.Msg.GetPluginId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return connect.NewResponse(&v1.GetPluginDataResponse{
		FileCount: checkedint.ClampInt32(size.FileCount), ByteCount: size.ByteCount,
	}), nil
}

// DeletePluginData deletes a plugin's folder in the shown vault and the
// records of its text versions.
func (h *PluginFolders) DeletePluginData(
	ctx context.Context, r *connect.Request[v1.DeletePluginDataRequest],
) (*connect.Response[v1.DeletePluginDataResponse], error) {
	v := h.vaults.GetCurrentVault()
	if v.ID == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, rpcerror.ErrNoVault)
	}
	expected := r.Header().Values("Numen-Vault")
	if len(expected) > 1 || len(expected) == 1 && expected[0] != string(v.ID) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the window has changed vaults"))
	}
	if err := h.data.DeleteConfirmed(ctx, v, r.Msg.GetPluginId(), len(expected) == 1); err != nil {
		if errors.Is(err, plugin.ErrStoreCleanup) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, err)
		}
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.DeletePluginDataResponse{}), nil
}
