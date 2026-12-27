package editor_test

import (
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestWriteTextFileWhileTheWindowClosesAnswersUnavailableAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"lists/todo.txt": "Milk\n"})
	read, err := f.client.ReadTextFile(t.Context(), connect.NewRequest(&v1.ReadTextFileRequest{Path: "lists/todo.txt"}))
	if err != nil {
		t.Fatal(err)
	}
	writes := editor.PagesOf(f.installation).Writes
	<-writes.Seal()
	defer writes.Open()

	_, err = f.client.WriteTextFile(t.Context(), connect.NewRequest(&v1.WriteTextFileRequest{
		Path: "lists/todo.txt", Text: "Milk\nBread\n", Baseline: read.Msg.GetFileStat(),
	}))

	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("a text write while the window closes returned %v, want %v", err, connect.CodeUnavailable)
	}
	raw, err := os.ReadFile(filepath.Join(f.root, "lists", "todo.txt"))
	if err != nil || string(raw) != "Milk\n" {
		t.Errorf("the file holds %q (%v), want the text it had", raw, err)
	}
}
