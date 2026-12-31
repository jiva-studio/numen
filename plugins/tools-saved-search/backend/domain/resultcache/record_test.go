package resultcache_test

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
)

func TestGetFileNameUsesTheNoteID(t *testing.T) {
	if got := resultcache.GetFileName("01JCX6Q4ZB3W8N2V7T5R9K1M0P", "Harbor/Gale.md"); got != "01JCX6Q4ZB3W8N2V7T5R9K1M0P.json" {
		t.Errorf("GetFileName = %q, want the id with .json", got)
	}
}

func TestGetFileNameOfANoteWithoutIDHashesThePath(t *testing.T) {
	sum := sha256.Sum256([]byte("Harbor/Gale.md"))
	want := "path-" + hex.EncodeToString(sum[:])[:16] + ".json"

	if got := resultcache.GetFileName("", "Harbor/Gale.md"); got != want {
		t.Errorf("GetFileName = %q, want %q", got, want)
	}
	for _, id := range []string{".private", "a/b", "a\\b", "a:b", "a\x00b"} {
		if got := resultcache.GetFileName(id, "Harbor/Gale.md"); got != want {
			t.Errorf("GetFileName(%q) = %q, want %q", id, got, want)
		}
	}
	if resultcache.GetFileName("", "Harbor/Calm.md") == want {
		t.Error("two paths give one file name")
	}
}

func TestHashTextIsTheSHA256OfTheText(t *testing.T) {
	sum := sha256.Sum256([]byte("winter storms"))

	if got := resultcache.HashText("winter storms"); got != hex.EncodeToString(sum[:]) {
		t.Errorf("HashText = %q, want the hex SHA-256", got)
	}
}
