package vault

import (
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// EnsureRegistered has a folder on the list of vaults: the vault it already is, or the one it is
// added as.
type EnsureRegistered struct {
	identity vaultport.VaultIdentity
	lookup   vaultport.VaultLookup
	adder    Add
	recorder vaultport.VaultRecorder
}

// NewEnsureRegistered is what a folder is named and looked up by, what adds it where it is not on
// the list, and what records the vault opened last.
func NewEnsureRegistered(
	identity vaultport.VaultIdentity, lookup vaultport.VaultLookup, adder Add, recorder vaultport.VaultRecorder,
) EnsureRegistered {
	return EnsureRegistered{identity: identity, lookup: lookup, adder: adder, recorder: recorder}
}

// Execute returns the vault the folder at root is on the list as. A vault that is already there is returned as
// it is; otherwise the folder is added under name, and it is recorded as the vault opened last when
// isRecordedOpened is set.
func (u EnsureRegistered) Execute(root, name string, isRecordedOpened bool) (domain.Vault, error) {
	named := u.identity.GetName(root)
	found, isFound, err := u.lookup.FindVault(named)
	if err != nil {
		return domain.Vault{}, err
	}
	if isFound {
		return found, nil
	}
	added, err := u.adder.Execute(named, name)
	if err != nil {
		return domain.Vault{}, err
	}
	if isRecordedOpened {
		if err := u.recorder.RecordOpened(added.ID); err != nil {
			return domain.Vault{}, err
		}
	}
	return added, nil
}
