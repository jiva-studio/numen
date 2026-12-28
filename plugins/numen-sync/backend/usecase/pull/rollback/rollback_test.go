package rollback

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

func newWaitingFile() (*Detector, transfer.FileRecord) {
	record := transfer.FileRecord{FileID: []byte("guide-file-id-01"), Path: "Guide.pdf", HeadRev: []byte("lost head"), Version: 3}
	waiting := restore.UnrestoredFile{FileID: record.FileID, Path: record.Path, HeadRev: record.HeadRev, ServerRev: []byte("server head"), ServerVersion: 1}
	return New(&vaultlink.Link{}, []restore.UnrestoredFile{waiting}), record
}

func TestDetector_ComparesAFileTheServerLostWithTheHeadOfTheServer(t *testing.T) {
	detector, record := newWaitingFile()
	tests := []struct {
		name        string
		version     uint64
		isRegressed bool
	}{
		{name: "sent again above the head of the server and below the lost head", version: 2, isRegressed: false},
		{name: "the version of the head of the server", version: 1, isRegressed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detector.IsRegressed(&note.Revision{FileID: record.FileID, FileVersion: tt.version}, record, true); got != tt.isRegressed {
				t.Errorf("IsRegressed = %v, want %v", got, tt.isRegressed)
			}
		})
	}
}

func TestDetector_KnowsTheHeadOfTheServerOfAFileTheServerLost(t *testing.T) {
	detector, record := newWaitingFile()

	for id, want := range map[string]bool{"lost head": true, "server head": true, "another head": false} {
		if got := detector.IsKnownHead(&note.StoredRevision{ID: []byte(id)}, record, true); got != want {
			t.Errorf("IsKnownHead(%s) = %v, want %v", id, got, want)
		}
	}
}
