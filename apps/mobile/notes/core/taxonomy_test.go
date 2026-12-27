package core_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestThePhoneServesTheTagsOfTheNotesToThePlex(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "vault")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	notes := map[string]string{
		"Lisbon.md":   "---\ntitle: Lisbon\ntags: [travel, spring]\n---\n\n# Lisbon\n",
		"Packing.md":  "---\ntitle: Packing\ntags:\n  - travel\n---\n\n# Packing\n",
		"Untagged.md": "# Untagged\n",
	}
	for name, text := range notes {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := startPhone(t, dir, newMemoryKeyVault())

	waitTagMap(t, p, map[string][]string{"Lisbon.md": {"travel", "spring"}, "Packing.md": {"travel"}})
}

func TestThePhoneRefusesTheTagsWithoutTheToken(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	if status, _ := p.send(t, "/md.numen.tools.taxonomy/GetTagMap", map[string]any{}, false); status != http.StatusUnauthorized {
		t.Errorf("GetTagMap without the token answered %d, want %d", status, http.StatusUnauthorized)
	}
}
