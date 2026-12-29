package ports

import (
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

// OpenedVault is a synced vault ready for a pass: the authors whose revisions it trusts and its shares.
type OpenedVault struct {
	Authors trust.Authors
	Shares  []share.Root
}

// LocalChanges is what changed in a vault on this device: the records of its synced files, the files whose content
// changed, the moves and the removals, and the files whose body the storage rejected before.
type LocalChanges struct {
	Records     []transfer.FileRecord
	Changes     []transfer.Change
	Scan        transfer.Scan
	Internal    transfer.InternalChanges
	InternalErr error
	Failures    []vaultlink.UploadFailure
}

// PushInput is the vault the pushes of a pass send, the shares whose keys seal its files, and its files in conflict,
// which wait. IsSettlingListed sends the notes written less than ten seconds ago and the removals waiting out
// their delay too, as the last pass before the sync stops does. IsUnreadableRefused is that of transfer.ScanMode, for
// the check of unsent changes.
type PushInput struct {
	VaultID             domain.VaultID
	Shares              []share.Root
	Conflicts           []string
	IsSettlingListed    bool
	IsUnreadableRefused bool
}

// PushResult is what the pushes of a pass learned: the shares of the vault, read again when the server refused a
// revision sealed under an old key; whether the pushes had changes to send and whether the server accepted any;
// whether the server answered that the vault changed under them, so a pull is due; how many files the server did not
// take because their names match other names; and the files whose body the storage rejected.
type PushResult struct {
	Shares      []share.Root
	IsSent      bool
	IsAccepted  bool
	IsRetry     bool
	Clashes     int
	Failures    []vaultlink.UploadFailure
	InternalErr error
}

// PassFindings is what a pass found to warn of. The server tells the clashes in its answers to commits, so a pass
// whose changes stay unsent does not know them, IsClashKnown is false, and their warning stays as it is.
type PassFindings struct {
	Conflicts    int
	Unverified   int
	Clashes      int
	IsClashKnown bool
	Failures     []vaultlink.UploadFailure
}

// RecoveryTarget is the vault a recovery sends files to again: its local id, the synced vault with its keys, its
// shares, and the records of its files, which the sends keep in step with what the server committed.
type RecoveryTarget struct {
	VaultID domain.VaultID
	Vault   transfer.Vault
	Shares  []share.Root
	Records *transfer.Table
}

// LimitedPass is the vault and error of a pass the server refused to keep its limits.
type LimitedPass struct {
	Vault domain.Vault
	Err   error
}

// PassOutcome is what one pass over one vault found: whether it failed, whether the server refused its writes,
// whether it succeeded over a connected vault, the wait the server named when it limited calls, and the pass the server
// limited.
type PassOutcome struct {
	IsFailed    bool
	IsRefused   bool
	IsConnected bool
	RetryAfter  time.Duration
	Limited     *LimitedPass
}

// VaultKeyState is how the newest key of a vault stands to the epoch of the account keys in the chain: IsChanged when
// the rotation gave the vault a newer key, IsPending while its newest key is still of an earlier epoch.
type VaultKeyState struct {
	IsChanged bool
	IsPending bool
}
