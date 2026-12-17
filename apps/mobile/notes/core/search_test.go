package core_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

// The phone finds a note by the words of its text, and the index follows a note that arrives after the start, as a
// synced note does.
func TestTheNotesAreFoundByTheirText(t *testing.T) {
	started := core.NewCore()
	dir := t.TempDir()
	vault := filepath.Join(dir, "vault")
	writeGraph(t, vault)
	if err := os.WriteFile(filepath.Join(vault, "Garden.md"), []byte("# Garden\n\nThe marigolds bloom along the fence.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	port, err := started.Start(dir)
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	t.Cleanup(func() {
		http.DefaultClient.CloseIdleConnections()
		if err := started.Stop(); err != nil {
			t.Error(err)
		}
	})

	findPaths := func(ctx context.Context, query string) []string {
		answer := askCore(ctx, t, started, port, "SearchService", "SearchText", map[string]any{"query": query, "mode": "SEARCH_MODE_WORDS"})
		var paths []string
		if results, hasResults := answer["results"]; hasResults && results != nil {
			for _, result := range asList(t, results) {
				paths = append(paths, asString(t, asMap(t, result)["path"]))
			}
		}
		return paths
	}
	// The vault is indexed behind the caller, so the search is polled for.
	waitForPath := func(query, want string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		var found []string
		for ctx.Err() == nil {
			found = findPaths(ctx, query)
			if slices.Contains(found, want) {
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatalf("searching %q found %v, want %s", query, found, want)
	}

	waitForPath("marigolds", "Garden.md")

	if err := os.WriteFile(filepath.Join(vault, "Orchard.md"), []byte("# Orchard\n\nQuinces ripen late in autumn.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPath("quinces", "Orchard.md")
}
