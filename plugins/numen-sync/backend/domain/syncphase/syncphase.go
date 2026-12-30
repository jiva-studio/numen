// Package syncphase names how far the sync of a vault is, and orders what a vault and its device can be in at once.
package syncphase

// Phase is the one state of the sync that a vault, or all the vaults of a device together, is shown in.
type Phase string

const (
	// None is a vault this device does not sync, or a device that syncs none.
	None Phase = "none"
	// NotSyncing is a sync that an error stops.
	NotSyncing Phase = "notSyncing"
	// Waiting is a sync server that does not answer.
	Waiting Phase = "waiting"
	// UpdatingKey is a vault that holds its changes until it has its new key.
	UpdatingKey Phase = "updatingKey"
	// Paused is a vault whose removals wait for an answer.
	Paused Phase = "paused"
	// Conflict is a vault that needs attention: files changed on two devices, or a state that cannot be read.
	Conflict Phase = "conflict"
	// Syncing is a vault whose files move.
	Syncing Phase = "syncing"
	// Synced is a vault with nothing to do.
	Synced Phase = "synced"
)

// Device is the state of the sync of a device. IsChosen is whether the person chose Numen Sync on it; the server is not
// asked while it is false. StopReason is the text of the error that stops the sync, as a key of the locale files, empty
// while none does, and Params the values of its parameters.
// SubscriptionChanges and CatalogChanges are zero when HasIdentity is false.
type Device struct {
	HasIdentity         bool
	IsChosen            bool
	IsReachable         bool
	StopReason          string
	Params              map[string]string
	SubscriptionChanges uint64
	CatalogChanges      uint64
}

// Failure is why a pass over a vault failed, Text as a key of the locale files with its Params; empty when it did not fail.
type Failure struct {
	Text   string
	Params map[string]string
}

// Vault is what a synced vault is in, several at once.
type Vault struct {
	IsKeyPending   bool
	IsPaused       bool
	NeedsAttention bool
	IsSyncing      bool
}

// GetPhase returns the first phase, in the order of the cases, that the device or one of its synced vaults is in. A device
// that did not choose Numen Sync and syncs no vault is in None.
func GetPhase(device Device, vaults ...Vault) Phase {
	all := joinVaults(vaults)
	switch {
	case !device.IsChosen && len(vaults) == 0:
		return None
	case device.StopReason != "":
		return NotSyncing
	case !device.IsReachable:
		return Waiting
	case all.IsKeyPending:
		return UpdatingKey
	case all.IsPaused:
		return Paused
	case all.NeedsAttention:
		return Conflict
	case all.IsSyncing:
		return Syncing
	default:
		return Synced
	}
}

func joinVaults(vaults []Vault) Vault {
	all := Vault{IsKeyPending: false, IsPaused: false, NeedsAttention: false, IsSyncing: false}
	for _, one := range vaults {
		all.IsKeyPending = all.IsKeyPending || one.IsKeyPending
		all.IsPaused = all.IsPaused || one.IsPaused
		all.NeedsAttention = all.NeedsAttention || one.NeedsAttention
		all.IsSyncing = all.IsSyncing || one.IsSyncing
	}
	return all
}
