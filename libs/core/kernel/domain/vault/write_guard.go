package vault

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// CheckWrite allows a write to an unmanaged vault, or by the plugin that manages it.
// The caller is the one WithCaller named; any other caller, the window included, gets ErrReadOnly.
func CheckWrite(ctx context.Context, v domain.Vault) error {
	if v.ManagedBy == "" || v.ManagedBy == getCaller(ctx) {
		return nil
	}
	return ErrReadOnly
}
