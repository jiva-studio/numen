package core_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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

	status, answer := p.send(t, "/md.numen.tools.taxonomy/GetTagMap", map[string]any{}, true)
	if status != http.StatusOK {
		t.Fatalf("GetTagMap answered %d: %s", status, answer)
	}
	var got struct {
		Tags map[string][]string `json:"tags"`
	}
	if err := json.Unmarshal(answer, &got); err != nil {
		t.Fatalf("GetTagMap answered %q: %v", answer, err)
	}
	if lisbon := got.Tags["Lisbon.md"]; !slices.Equal(lisbon, []string{"travel", "spring"}) && !slices.Equal(lisbon, []string{"spring", "travel"}) {
		t.Errorf("the tags of Lisbon.md are %v, want travel and spring", lisbon)
	}
	if packing := got.Tags["Packing.md"]; !slices.Equal(packing, []string{"travel"}) {
		t.Errorf("the tags of Packing.md are %v, want travel", packing)
	}
	if untagged, ok := got.Tags["Untagged.md"]; ok && len(untagged) > 0 {
		t.Errorf("Untagged.md has the tags %v", untagged)
	}
}

func TestThePhoneRefusesTheTagsWithoutTheToken(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	if status, _ := p.send(t, "/md.numen.tools.taxonomy/GetTagMap", map[string]any{}, false); status != http.StatusUnauthorized {
		t.Errorf("GetTagMap without the token answered %d, want %d", status, http.StatusUnauthorized)
	}
}
