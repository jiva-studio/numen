package transcriptfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/internal/adapter/transcriptfile"
)

func getMorning() time.Time { return time.Date(2026, 3, 14, 9, 0, 0, 0, time.UTC) }

func newFolder(t *testing.T) (transcriptfile.Folder, string) {
	t.Helper()
	dir := t.TempDir()
	return transcriptfile.New(func() (string, error) { return dir, nil }), filepath.Join(dir, "conversations")
}

func write(t *testing.T, folder transcriptfile.Folder, id string, usedAt time.Time) {
	t.Helper()
	if err := folder.Write(id, []conversation.Message{{Role: "user", Text: "question of " + id}}, usedAt); err != nil {
		t.Fatal(err)
	}
}

func isKept(t *testing.T, folder transcriptfile.Folder, id string) bool {
	t.Helper()
	messages, _, err := folder.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	return len(messages) > 0
}

func TestReadAfterWriteReturnsTheTranscript(t *testing.T) {
	folder, path := newFolder(t)
	want := []conversation.Message{
		{Role: "user", Text: "When does the ferry leave?"},
		{Role: "assistant", ToolCalls: []conversation.ToolCall{{ID: "read-1", Name: "note_read", Arguments: `{"path":"Ferry.md"}`, About: "Ferry.md", Path: "Ferry.md"}}},
		{Role: "tool", ToolCallID: "read-1", Text: "At dawn."},
	}

	if err := folder.Write("window:trips/ferry", want, getMorning()); err != nil {
		t.Fatal(err)
	}

	got, usedAt, err := folder.Read("window:trips/ferry")
	if err != nil || !reflect.DeepEqual(got, want) || !usedAt.Equal(getMorning()) {
		t.Errorf("Read = %+v, %v, %v, want %+v used at %v", got, usedAt, err, want, getMorning())
	}
	files, err := os.ReadDir(path)
	if err != nil || len(files) != 1 {
		t.Errorf("the folder holds %v, %v, want one file", files, err)
	}
}

func TestReadOfAnUnknownConversationReturnsNoMessages(t *testing.T) {
	folder, _ := newFolder(t)

	if isKept(t, folder, "ferry") {
		t.Error("a conversation that was never written has a transcript")
	}
	if err := folder.Prune(getMorning(), 1); err != nil {
		t.Errorf("Prune without a folder = %v", err)
	}
}

func TestPruneDeletesTheOldAndTheOnesPastTheLimit(t *testing.T) {
	folder, _ := newFolder(t)
	write(t, folder, "expired", getMorning())
	write(t, folder, "third", getMorning().Add(time.Minute))
	write(t, folder, "newest", getMorning().Add(3*time.Minute))
	write(t, folder, "second", getMorning().Add(2*time.Minute))

	if err := folder.Prune(getMorning(), 2); err != nil {
		t.Fatal(err)
	}

	for id, want := range map[string]bool{"expired": false, "third": false, "second": true, "newest": true} {
		if got := isKept(t, folder, id); got != want {
			t.Errorf("%s is kept = %v, want %v", id, got, want)
		}
	}
}

func TestADamagedTranscriptIsAnError(t *testing.T) {
	folder, path := newFolder(t)
	write(t, folder, "ferry", getMorning())
	files, err := filepath.Glob(filepath.Join(path, "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v", files, err)
	}
	if err := os.WriteFile(files[0], []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, err := folder.Read("ferry"); err == nil {
		t.Error("a damaged transcript was read")
	}
}

func TestAFolderThatCannotBeUsedIsAnError(t *testing.T) {
	folder, path := newFolder(t)
	if err := os.WriteFile(path, []byte("a file where the folder belongs"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := folder.Write("ferry", nil, getMorning()); err == nil {
		t.Error("Write returned no error")
	}
	if err := folder.Prune(getMorning(), 1); err == nil {
		t.Error("Prune returned no error")
	}
}

func TestAMissingDataFolderStoresNothing(t *testing.T) {
	folder := transcriptfile.New(func() (string, error) { return "", errors.New("no folder granted") })

	write(t, folder, "ferry", getMorning())

	if isKept(t, folder, "ferry") {
		t.Error("a transcript was kept without a folder")
	}
	if err := folder.Prune(getMorning(), 1); err != nil {
		t.Errorf("Prune = %v", err)
	}
}
