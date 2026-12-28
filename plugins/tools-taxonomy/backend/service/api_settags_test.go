package service_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/api"
)

const tagsFixtureDir = "../../testdata/api"

func newHarborNotes() map[string]any {
	return map[string]any{
		"notes/Quay.md": []any{"Port", "Sea"}, "notes/Dock.md": []any{"Port", "Sea", "Quay"}, "notes/Pier.md": nil,
	}
}

func readTagsFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(tagsFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func isSameJSON(t *testing.T, got, want []byte) bool {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		return false
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(gotValue, wantValue)
}

func TestGetTagsAnswersEveryTagOfTheVaultWithItsCount(t *testing.T) {
	web := newPlugin(t, newHarborNotes()).serve(t)

	status, body := postWithVault(t, web, api.MethodGetTags, "garden", string(readTagsFixture(t, "GetTags.request.json")))

	if status != http.StatusOK || !isSameJSON(t, body, readTagsFixture(t, "GetTags.response.json")) {
		t.Errorf("GetTags = %d %s, want 200 and the fixture GetTags.response.json", status, body)
	}
}

func TestSetTagsWritesTheTagsToTheNoteAndAnswersWithTheTagsItHasNow(t *testing.T) {
	p := newPlugin(t, newHarborNotes())
	web := p.serve(t)

	status, body := postWithVault(t, web, api.MethodSetTags, "garden", string(readTagsFixture(t, "SetTags.request.json")))

	if status != http.StatusOK || !isSameJSON(t, body, readTagsFixture(t, "SetTags.response.json")) {
		t.Errorf("SetTags = %d %s, want 200 and the fixture SetTags.response.json", status, body)
	}
	want := []host.FrontmatterWrite{{Path: "notes/Pier.md", Values: map[string]any{"tags": []string{"Port", "Sea"}}}}
	if !reflect.DeepEqual(p.vault.Writes, want) {
		t.Errorf("the host got %+v, want %+v", p.vault.Writes, want)
	}
	if _, list := postWithVault(t, web, api.MethodGetTags, "garden", "{}"); !strings.Contains(string(list), `"recent":["Sea","Port"]`) {
		t.Errorf("GetTags = %s, want Sea and Port as the recent tags", list)
	}
}

func TestSetTagsReportsAnErrorForANoteItCannotWrite(t *testing.T) {
	p := newPlugin(t, newHarborNotes())
	p.vault.Refused["notes/Pier.md"] = errors.New("disk full")

	status, body := postWithVault(t, p.serve(t), api.MethodSetTags, "garden", `{"paths":["notes/Pier.md"],"toggles":["Port"]}`)

	if want := `{"notes":[{"path":"notes/Pier.md","tags":[],"error":"error.internal"}]}`; status != http.StatusOK || !isSameJSON(t, body, []byte(want)) {
		t.Errorf("SetTags = %d %s, want %s", status, body, want)
	}
}
