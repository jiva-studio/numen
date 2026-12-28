package stacktest

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func (s *Session) OpenBlob(t *testing.T, vaultKey [32]byte, revision *syncv1.Revision) []byte {
	t.Helper()
	plain, isFound := s.FindBlob(t, vaultKey, revision)
	if !isFound {
		t.Fatal("the blob of the revision is not on the server")
	}
	return plain
}

func (s *Session) FindBlob(t *testing.T, vaultKey [32]byte, revision *syncv1.Revision) ([]byte, bool) {
	t.Helper()
	meta := OpenMeta(t, vaultKey, revision)
	location, isFound := s.findBlob(t, revision)
	if !isFound {
		return nil, false
	}
	blob, err := s.Cloud.GetBlobPart(t.Context(), location, 0, checkedint.ClampUint64ToInt64(revision.GetBlobSize()))
	if err != nil {
		// A newer revision can replace the blob between the answer with its URL and the download.
		if _, isFound := s.findBlob(t, revision); !isFound {
			return nil, false
		}
		t.Fatal(err)
	}
	plain, err := blobcipher.NewCodec().Open([32]byte(meta.Key), [16]byte(revision.GetFileId()), blob)
	if err != nil {
		t.Fatalf("the blob does not open with the key of its metadata: %v", err)
	}
	return plain, true
}

func (s *Session) findBlob(t *testing.T, revision *syncv1.Revision) (transfer.BlobLocation, bool) {
	t.Helper()
	downloads, err := s.Cloud.GetBlobUrls(t.Context(), revision.GetVaultId(), [][]byte{revision.GetBlobId()})
	if err != nil {
		t.Fatal(err)
	}
	if len(downloads) != 1 {
		t.Fatalf("downloads = %v, want one", downloads)
	}
	return transfer.BlobLocation{
		BlobID: downloads[0].GetBlobId(), IsFound: downloads[0].GetFound(), URL: downloads[0].GetUrl(), ExpiresAt: time.Unix(downloads[0].GetExpiresAt(), 0),
	}, downloads[0].GetFound()
}
