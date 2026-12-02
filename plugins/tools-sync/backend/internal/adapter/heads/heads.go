// Package heads lists the heads of the live notes of a synced vault the way a pull verifies them.
package heads

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const keySize = 32

// errUnknownRemoteVault means the account has no synced vault of the id.
var errUnknownRemoteVault = errors.New("the account has no such synced vault")

// Deps are what the adapter needs.
type Deps struct {
	Catalog        ports.CatalogAccess
	Chain          ports.Chain
	Revisions      ports.RevisionReader
	Crypto         ports.Crypto
	Identity       ports.Identity
	CatalogFormat  vaultlink.CatalogFormat
	RevisionFormat note.RevisionFormat
}

// Heads reads the heads of a synced vault from the server.
type Heads struct{ deps Deps }

// New returns the adapter over the dependencies.
func New(deps Deps) *Heads { return &Heads{deps: deps} }

// ListHeads reads every page from the first revision, checks each page and each revision like a pull and returns the live ones. A
// revision that does not verify is left out.
func (h *Heads) ListHeads(ctx context.Context, remoteID string) ([]ports.Head, error) {
	vaultID, err := hex.DecodeString(remoteID)
	if err != nil {
		return nil, errUnknownRemoteVault
	}
	authors, err := h.getAuthors(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := h.getKeys(ctx, vaultID, authors)
	if err != nil {
		return nil, err
	}
	var listed []ports.Head
	for pages, since := 1, uint64(0); ; pages++ {
		page, err := h.deps.Revisions.GetPage(ctx, vaultID, since, 0)
		if err != nil {
			return nil, err
		}
		listed = h.appendHeads(listed, page.Changes, vaultID, keys, authors)
		if err := h.deps.RevisionFormat.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return nil, err
		}
		if !page.HasMore {
			return listed, nil
		}
		since = page.NextSeq
	}
}

func (h *Heads) appendHeads(listed []ports.Head, changes []*note.StoredRevision, vaultID []byte, keys map[uint32][keySize]byte, authors trust.Authors) []ports.Head {
	for _, stored := range changes {
		if stored == nil || stored.Revision == nil || stored.Revision.IsDeleted {
			continue
		}
		key, isKnown := keys[stored.Revision.Epoch]
		if !isKnown {
			continue
		}
		meta, err := note.OpenStoredRevision(key, stored, vaultID, authors.IsTrusted, h.deps.RevisionFormat)
		if err != nil {
			continue
		}
		listed = append(listed, ports.Head{Path: meta.Path, Hash: meta.Hash})
	}
	return listed
}

func (h *Heads) getAuthors(ctx context.Context) (trust.Authors, error) {
	own, err := h.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := h.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

func (h *Heads) getKeys(ctx context.Context, vaultID []byte, authors trust.Authors) (map[uint32][keySize]byte, error) {
	entries, err := h.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return nil, err
	}
	if err := vaultlink.CheckCatalog(entries, authors, h.deps.CatalogFormat); err != nil {
		return nil, err
	}
	var last *vaultlink.CatalogEntry
	for _, entry := range entries {
		if string(entry.VaultID) == string(vaultID) {
			last = entry
		}
	}
	if last == nil {
		return nil, errUnknownRemoteVault
	}
	plain, err := h.deps.Crypto.OpenData(ctx, vaultlink.GetCatalogContext(vaultID, last.Version), last.EncryptedBody)
	if err != nil {
		return nil, fmt.Errorf("open the body of catalog entry %d: %w", last.Version, err)
	}
	body, err := vaultlink.ParseCatalogBody(plain)
	if err != nil {
		return nil, err
	}
	keys := map[uint32][keySize]byte{}
	for _, one := range body.GetKeys() {
		if len(one.Key) != keySize {
			return nil, errUnknownRemoteVault
		}
		keys[one.Epoch] = [keySize]byte(one.Key)
	}
	return keys, nil
}
