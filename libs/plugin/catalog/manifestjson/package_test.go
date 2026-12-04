package manifestjson_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func listFolderIssues(t *testing.T, data, dir string) []string {
	t.Helper()
	issues, err := manifestjson.ListIssues([]byte(data), dir)
	if err != nil {
		t.Fatal(err)
	}
	return issues
}

func TestListIssuesAcceptsTheBuiltFilesOrTheirSources(t *testing.T) {
	tides := `{"id":"org.example.tides","name":"Tides","version":"1.0.0","backend": {"entrypoint": "bin/tides"},"frontend": {}}`
	dir := t.TempDir()
	joined := strings.Join(listFolderIssues(t, tides, dir), "\n")
	if !strings.Contains(joined, "backend entrypoint") || !strings.Contains(joined, "frontend bundle") {
		t.Fatalf("issues of an empty folder: %s", joined)
	}

	for path, text := range map[string]string{"backend/main.go": "package main", "frontend/index.ts": "export {}"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if issues := listFolderIssues(t, tides, dir); len(issues) != 0 {
		t.Fatalf("issues of a folder with the sources: %v", issues)
	}
}

func TestListIssuesAsksNoFileOfABlankEntrypoint(t *testing.T) {
	issues := listFolderIssues(t, `{"id":"org.example.tides","name":"Tides","version":"1.0.0","backend":{"entrypoint":"   "}}`, t.TempDir())
	if slices.ContainsFunc(issues, func(issue string) bool { return strings.Contains(issue, "does not exist") }) {
		t.Fatalf("issues = %v, want no missing file", issues)
	}

	themeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(themeDir, "day.css"), []byte(":root{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	themeIssues := listFolderIssues(t, `{"id":"org.example.tides","name":"Tides","version":"1.0.0",
		"contributes":{"themes":[{"id":"day","name":"Day","file":"day.css"},{"id":"night","name":"Night","file":"night.css"}]}}`, themeDir)
	if len(themeIssues) != 1 || !strings.Contains(themeIssues[0], `theme "night"`) {
		t.Fatalf("theme issues = %v, want missing night theme", themeIssues)
	}
}

func TestListIssuesListsTheRulesBeforeTheFolder(t *testing.T) {
	issues := listFolderIssues(t, `{"id":"tides","name":"Tides","version":"1.0.0","frontend":{}}`, t.TempDir())
	if len(issues) != 2 || !strings.Contains(issues[0], "plugin id must be reverse-DNS") || !strings.Contains(issues[1], "frontend bundle") {
		t.Fatalf("issues = %v, want the id, then the bundle", issues)
	}
}

func TestListIssuesRefusesJSONThatIsNoManifest(t *testing.T) {
	if _, err := manifestjson.ListIssues([]byte(`{"id":`), t.TempDir()); err == nil {
		t.Fatal("ListIssues accepted broken JSON")
	}
}
