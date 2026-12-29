package syncvaulttest

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// Internal finds the changes set in the declared files of the service folder.
type Internal struct {
	Changes transfer.InternalChanges
	Err     error
}

func (f *Internal) Execute(context.Context, domain.VaultID, []transfer.FileRecord) (transfer.InternalChanges, error) {
	return f.Changes, f.Err
}
