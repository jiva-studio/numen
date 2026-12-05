// Package vaultabsent shows the files of a registry beside the files of a vault.
package vaultabsent

import (
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// Readers opens the readers of an inner source and adds the absent files of each vault.
type Readers struct {
	inner    vaultport.VaultReaders
	absent   vaultport.AbsentFiles
	isServed func(provider string) bool
}

// NewReaders is the decorator over the inner readers and the registry.
func NewReaders(inner vaultport.VaultReaders, absent vaultport.AbsentFiles) Readers {
	return Readers{inner: inner, absent: absent}
}

// WithServing returns the readers that show an entry only while isServed says its provider can fill it: the
// plugin is installed and enabled and holds the conditions its backend requires. Without it every entry is shown.
func (r Readers) WithServing(isServed func(provider string) bool) Readers {
	r.isServed = isServed
	return r
}

// Open returns the reader of the vault with its absent files.
func (r Readers) Open(v domain.Vault) (vaultport.VaultReader, error) {
	opened, err := r.openReader(v)
	if err != nil {
		return nil, err
	}
	return opened, nil
}

func (r Readers) openReader(v domain.Vault) (reader, error) {
	inner, err := r.inner.Open(v)
	return reader{inner: inner, absent: r.absent, vault: v, isServed: r.isServed}, err
}

// Wrap returns the inner readers as they are where there is no registry, and the readers that list the
// registry's files where there is one, shown by the rule of isServed (see Readers.WithServing).
func Wrap(inner vaultport.VaultReaders, absent vaultport.AbsentFiles, isServed func(provider string) bool) vaultport.VaultReaders {
	if absent == nil {
		return inner
	}
	return NewReaders(inner, absent).WithServing(isServed)
}
