package host

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// StoreClient works the plugin's folder through HostStoreService.
type StoreClient struct {
	rpc   numenv1connect.HostStoreServiceClient
	vault string
}

var (
	_ StoreReader = (*StoreClient)(nil)
	_ StoreWriter = (*StoreClient)(nil)
)

// NewStoreClientFromEnv connects to the host the process was started for. It returns hostcall.ErrNoHost
// where the host named none.
func NewStoreClientFromEnv() (*StoreClient, error) {
	addr, err := hostcall.ReadEnv()
	if err != nil {
		return nil, err
	}
	return NewStoreClient(addr), nil
}

func NewStoreClient(endpoint hostcall.Endpoint) *StoreClient {
	return newStoreClientOver(transport.GetHTTPClient(), endpoint)
}

func newStoreClientOver(httpClient connect.HTTPClient, endpoint hostcall.Endpoint) *StoreClient {
	return &StoreClient{rpc: numenv1connect.NewHostStoreServiceClient(httpClient, endpoint.BaseURL, transport.BuildOptions(endpoint)...)}
}

// With returns the folder in the vault with the given identity, used as the shown vault is. A call on
// it returns ErrUnknownVault when the installation has no such vault.
func (c *StoreClient) With(id domain.VaultID) *StoreClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func newStoreRequest[T any](c *StoreClient, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if c.vault != "" {
		req.Header().Set(vaultHeader, c.vault)
	}
	return req
}

func readStoreError(code v1.ErrorCode) error {
	switch code {
	case v1.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return nil
	case v1.ErrorCode_ERROR_CODE_NO_VAULT:
		return ErrNoVault
	case v1.ErrorCode_ERROR_CODE_NOT_FOUND:
		return ErrNotExist
	case v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT:
		return ErrOutside
	case v1.ErrorCode_ERROR_CODE_LOCKED:
		return ErrLockedByAnother
	default:
		return fmt.Errorf("host: rejected with code %s", code)
	}
}

// InvalidateEntry asks the owner's dependents to forget one entry in the bound vault.
func (c *StoreClient) InvalidateEntry(ctx context.Context, entryID string) error {
	req := newStoreRequest(c, &v1.InvalidateStoreEntryRequest{EntryId: entryID})
	if _, err := c.rpc.InvalidateStoreEntry(ctx, req); err != nil {
		return readError(err)
	}
	return nil
}

func (c *StoreClient) Read(ctx context.Context, name string) ([]byte, error) {
	res, err := c.rpc.ReadStoreFile(ctx, newStoreRequest(c, &v1.ReadStoreFileRequest{Name: name}))
	if err != nil {
		return nil, readError(err)
	}
	if err := readStoreError(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return res.Msg.GetContent(), nil
}

func (c *StoreClient) Append(ctx context.Context, name string, content []byte) error {
	res, err := c.rpc.AppendStoreFile(ctx, newStoreRequest(c, &v1.AppendStoreFileRequest{Name: name, Content: content}))
	if err != nil {
		return readError(err)
	}
	return readStoreError(res.Msg.GetError())
}

func (c *StoreClient) List(ctx context.Context) ([]StoreFile, error) {
	res, err := c.rpc.ListStoreFiles(ctx, newStoreRequest(c, &v1.ListStoreFilesRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if err := readStoreError(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make([]StoreFile, 0, len(res.Msg.GetFiles()))
	for _, one := range res.Msg.GetFiles() {
		out = append(out, StoreFile{Name: one.GetName(), Size: one.GetSize()})
	}
	return out, nil
}

func (c *StoreClient) Write(ctx context.Context, name string, content []byte) error {
	res, err := c.rpc.WriteStoreFile(ctx, newStoreRequest(c, &v1.WriteStoreFileRequest{Name: name, Content: content}))
	if err != nil {
		return readError(err)
	}
	return readStoreError(res.Msg.GetError())
}

func (c *StoreClient) Delete(ctx context.Context, name string) error {
	res, err := c.rpc.DeleteStoreFile(ctx, newStoreRequest(c, &v1.DeleteStoreFileRequest{Name: name}))
	if err != nil {
		return readError(err)
	}
	return readStoreError(res.Msg.GetError())
}

func (c *StoreClient) Rename(ctx context.Context, from, to string) error {
	res, err := c.rpc.RenameStoreFile(ctx, newStoreRequest(c, &v1.RenameStoreFileRequest{From: from, To: to}))
	if err != nil {
		return readError(err)
	}
	return readStoreError(res.Msg.GetError())
}
