package stacktest

import (
	"io"
	"net/http"
	"testing"
)

func (s *Session) ReadBlob(t *testing.T, vaultID, blobID []byte) []byte {
	t.Helper()
	address := s.getBlobURL(t, vaultID, blobID)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("read the blob: status %d, error %v", response.StatusCode, err)
	}
	return body
}

func (s *Session) ReadStoredBlobs(t *testing.T) []byte {
	t.Helper()
	var stored []byte
	seen := map[string]bool{}
	for _, entry := range s.ReadCatalog(t) {
		if seen[string(entry.GetVaultId())] {
			continue
		}
		seen[string(entry.GetVaultId())] = true
		for _, head := range s.ReadChanges(t, entry.GetVaultId()) {
			if blobID := head.GetRevision().GetBlobId(); len(blobID) > 0 && !head.GetRevision().GetDeleted() {
				stored = append(stored, s.ReadBlob(t, entry.GetVaultId(), blobID)...)
			}
		}
	}
	return stored
}

func (s *Session) getBlobURL(t *testing.T, vaultID, blobID []byte) string {
	t.Helper()
	downloads, err := s.Cloud.GetBlobUrls(t.Context(), vaultID, [][]byte{blobID})
	if err != nil || len(downloads) != 1 || !downloads[0].GetFound() {
		t.Fatalf("get the address of the blob: %v, %v", downloads, err)
	}
	return downloads[0].GetUrl()
}
