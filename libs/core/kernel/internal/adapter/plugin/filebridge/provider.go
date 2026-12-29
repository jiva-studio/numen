package filebridge

import (
	"context"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
)

// CapabilityResolver finds the enabled plugin that provides a capability.
type CapabilityResolver interface {
	ResolveCapability(capability string) (manifest.DiscoveredPlugin, error)
}

// Provider calls the FileProviderService of the enabled plugin with the capability files.provider, which
// it activates for the call.
type Provider struct {
	activator bridge.Activator
	plugins   CapabilityResolver
}

// NewProvider returns the provider over the plugins the activator starts.
func NewProvider(activator bridge.Activator, plugins CapabilityResolver) *Provider {
	return &Provider{activator: activator, plugins: plugins}
}

// FetchFile asks the plugin to fill the absent file at path of the vault.
func (p *Provider) FetchFile(ctx context.Context, v domain.Vault, path string) error {
	return call(ctx, p, "lease.fetchFile", func(client numenv1connect.FileProviderServiceClient) error {
		_, err := client.FetchFile(ctx, connect.NewRequest(&v1.FileProviderServiceFetchFileRequest{VaultId: string(v.ID), Path: path}))
		return err
	})
}

// DropDownload asks the plugin to remove the download of the file at path of the vault.
func (p *Provider) DropDownload(ctx context.Context, v domain.Vault, path string) error {
	return call(ctx, p, "lease.dropDownload", func(client numenv1connect.FileProviderServiceClient) error {
		answer, err := client.DropDownload(ctx, connect.NewRequest(&v1.FileProviderServiceDropDownloadRequest{VaultId: string(v.ID), Path: path}))
		if err != nil {
			return err
		}
		return readDropError(answer.Msg.GetError(), answer.Msg.GetDetail(), answer.Msg.GetParams())
	})
}

func readDropError(code v1.ErrorCode, detail string, params map[string]string) error {
	switch code {
	case v1.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return nil
	case v1.ErrorCode_ERROR_CODE_CHANGED:
		if detail == "" {
			detail = "the file has changes that are not sent"
		}
		return errorparams.NewError(connect.CodeFailedPrecondition, detail, params)
	case v1.ErrorCode_ERROR_CODE_NOT_FOUND:
		if detail == "" {
			detail = "file not found"
		}
		return errorparams.NewError(connect.CodeNotFound, detail, params)
	case v1.ErrorCode_ERROR_CODE_UNAVAILABLE:
		if detail == "" {
			detail = "service unavailable"
		}
		return errorparams.NewError(connect.CodeUnavailable, detail, params)
	default:
		if detail == "" {
			detail = code.String()
		}
		return errorparams.NewError(connect.CodeFailedPrecondition, detail, params)
	}
}

// GetDownloadProgress asks the plugin how far the download of the file at path has come.
func (p *Provider) GetDownloadProgress(ctx context.Context, v domain.Vault, path string) (vaultdomain.DownloadProgress, error) {
	var progress vaultdomain.DownloadProgress
	err := call(ctx, p, "lease.getFetchProgress", func(client numenv1connect.FileProviderServiceClient) error {
		answer, err := client.GetDownloadProgress(ctx, connect.NewRequest(&v1.FileProviderServiceGetDownloadProgressRequest{VaultId: string(v.ID), Path: path}))
		if err != nil {
			return err
		}
		progress = vaultdomain.DownloadProgress{IsKnown: answer.Msg.GetIsKnown(), BytesDone: answer.Msg.GetBytesDone(), BytesTotal: answer.Msg.GetBytesTotal()}
		return nil
	})
	return progress, err
}

func call(ctx context.Context, p *Provider, why string, run func(numenv1connect.FileProviderServiceClient) error) error {
	found, err := p.plugins.ResolveCapability(bridge.CapabilityFilesProvider)
	if err != nil {
		return err
	}
	client, lease, err := bridge.Open(ctx, p.activator, found.Manifest.ID, plugin.Purpose{Text: why}, numenv1connect.NewFileProviderServiceClient)
	if err != nil {
		return err
	}
	defer lease.Release()
	return run(client)
}
