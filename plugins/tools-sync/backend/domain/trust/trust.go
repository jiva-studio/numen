// Package trust decides which devices may author what Numen Sync reads: the devices of the account chain that
// extends the chain of this device.
package trust

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

var errUntrustedChain = errors.New("the account chain of the server does not extend or outrank the chain of this device")

// Authors are the devices of the account, read from its chain.
type Authors struct {
	chain identity.Chain
}

// NewAuthors returns the devices of the chain of the server, which must verify, have the root of the own chain
// and extend it. A chain that is a strict prefix of the own one is a server that went back: the devices of the own
// chain are returned.
func NewAuthors(own, stored []byte) (Authors, error) {
	ownChain, err := identity.ParseChain(own)
	if err != nil {
		return Authors{chain: identity.Chain{}}, fmt.Errorf("read the chain of this device: %w", err)
	}
	chain, err := identity.ParseChain(stored)
	if err != nil {
		return Authors{chain: identity.Chain{}}, fmt.Errorf("read the chain of the server: %w", err)
	}
	if !bytes.Equal(chain.Root().Sign, ownChain.Root().Sign) {
		return Authors{chain: identity.Chain{}}, errUntrustedChain
	}
	switch {
	case chain.IsExtensionOf(ownChain), chain.IsPreferredOver(ownChain):
	case ownChain.IsExtensionOf(chain):
		chain = ownChain
	default:
		return Authors{chain: identity.Chain{}}, errUntrustedChain
	}
	return Authors{chain: chain}, nil
}

// NewStoredAuthors returns the devices of the chain of the server, which must verify, have the root of the own chain and extend it or
// be a prefix of it. A revoke this device publishes is checked against the chain the server holds and extends it, so the device to
// revoke is still trusted there even when the own chain already holds the revoke.
func NewStoredAuthors(own, stored []byte) (Authors, error) {
	if _, err := NewAuthors(own, stored); err != nil {
		return Authors{chain: identity.Chain{}}, err
	}
	chain, err := identity.ParseChain(stored)
	if err != nil {
		return Authors{chain: identity.Chain{}}, fmt.Errorf("read the chain of the server: %w", err)
	}
	return Authors{chain: chain}, nil
}

// IsTrusted reports whether the key is the signing key of an active device of the account.
func (a Authors) IsTrusted(signKey []byte) bool {
	return a.chain.IsActiveDevice(signKey)
}

// IsTrustedAt reports whether the key may be the author of the entry of the log at the version with the id: an active
// device anywhere, a revoked device only up to the boundary its revoke recorded for the log.
func (a Authors) IsTrustedAt(signKey, log []byte, version uint64, entryID [32]byte) bool {
	return a.chain.IsTrustedAt(signKey, identity.LogPosition{Log: log, Version: version, Hash: entryID})
}

// GetCatalogLogID returns the id of the catalog of the account in a revoke boundary.
func GetCatalogLogID() []byte { return syncprotocol.GetCatalogLogID() }

// GetShareLogID names the log of the share in the boundaries a revoke records, the way the server names it.
func GetShareLogID(shareRootID []byte) []byte { return syncprotocol.GetShareLogID(shareRootID) }
