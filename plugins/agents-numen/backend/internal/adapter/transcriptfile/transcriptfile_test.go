package transcriptfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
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
	f.Write(conversation.TranscriptKey{ChatID: id}, []conversation.Message{{Role: "user", Text: "question of " + id}}, usedAt)
}

func (f *testFolder) isKept(id string) bool {
	messages, _ := f.Read(conversation.TranscriptKey{ChatID: id})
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

	key := conversation.TranscriptKey{ChatID: "window:trips/ferry"}
	folder.Write(key, want, getMorning())

	got, usedAt := folder.Read(key)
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

func TestConcurrentVaultDeletionAdvancesEveryGeneration(t *testing.T) {
	const count = 32
	dir := t.TempDir()
	key := conversation.TranscriptKey{VaultID: "v1"}
	report := func(err error) { t.Error(err) }
	start := make(chan struct{})
	var group sync.WaitGroup
	for range count {
		folder := transcriptfile.New(func() (string, error) { return dir, nil }, report)
		group.Go(func() {
			<-start
			if err := folder.Forget(key); err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	group.Wait()
	reader := transcriptfile.New(func() (string, error) { return dir, nil }, report)
	generation, err := reader.GetGeneration(key)
	if err != nil || generation != count {
		t.Fatalf("generation = %d, %v, want %d", generation, err, count)
	}
}

func TestVaultDeletionRejectsAnOldWriterAndKeepsOtherVaults(t *testing.T) {
	folder := newFolder(t)
	first := conversation.TranscriptKey{VaultID: "v1", ChatID: "thread"}
	other := conversation.TranscriptKey{VaultID: "v2", ChatID: "thread"}
	messages := []conversation.Message{{Role: "user", Text: "question"}}
	folder.Write(first, messages, getMorning())
	folder.Write(other, messages, getMorning())
	if err := folder.Forget(conversation.TranscriptKey{VaultID: "v1"}); err != nil {
		t.Fatal(err)
	}
	folder.Write(first, messages, getMorning())
	if len(folder.failures) != 1 || !errors.Is(folder.failures[0], conversation.ErrForgotten) {
		t.Fatalf("late write: %v", folder.failures)
	}
	kept, _ := folder.Read(other)
	if !reflect.DeepEqual(kept, messages) {
		t.Fatalf("unrelated vault: %v", kept)
	}
	generation, err := folder.GetGeneration(first)
	if err != nil || generation == first.Generation {
		t.Fatalf("generation: %d, %v", generation, err)
	}
	first.Generation = generation
	if got, _ := folder.Read(first); len(got) != 0 {
		t.Fatalf("the new generation has %v", got)
	}
}

func TestDeletionMarkerSurvivesCleanupFailureAndPruning(t *testing.T) {
	folder := newFolder(t)
	key := conversation.TranscriptKey{VaultID: "v1", ChatID: "thread"}
	folder.Write(key, []conversation.Message{{Role: "user", Text: "question"}}, getMorning())
	files, err := os.ReadDir(folder.path)
	if err != nil || len(files) != 1 {
		t.Fatalf("files: %v, %v", files, err)
	}
	path := filepath.Join(folder.path, files[0].Name())
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(path, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := folder.Forget(key); err == nil {
		t.Fatal("cleanup succeeded with a blocked transcript")
	}
	if _, err := folder.GetGeneration(key); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("missing marker: %v", err)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := folder.Forget(key); err != nil {
		t.Fatal(err)
	}
	folder.Prune(getMorning(), 0)
	if _, err := folder.GetGeneration(key); !errors.Is(err, conversation.ErrForgotten) {
		t.Fatalf("pruned marker: %v", err)
	}
}
