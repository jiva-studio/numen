package host

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// VaultData is one set of files of the service folder that the core or a plugin declares as data of the vault.
type VaultData struct {
	Owner       string
	ID          string
	Title       string
	Description string
	Mask        string
	Files       []domain.FileStat
}

// ListVaultData returns every declared entry, also one without files, with the files of each. The file calls of
// this client read and write those files. Only a vault provider may call it.
func (c *FileClient) ListVaultData(ctx context.Context) ([]VaultData, error) {
	res, err := c.files.ListVaultData(ctx, request(c.vault, &v1.ListVaultDataRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make([]VaultData, 0, len(res.Msg.GetEntries()))
	for _, one := range res.Msg.GetEntries() {
		entry := VaultData{
			Owner: one.GetOwner(), ID: one.GetId(), Title: one.GetTitle(), Description: one.GetDescription(), Mask: one.GetMask(),
		}
		for _, file := range one.GetFiles() {
			entry.Files = append(entry.Files, readFileStat(file))
		}
		out = append(out, entry)
	}
	return out, nil
}
