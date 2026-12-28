package stacktest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

func (s *Session) NewCatalogEntry(t *testing.T, prev *syncv1.CatalogEntry, vaultID []byte, isCreating bool, body []byte) *syncv1.CatalogEntry {
	t.Helper()
	entry := &syncv1.CatalogEntry{Version: 1, VaultId: vaultID, CreatesVault: isCreating, EncBody: body}
	if prev != nil {
		id := syncprotocol.GetCatalogEntryID(prev)
		entry.Version, entry.PrevHash = prev.GetVersion()+1, id[:]
	}
	s.SignCatalogEntry(t, entry)
	return entry
}

func (s *Session) SignCatalogEntry(t *testing.T, entry *syncv1.CatalogEntry) {
	t.Helper()
	entry.AuthorDeviceSignKey = s.GetDeviceSignKey(t)
	signature, err := s.Identity.SignAsDevice(t.Context(), syncprotocol.GetCatalogEntryMessage(entry))
	if err != nil {
		t.Fatal(err)
	}
	entry.Signature = signature
}
