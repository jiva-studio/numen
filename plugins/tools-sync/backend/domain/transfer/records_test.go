package transfer

import "testing"

func TestIsMetadataOnly(t *testing.T) {
	rec := FileRecord{BlobID: []byte{1, 2}, BaseHash: "h1"}
	if !IsMetadataOnly(rec, []byte{1, 2}, "h1") {
		t.Errorf("IsMetadataOnly = false, want true")
	}
	if IsMetadataOnly(FileRecord{BlobID: nil, BaseHash: "h1"}, []byte{1, 2}, "h1") {
		t.Errorf("IsMetadataOnly(empty blob) = true, want false")
	}
	if IsMetadataOnly(rec, []byte{1, 2}, "h2") {
		t.Errorf("IsMetadataOnly(diff hash) = true, want false")
	}
}
