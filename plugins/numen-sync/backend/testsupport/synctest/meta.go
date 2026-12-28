package synctest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func (c *Computer) OpenBlob(t *testing.T, vaultKey [32]byte, revision *syncv1.Revision) []byte {
	t.Helper()
	plain, isFound := c.FindBlob(t, vaultKey, revision)
	if !isFound {
		t.Fatal("the blob of the revision is not on the server")
	}
	return plain
}

func (c *Computer) FindBlob(t *testing.T, vaultKey [32]byte, revision *syncv1.Revision) ([]byte, bool) {
	t.Helper()
	meta := stacktest.OpenMeta(t, vaultKey, revision)
	url, isFound := c.findBlobURL(t, revision)
	if !isFound {
		return nil, false
	}
	blob, err := c.Cloud.GetBlob(t.Context(), url)
	if err != nil {
		// A newer revision can replace the blob between the answer with its URL and the download.
		if _, isFound := c.findBlobURL(t, revision); !isFound {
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

func (c *Computer) findBlobURL(t *testing.T, revision *syncv1.Revision) (string, bool) {
	t.Helper()
	downloads, err := c.Cloud.GetBlobUrls(t.Context(), revision.GetVaultId(), [][]byte{revision.GetBlobId()})
	if err != nil {
		t.Fatal(err)
	}
	if len(downloads) != 1 {
		t.Fatalf("downloads = %v, want one", downloads)
	}
	return downloads[0].GetUrl(), downloads[0].GetFound()
}
