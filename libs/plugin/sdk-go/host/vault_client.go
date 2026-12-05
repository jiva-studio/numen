package host

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// VaultClient calls VaultsService for the vaults of the installation, and HostVaultService for the
// index of a vault and the problems the checks find in it.
type VaultClient struct {
	vaults numenv1connect.HostVaultServiceClient
	list   numenv1connect.VaultsServiceClient
	vault  string
}

var (
	_ VaultSelector = (*VaultClient)(nil)
	_ VaultIndex    = (*VaultClient)(nil)
)

// With returns the client for the vault with the given identity.
func (c *VaultClient) With(id domain.VaultID) *VaultClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func (c *VaultClient) GetVault(ctx context.Context) (domain.Vault, error) {
	res, err := c.vaults.GetHostVault(ctx, request(c.vault, &v1.GetHostVaultRequest{}))
	if err != nil {
		return domain.Vault{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return domain.Vault{}, err
	}
	return domain.Vault{ID: domain.VaultID(res.Msg.GetId()), Name: res.Msg.GetName(), Path: res.Msg.GetPath()}, nil
}

func (c *VaultClient) ListParseProblems(ctx context.Context) ([]domain.VaultProblem, error) {
	res, err := c.vaults.ListParseProblems(ctx, request(c.vault, &v1.ListParseProblemsRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make([]domain.VaultProblem, 0, len(res.Msg.GetProblems()))
	for _, one := range res.Msg.GetProblems() {
		out = append(out, domain.VaultProblem{Path: one.GetPath(), Kind: domain.CheckParse, Detail: one.GetDetail()})
	}
	return out, nil
}

func (c *VaultClient) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	res, err := c.list.ListVaults(ctx, request(c.vault, &v1.ListVaultsRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	out := make([]domain.Vault, 0, len(res.Msg.GetVaults()))
	for _, one := range res.Msg.GetVaults() {
		out = append(out, domain.Vault{ID: domain.VaultID(one.GetId()), Name: one.GetName(), Path: one.GetPath()})
	}
	return out, nil
}

func (c *VaultClient) EnsureIndexed(ctx context.Context) (IndexState, error) {
	res, err := c.vaults.IndexVault(ctx, request(c.vault, &v1.IndexVaultRequest{}))
	if err != nil {
		return IndexState{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return IndexState{}, err
	}
	out := IndexState{Reason: res.Msg.GetReason()}
	switch res.Msg.GetState() {
	case v1.HostIndexState_HOST_INDEX_STATE_INDEXED:
		out.Status = Indexed
	case v1.HostIndexState_HOST_INDEX_STATE_INDEXING:
		out.Status = Indexing
	case v1.HostIndexState_HOST_INDEX_STATE_FAILED:
		out.Status = IndexFailed
	case v1.HostIndexState_HOST_INDEX_STATE_UNSPECIFIED:
	}
	return out, nil
}

func (c *VaultClient) WatchIndexChanges(ctx context.Context) (<-chan Move, error) {
	stream, err := c.vaults.WatchIndexChanges(ctx, request(c.vault, &v1.WatchIndexChangesRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if !stream.Receive() {
		closeErr := stream.Close()
		if err := stream.Err(); err != nil {
			return nil, errors.Join(readError(err), closeErr)
		}
		return nil, errors.Join(fmt.Errorf("host: the watch ended before it began"), closeErr)
	}
	moves := make(chan Move)
	go followStream(ctx, stream, moves, func(*v1.WatchIndexChangesResponse) Move { return Move{Err: nil} },
		func(err error) Move { return Move{Err: err} })
	return moves, nil
}
