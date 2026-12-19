package identity

import (
	"context"

	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// DeviceName gives the name a device is listed under in the device chain.
type DeviceName interface {
	// GetInstanceName returns the human-readable name of this machine.
	GetInstanceName() string
}

// ChainStore keeps the device chain of this device in a file next to the key store entry.
type ChainStore interface {
	// Read returns the bytes of the chain, or identity.ErrNoChain when there is none.
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, chain []byte) error
	Delete(ctx context.Context) error
}

// UserCheck asks the person at this machine to pass the check of the system before the recovery words are shown:
// the password or Touch ID on macOS, Windows Hello on Windows. It returns identity.ErrUserCheckFailed when the
// check did not pass or was closed. A machine without such a check passes at once. reason completes the sentence the
// system starts with the name of the app: "Numen is trying to <reason>".
type UserCheck interface {
	CheckUser(ctx context.Context, reason string) error
}

// BackupSource reports whether the backup of the identity of a state is made.
type BackupSource interface {
	IsBackedUp(ctx context.Context, state identitylib.State) (bool, error)
}

// deviceBackup is the backup state this device knows alone: the backup is made once the record keeps no recovery words.
type deviceBackup struct{}

func (deviceBackup) IsBackedUp(_ context.Context, state identitylib.State) (bool, error) {
	return state.Record.Words == nil, nil
}

// noUserCheck passes at once, on a machine whose system has no check or whose window asks for it.
type noUserCheck struct{}

func (noUserCheck) CheckUser(context.Context, string) error { return nil }

// backupGuard is the check of the system before the recovery words are shown and the source of the backup state.
type backupGuard interface {
	UserCheck
	BackupSource
}

type backupPorts struct {
	UserCheck
	BackupSource
}
