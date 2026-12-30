//go:build unix

package core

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
	writeNotes(t, filepath.Join(dir, "vault"), nil)
	port := startIn(t, core, dir)
	address := fmt.Sprintf("http://127.0.0.1:%d", port)
	notes := numenv1connect.NewNoteServiceClient(http.DefaultClient, address)
	vault := numenv1connect.NewVaultServiceClient(http.DefaultClient, address)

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

	writeNotes(t, filepath.Join(dir, "vault"), map[string]string{
		"Cooking.md": "---\ntitle: Cooking\nlinks:\n  - to: \"[[Bread]]\"\n    role: child\n---\n\nsalt\n",
		"Bread.md":   "flour\n",
	})

	// The index reports each note it stored on the stream; the plex is read again after each report.
	for stream.Receive() {
		answer, err := notes.ListRelatedNotes(ctx, withToken(core, &v1.ListRelatedNotesRequest{Paths: []string{"Cooking.md"}}))
		if err != nil {
			t.Fatalf("ListRelatedNotes: %v", err)
		}
		if children := getChildTitles(answer.Msg.GetGraphs()); len(children) > 0 {
			if !slices.Equal(children, []string{"Bread"}) {
				t.Errorf("the children of Cooking are %q, want [Bread]", children)
			}
			return
		}
	}
	t.Fatalf("the plex of Cooking has no child before the stream ended: %v", stream.Err())
}

func TestThePhoneFindsTheNoteOfAnIdentifierInAText(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	const id = "01M02ACGM0FYMSXNDP29C90JNR"
	port := startIn(t, core, dir)
	address := fmt.Sprintf("http://127.0.0.1:%d", port)
	notes := numenv1connect.NewNoteServiceClient(http.DefaultClient, address)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream, err := numenv1connect.NewVaultServiceClient(http.DefaultClient, address).
		WatchVaultChanges(ctx, withToken(core, &v1.WatchVaultChangesRequest{}))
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

	writeNotes(t, filepath.Join(dir, "vault"), map[string]string{
		"Bread.md": "---\ntitle: Bread\nid: " + id + "\n---\n\nflour\n",
	})

	for stream.Receive() {
		answer, err := notes.ResolveAddresses(ctx, withToken(core, &v1.ResolveAddressesRequest{Text: "[[note://" + id + "]]"}))
		if err != nil {
			t.Fatalf("ResolveAddresses: %v", err)
		}
		for _, one := range answer.Msg.GetResolvedAddresses() {
			if one.GetAddress() != "note://"+id || one.GetPath() != "Bread.md" {
				t.Errorf("the identifier of Bread resolves to %v", one)
			}
			return
		}
	}
	t.Fatalf("the identifier of Bread names no note before the stream ended: %v", stream.Err())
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

func TestAWriteOfANoteThatChangedElsewhereKeepsBothTextsOnThePhone(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	folder := filepath.Join(dir, "vault")
	writeNotes(t, folder, map[string]string{"Shopping list.md": "milk\n"})
	port := startIn(t, core, dir)
	notes := numenv1connect.NewNoteServiceClient(http.DefaultClient, fmt.Sprintf("http://127.0.0.1:%d", port))
	read, err := notes.ReadNote(t.Context(), withToken(core, &v1.ReadNoteRequest{Path: "Shopping list.md"}))
	if err != nil || read.Msg.GetBody() != "milk\n" {
		t.Fatalf("ReadNote gave %v, %v", read, err)
	}

	writeNotes(t, folder, map[string]string{"Shopping list.md": "oat milk\n"})
	written, err := notes.WriteNote(t.Context(), withToken(core, &v1.WriteNoteRequest{
		Path: "Shopping list.md", Body: "milk, eggs", IsOtherVersionKept: true,
		Baseline: &v1.ReadBaseline{Prose: read.Msg.GetBody(), FileStat: read.Msg.GetFileStat()},
	}))
	if err != nil || written.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("WriteNote gave %v, %v", written, err)
	}

	copies, err := filepath.Glob(filepath.Join(folder, "Shopping list (conflict *).md"))
	if err != nil || len(copies) != 1 {
		t.Fatalf("the vault has the conflict copies %q, %v, want one", copies, err)
	}
	for path, want := range map[string]string{
		filepath.Join(folder, "Shopping list.md"): "milk, eggs\n",
		copies[0]: "oat milk\n",
	} {
		if text, err := os.ReadFile(path); err != nil || string(text) != want {
			t.Errorf("%s has %q, %v, want %q", path, text, err, want)
		}
	}
}
