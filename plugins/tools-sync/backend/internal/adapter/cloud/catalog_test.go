package cloud_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

type catalogRecorder struct {
	appended *syncv1.CatalogEntry
}

func (c *catalogRecorder) GetCatalog(context.Context, uint64) ([]*syncv1.CatalogEntry, error) {
	return nil, nil
}

func (c *catalogRecorder) AppendCatalogEntry(_ context.Context, entry *syncv1.CatalogEntry) (*syncv1.AppendCatalogEntryResponse, error) {
	c.appended = entry
	return &syncv1.AppendCatalogEntryResponse{Committed: true}, nil
}

func TestReplayEntry_PreservesUnknownCatalogFields(t *testing.T) {
	entry := &syncv1.CatalogEntry{Version: 7, PrevHash: make([]byte, 32), VaultId: make([]byte, 16), AuthorDeviceSignKey: make([]byte, 32), Signature: make([]byte, 64)}
	entry.ProtoReflect().SetUnknown([]byte{0xa0, 0x06, 0x2a})
	stored, err := syncprotocol.EncodeCatalogEntry(entry)
	if err != nil {
		t.Fatal(err)
	}
	codec := cloud.CatalogFormat{}
	decoded, err := codec.DecodeEntry(stored)
	if err != nil {
		t.Fatal(err)
	}
	recorder := &catalogRecorder{}
	isCommitted, version, err := cloud.NewCatalog(recorder, nil).ReplayEntry(t.Context(), decoded.StoredBytes)
	if err != nil || !isCommitted || version != entry.GetVersion() {
		t.Fatalf("ReplayEntry = %t, %d, %v", isCommitted, version, err)
	}
	got, err := syncprotocol.EncodeCatalogEntry(recorder.appended)
	if err != nil || !bytes.Equal(stored, got) {
		t.Fatalf("replayed bytes = %x, error = %v, want %x", got, err, stored)
	}
}
