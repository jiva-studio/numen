package file_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

// newTexts is the part of FileService that reads and writes whole text files, over a vault on disk
// with the real reader and writer; the index answers as index says.
func newTexts(t *testing.T, files map[string]string, index edit.IndexUpdater) (*filewindow.Texts, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, files)
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	write := file.NewWriteFile(writers, index)
	isIndexOutdated := func(err error) bool { return errors.Is(err, edit.ErrIndexOutdated) }
	return filewindow.NewTexts(window{vault: v}, file.NewReadText(vaultreader.Readers{}, writers), &write, isIndexOutdated, nil), v
}

func indexNothing(context.Context, domain.Vault, []string) error { return nil }

func readDisk(t *testing.T, v domain.Vault, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(v.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func readText(t *testing.T, texts *filewindow.Texts, path string) *v1.ReadTextFileResponse {
	t.Helper()
	res, err := texts.ReadTextFile(t.Context(), connect.NewRequest(&v1.ReadTextFileRequest{Path: path}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func writeText(t *testing.T, texts *filewindow.Texts, path, text string, baseline *v1.FileStat) *v1.WriteTextFileResponse {
	t.Helper()
	res, err := texts.WriteTextFile(t.Context(), connect.NewRequest(&v1.WriteTextFileRequest{Path: path, Text: text, Baseline: baseline}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func TestReadTextFileAnswersTheTextWithItsHash(t *testing.T) {
	texts, _ := newTexts(t, map[string]string{"lists/todo.txt": "Milk\r\nBread\r\n"}, indexNothing)

	read := readText(t, texts, "lists/todo.txt")

	if read.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || read.GetText() != "Milk\r\nBread\r\n" {
		t.Errorf("the file was read as %v", read)
	}
	if read.GetFileStat().GetPath() != "lists/todo.txt" || read.GetFileStat().GetHash() != domain.HashContent([]byte("Milk\r\nBread\r\n")) {
		t.Errorf("the file was read with the stat %v", read.GetFileStat())
	}
}

func TestReadTextFileOfAFileThatIsNotUTF8AnswersNotText(t *testing.T) {
	texts, _ := newTexts(t, map[string]string{"lists/todo.txt": "Caf\xe9\n"}, indexNothing)

	read := readText(t, texts, "lists/todo.txt")

	if read.GetError() != v1.ErrorCode_ERROR_CODE_NOT_TEXT || read.GetText() != "" || read.FileStat != nil {
		t.Errorf("a file that is not UTF-8 was answered %v", read)
	}
}

func TestReadTextFileOverTheLimitAnswersTooLarge(t *testing.T) {
	texts, v := newTexts(t, nil, indexNothing)
	big, err := os.Create(filepath.Join(v.Path, "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := big.Truncate(vault.DefaultMaxNoteBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := big.Close(); err != nil {
		t.Fatal(err)
	}

	read := readText(t, texts, "log.txt")

	if read.GetError() != v1.ErrorCode_ERROR_CODE_TOO_LARGE || read.FileStat != nil {
		t.Errorf("a file over the limit was answered with the error %v", read.GetError())
	}
}

func TestReadTextFileOfAMissingFileAnswersNotFound(t *testing.T) {
	texts, _ := newTexts(t, nil, indexNothing)

	read := readText(t, texts, "lists/gone.txt")

	if read.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND || read.FileStat != nil {
		t.Errorf("a missing file was answered %v", read)
	}
}

func TestWriteTextFileReplacesTheFileItWasRead(t *testing.T) {
	texts, v := newTexts(t, map[string]string{"lists/todo.txt": "Milk\r\nBread\r\n"}, indexNothing)
	read := readText(t, texts, "lists/todo.txt")

	written := writeText(t, texts, "lists/todo.txt", "Milk\r\nBread\r\nEggs\r\n", read.GetFileStat())

	if written.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the write was answered %v", written)
	}
	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\r\nBread\r\nEggs\r\n" {
		t.Errorf("the file holds %q, want the text with its line endings", got)
	}
	if written.GetFileStat().GetHash() != domain.HashContent([]byte("Milk\r\nBread\r\nEggs\r\n")) {
		t.Errorf("the write answered the stat %v, want the hash of the text written", written.GetFileStat())
	}
	again := readText(t, texts, "lists/todo.txt")
	if again.GetFileStat().GetHash() != written.GetFileStat().GetHash() {
		t.Errorf("a read after the write has the hash %q, the write answered %q", again.GetFileStat().GetHash(), written.GetFileStat().GetHash())
	}
}

func TestWriteTextFileOverTheStatOfTheLastWriteSucceeds(t *testing.T) {
	texts, v := newTexts(t, map[string]string{"lists/todo.txt": "Milk\n"}, indexNothing)
	read := readText(t, texts, "lists/todo.txt")
	first := writeText(t, texts, "lists/todo.txt", "Milk\nBread\n", read.GetFileStat())

	second := writeText(t, texts, "lists/todo.txt", "Milk\nBread\nEggs\n", first.GetFileStat())

	if second.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("a write over the stat of the write before was answered %v", second)
	}
	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\nBread\nEggs\n" {
		t.Errorf("the file holds %q", got)
	}
}

func TestWriteTextFileWithAStaleBaselineAnswersConflictAndWritesNothing(t *testing.T) {
	texts, v := newTexts(t, map[string]string{"lists/todo.txt": "Milk\n"}, indexNothing)
	read := readText(t, texts, "lists/todo.txt")
	if err := os.WriteFile(filepath.Join(v.Path, "lists", "todo.txt"), []byte("Milk\nTea\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	written := writeText(t, texts, "lists/todo.txt", "Milk\nBread\n", read.GetFileStat())

	if written.GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT || written.FileStat != nil {
		t.Errorf("a write over a file changed on disk was answered %v", written)
	}
	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\nTea\n" {
		t.Errorf("the file holds %q, want what the other program wrote", got)
	}
}

func TestWriteTextFileOfARemovedFileAnswersConflict(t *testing.T) {
	texts, v := newTexts(t, map[string]string{"lists/todo.txt": "Milk\n"}, indexNothing)
	read := readText(t, texts, "lists/todo.txt")
	if err := os.Remove(filepath.Join(v.Path, "lists", "todo.txt")); err != nil {
		t.Fatal(err)
	}

	written := writeText(t, texts, "lists/todo.txt", "Milk\nBread\n", read.GetFileStat())

	if written.GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Errorf("a write over a removed file was answered %v", written)
	}
	if _, err := os.Stat(filepath.Join(v.Path, "lists", "todo.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the removed file was made again: %v", err)
	}
}

func TestWriteTextFileWithNoBaselineMakesTheFile(t *testing.T) {
	texts, v := newTexts(t, nil, indexNothing)

	written := writeText(t, texts, "lists/todo.txt", "Milk\n", nil)

	if written.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || written.GetFileStat().GetHash() == "" {
		t.Errorf("a write with no baseline was answered %v", written)
	}
	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\n" {
		t.Errorf("the file holds %q", got)
	}
}

func TestWriteTextFileWritesANoteAsItIsGiven(t *testing.T) {
	texts, v := newTexts(t, map[string]string{"Tides.md": "---\nid: tides\n---\n# Tides\n"}, indexNothing)
	read := readText(t, texts, "Tides.md")

	written := writeText(t, texts, "Tides.md", "# Tides\nNo frontmatter.\n", read.GetFileStat())

	if written.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("a write of a note was answered %v", written)
	}
	if got := readDisk(t, v, "Tides.md"); got != "# Tides\nNo frontmatter.\n" {
		t.Errorf("the note holds %q, want the text as it was given", got)
	}
}

func TestWriteTextFileRefusesTheServiceFolder(t *testing.T) {
	texts, v := newTexts(t, nil, indexNothing)
	if err := os.WriteFile(filepath.Join(v.Path, ".numen", "notes.txt"), []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := texts.WriteTextFile(t.Context(), connect.NewRequest(&v1.WriteTextFileRequest{Path: ".numen/notes.txt", Text: "replaced\n"}))

	if err == nil && res.Msg.GetError() == v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("a file of the service folder was written: %v", res.Msg)
	}
	if got := readDisk(t, v, ".numen/notes.txt"); got != "kept\n" {
		t.Errorf("the service file holds %q", got)
	}
}

func TestWriteTextFileTheIndexDidNotFollowAnswersTheStatAndIndexOutdated(t *testing.T) {
	failing := func(context.Context, domain.Vault, []string) error { return errors.New("the index is closed") }
	texts, v := newTexts(t, map[string]string{"lists/todo.txt": "Milk\n"}, failing)
	read := readText(t, texts, "lists/todo.txt")

	written := writeText(t, texts, "lists/todo.txt", "Milk\nBread\n", read.GetFileStat())

	if written.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || !written.GetIsIndexOutdated() || written.GetFileStat().GetHash() == "" {
		t.Errorf("a write the index did not follow was answered %v", written)
	}
	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\nBread\n" {
		t.Errorf("the file holds %q", got)
	}
}

func TestTextFilesOfAWindowShowingNoVaultAreRefused(t *testing.T) {
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	write := file.NewWriteFile(writers, indexNothing)
	texts := filewindow.NewTexts(window{}, file.NewReadText(vaultreader.Readers{}, writers), &write, func(error) bool { return false }, nil)

	_, readErr := texts.ReadTextFile(t.Context(), connect.NewRequest(&v1.ReadTextFileRequest{Path: "a.txt"}))
	_, writeErr := texts.WriteTextFile(t.Context(), connect.NewRequest(&v1.WriteTextFileRequest{Path: "a.txt", Text: "a"}))

	if connect.CodeOf(readErr) != connect.CodeFailedPrecondition || connect.CodeOf(writeErr) != connect.CodeFailedPrecondition {
		t.Errorf("a window showing no vault answered %v and %v", readErr, writeErr)
	}
}
