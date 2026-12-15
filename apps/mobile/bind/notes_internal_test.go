//go:build unix

package bind

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func writeNotes(t *testing.T, root string, notes map[string]string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range notes {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func withToken[T any](core *Core, message *T) *connect.Request[T] {
	req := connect.NewRequest(message)
	req.Header().Set("Authorization", "Bearer "+core.Token())
	return req
}

func getChildTitles(graphs []*v1.NoteGraph) []string {
	var titles []string
	for _, graph := range graphs {
		for _, related := range graph.GetRelatedNotes() {
			if related.GetRelation() == v1.Relation_RELATION_CHILD {
				titles = append(titles, related.GetNote().GetTitle())
			}
		}
	}
	return titles
}

func TestThePlexOfThePhoneShowsTheChildOfTheOpenNote(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	writeNotes(t, filepath.Join(dir, "vault"), map[string]string{
		"Cooking.md": "---\ntitle: Cooking\nlinks:\n  - to: \"[[Bread]]\"\n    role: child\n---\n\nsalt\n",
		"Bread.md":   "flour\n",
	})
	port := startIn(t, core, dir)
	notes := numenv1connect.NewNoteServiceClient(http.DefaultClient, fmt.Sprintf("http://127.0.0.1:%d", port))

	// The vault is read behind the caller, so the plex is asked for until the index has the link.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var children []string
	for ctx.Err() == nil {
		answer, err := notes.ListRelatedNotes(ctx, withToken(core, &v1.ListRelatedNotesRequest{Paths: []string{"Cooking.md"}}))
		if err != nil {
			t.Fatalf("ListRelatedNotes: %v", err)
		}
		children = getChildTitles(answer.Msg.GetGraphs())
		if len(children) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !slices.Equal(children, []string{"Bread"}) {
		t.Errorf("the children of Cooking are %q, want [Bread]", children)
	}
}

func TestANoteThatSyncWritesIntoTheVaultIsReportedToThePhone(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	writeNotes(t, filepath.Join(dir, "vault"), map[string]string{"Cooking.md": "salt\n"})
	port := startIn(t, core, dir)
	vault := numenv1connect.NewVaultServiceClient(http.DefaultClient, fmt.Sprintf("http://127.0.0.1:%d", port))

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream, err := vault.WatchVaultChanges(ctx, withToken(core, &v1.WatchVaultChangesRequest{}))
	if err != nil {
		t.Fatalf("WatchVaultChanges: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := stream.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if !stream.Receive() {
		t.Fatalf("WatchVaultChanges closed before its first message: %v", stream.Err())
	}

	// The sync plugin writes a note it brings into the vault folder through the host, as any writer of the folder does.
	writeNotes(t, filepath.Join(dir, "vault"), map[string]string{"Soup.md": "water\n"})

	for stream.Receive() {
		if slices.Contains(stream.Msg().GetPaths(), "Soup.md") {
			return
		}
	}
	t.Fatalf("no change named Soup.md before the stream ended: %v", stream.Err())
}
