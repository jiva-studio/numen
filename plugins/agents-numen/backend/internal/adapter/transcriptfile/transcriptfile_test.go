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

// testFolder is a folder of transcripts in a new data folder, with the failures it reported.
type testFolder struct {
	transcriptfile.Folder
	path     string
	failures []error
}

func newFolder(t *testing.T) *testFolder {
	t.Helper()
	dir := t.TempDir()
	folder := &testFolder{path: filepath.Join(dir, "conversations")}
	folder.Folder = transcriptfile.New(func() (string, error) { return dir, nil }, folder.report)
	return folder
}

func (f *testFolder) report(err error) { f.failures = append(f.failures, err) }

func (f *testFolder) writeQuestion(id string, usedAt time.Time) {
	f.Write(id, []conversation.Message{{Role: "user", Text: "question of " + id}}, usedAt)
}

func (f *testFolder) isKept(id string) bool {
	messages, _ := f.Read(id)
	return len(messages) > 0
}

func (f *testFolder) expectFailures(t *testing.T, want int) {
	t.Helper()
	if len(f.failures) != want {
		t.Errorf("reported %v, want %d failures", f.failures, want)
	}
}

func TestReadAfterWriteReturnsTheTranscript(t *testing.T) {
	folder := newFolder(t)
	want := []conversation.Message{
		{Role: "user", Text: "When does the ferry leave?"},
		{Role: "assistant", ToolCalls: []conversation.ToolCall{{ID: "read-1", Name: "note_read", Arguments: `{"path":"Ferry.md"}`, About: "Ferry.md", Path: "Ferry.md"}}},
		{Role: "tool", ToolCallID: "read-1", Text: "At dawn."},
	}

	folder.Write("window:trips/ferry", want, getMorning())

	got, usedAt := folder.Read("window:trips/ferry")
	if !reflect.DeepEqual(got, want) || !usedAt.Equal(getMorning()) {
		t.Errorf("Read = %+v, %v, want %+v used at %v", got, usedAt, want, getMorning())
	}
	files, err := os.ReadDir(folder.path)
	if err != nil || len(files) != 1 {
		t.Errorf("the folder holds %v, %v, want one file", files, err)
	}
	folder.expectFailures(t, 0)
}

func TestReadOfAnUnknownConversationReturnsNoMessages(t *testing.T) {
	folder := newFolder(t)

	if folder.isKept("ferry") {
		t.Error("a conversation that was never written has a transcript")
	}
	folder.Prune(getMorning(), 1)

	folder.expectFailures(t, 0)
}

func TestPruneDeletesTheOldAndTheOnesPastTheLimit(t *testing.T) {
	folder := newFolder(t)
	folder.writeQuestion("expired", getMorning())
	folder.writeQuestion("third", getMorning().Add(time.Minute))
	folder.writeQuestion("newest", getMorning().Add(3*time.Minute))
	folder.writeQuestion("second", getMorning().Add(2*time.Minute))

	folder.Prune(getMorning(), 2)

	for id, want := range map[string]bool{"expired": false, "third": false, "second": true, "newest": true} {
		if got := folder.isKept(id); got != want {
			t.Errorf("%s is kept = %v, want %v", id, got, want)
		}
	}
	folder.expectFailures(t, 0)
}

func TestADamagedTranscriptIsReported(t *testing.T) {
	folder := newFolder(t)
	folder.writeQuestion("ferry", getMorning())
	files, err := filepath.Glob(filepath.Join(folder.path, "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v", files, err)
	}
	if err := os.WriteFile(files[0], []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}

	if folder.isKept("ferry") {
		t.Error("a damaged transcript was read")
	}
	folder.expectFailures(t, 1)
}

func TestAFolderThatCannotBeUsedIsReported(t *testing.T) {
	folder := newFolder(t)
	if err := os.WriteFile(folder.path, []byte("a file where the folder belongs"), 0o600); err != nil {
		t.Fatal(err)
	}

	folder.writeQuestion("ferry", getMorning())
	folder.expectFailures(t, 1)
	folder.Prune(getMorning(), 1)
	folder.expectFailures(t, 2)
}

func TestAMissingDataFolderStoresNothing(t *testing.T) {
	folder := &testFolder{}
	folder.Folder = transcriptfile.New(func() (string, error) { return "", errors.New("no folder granted") }, folder.report)

	folder.writeQuestion("ferry", getMorning())
	folder.Prune(getMorning(), 1)

	if folder.isKept("ferry") {
		t.Error("a transcript was kept without a folder")
	}
	folder.expectFailures(t, 0)
}
