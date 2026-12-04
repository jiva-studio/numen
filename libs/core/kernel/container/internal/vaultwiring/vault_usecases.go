package vaultwiring

import "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"

// VaultUseCases covers the operations on the vaults an installation holds, and the vault's own tree.
type VaultUseCases struct {
	Change VaultListUseCases
	Tree   vault.Tree
}

// VaultListUseCases groups the use cases that add, rename, remove, unregister and erase a vault.
type VaultListUseCases struct {
	Add        vault.Add
	Rename     vault.Rename
	Remove     vault.Remove
	Unregister vault.Unregister
	Erase      vault.Erase
}
