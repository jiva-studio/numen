package derivedfile_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/textfile"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
)

const transcriber = "org.example.transcription"

func newLecture() text.Record {
	created := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	return text.Record{
		Version: domain.TextVersion{
			Path: "talks/Lecture.mp3", PluginID: transcriber, Key: "lecture", Kind: "transcript", InputHash: "aa", CreateTime: created,
		},
		Root: text.Root{Size: 20, Hash: "aa"}, WriteTime: created.Add(time.Minute),
	}
}

func openTextFiles(t *testing.T, stores derivedfile.TextStores, v domain.Vault) textport.TextFiles {
	t.Helper()
	files, err := stores.Open(v)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func getFilePath(v domain.Vault, name string) string {
	return filepath.Join(v.Path, ".numen", "texts", name)
}

func pack(t *testing.T, lines string) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write([]byte(lines)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

func TestReadTextFileReturnsTheSegmentsAndTheRecord(t *testing.T) {
	t.Parallel()
	v := domain.Vault{ID: "v", Path: t.TempDir()}
	files, record := openTextFiles(t, derivedfile.TextStores{}, v), newLecture()
	segments := []domain.TextSegment{{Text: "Good morning.", Selector: `{"t":[0,1.5]}`}}
	name, err := files.WriteTextFile(t.Context(), record, segments)
	if err != nil {
		t.Fatal(err)
	}

	file, err := files.ReadTextFile(t.Context(), name)
	if err != nil || !slices.Equal(file.Segments, segments) {
		t.Fatalf("read %+v (%v), want %+v", file, err, segments)
	}
	stat, err := os.Stat(getFilePath(v, name))
	if err != nil {
		t.Fatal(err)
	}
	got, err := files.ReadTextRecord(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	record.Version.Path, record.Version.File, record.Version.TextHash = "", name, file.TextHash
	record.FileSize, record.FileTime = stat.Size(), got.FileTime
	if got != record || !got.FileTime.Equal(stat.ModTime()) {
		t.Errorf("the record is %+v, want %+v", got, record)
	}
	listed, err := files.ListTextFiles(t.Context())
	if err != nil || len(listed) != 1 || listed[0].Path != name {
		t.Errorf("the files are %+v (%v), want %s", listed, err, name)
	}
}

func TestWriteTextFileKeepsTheFileOfTheSameText(t *testing.T) {
	t.Parallel()
	v := domain.Vault{ID: "v", Path: t.TempDir()}
	files, record := openTextFiles(t, derivedfile.TextStores{}, v), newLecture()
	segments := []domain.TextSegment{{Text: "Good morning."}}
	first, err := files.WriteTextFile(t.Context(), record, segments)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(getFilePath(v, first))
	if err != nil {
		t.Fatal(err)
	}

	record.Version.Path, record.WriteTime = "archive/Lecture.mp3", record.WriteTime.Add(time.Hour)
	second, err := files.WriteTextFile(t.Context(), record, segments)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(getFilePath(v, first))
	if err != nil {
		t.Fatal(err)
	}
	if first != second || !bytes.Equal(before, after) {
		t.Errorf("the text of the moved recording was written again, to %s after %s", second, first)
	}
}

func TestATextFileThatCannotBeReadHasItsOwnError(t *testing.T) {
	t.Parallel()
	v := domain.Vault{ID: "v", Path: t.TempDir()}
	files := openTextFiles(t, derivedfile.TextStores{}, v)
	name, err := files.WriteTextFile(t.Context(), newLecture(), []domain.TextSegment{{Text: strings.Repeat("Good morning. ", 200)}})
	if err != nil {
		t.Fatal(err)
	}
	whole, err := os.ReadFile(getFilePath(v, name))
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range []struct {
		state string
		raw   []byte
		want  error
	}{
		{"cut in half", whole[:len(whole)/2], text.ErrDamagedFile},
		{"empty", nil, text.ErrDamagedFile},
		{"not compressed", []byte("{}\n"), text.ErrDamagedFile},
		{"of a newer format", pack(t, "{\"format\":99}\n"), text.ErrNewerFile},
		{"without a complete header", pack(t, "{}"), text.ErrDamagedFile},
		{"with a malformed header", pack(t, "{\n"), text.ErrDamagedFile},
		{"with another text's header", pack(t, "{}\n"), text.ErrDamagedFile},
	} {
		if err := os.WriteFile(getFilePath(v, name), one.raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := files.ReadTextFile(t.Context(), name); !errors.Is(err, one.want) {
			t.Errorf("a file %s: got %v, want %v", one.state, err, one.want)
		}
		if one.state != "cut in half" {
			if _, err := files.ReadTextRecord(t.Context(), name); !errors.Is(err, one.want) {
				t.Errorf("record %s: got %v, want %v", one.state, err, one.want)
			}
		}
	}
}

func TestReadTextFileRejectsANameOutsideTheFolder(t *testing.T) {
	t.Parallel()
	files := openTextFiles(t, derivedfile.TextStores{}, domain.Vault{ID: "v", Path: t.TempDir()})
	for _, name := range []string{"../core/x.text.gz", "x.jsonl", ""} {
		if _, err := files.ReadTextFile(t.Context(), name); !errors.Is(err, text.ErrNoText) {
			t.Errorf("%q: got %v, want no text", name, err)
		}
		if err := files.DeleteTextFile(t.Context(), name); !errors.Is(err, text.ErrNoText) {
			t.Errorf("delete %q = %v, want no text", name, err)
		}
	}
}

func TestTextFilesPreserveTheCauseOfDamagedData(t *testing.T) {
	v := domain.Vault{ID: "v", Path: t.TempDir()}
	files := openTextFiles(t, derivedfile.TextStores{}, v)
	ctx := t.Context()
	name, err := files.WriteTextFile(ctx, newLecture(), []domain.TextSegment{{Text: "Good morning."}})
	if err != nil {
		t.Fatal(err)
	}
	path := getFilePath(v, name)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(whole))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	header, _, _ := strings.Cut(string(raw), "\n")
	for _, one := range []struct {
		raw   []byte
		cause error
	}{
		{nil, io.EOF},
		{pack(t, "{}"), io.EOF},
		{whole[:len(whole)-1], io.ErrUnexpectedEOF},
	} {
		if err := os.WriteFile(path, one.raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := files.ReadTextFile(ctx, name); !errors.Is(err, text.ErrDamagedFile) || !errors.Is(err, one.cause) {
			t.Errorf("read = %v, want damage with %v", err, one.cause)
		}
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.ReadTextRecord(ctx, name); !errors.Is(err, text.ErrDamagedFile) || !errors.Is(err, io.EOF) {
		t.Errorf("empty record = %v, want damage with EOF", err)
	}
	if err := os.WriteFile(path, pack(t, header+"\n{\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.ReadTextFile(ctx, name); !errors.Is(err, text.ErrDamagedFile) {
		t.Errorf("invalid segment = %v, want damage", err)
	}
	if _, err := files.WriteTextFile(ctx, newLecture(), []domain.TextSegment{{Text: "Good morning."}}); err != nil {
		t.Fatalf("replacing damaged text = %v", err)
	}
	if err := os.WriteFile(path, pack(t, header+"\n{\"text\":\"another\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.WriteTextFile(ctx, newLecture(), []domain.TextSegment{{Text: "Good morning."}}); err != nil {
		t.Fatal(err)
	}
	if got, err := files.ReadTextFile(ctx, name); err != nil || len(got.Segments) != 1 || got.Segments[0].Text != "Good morning." {
		t.Errorf("repaired text = %+v, %v", got, err)
	}
}

func TestTextFilesRejectInvalidSegmentsAndUnencodableHeaders(t *testing.T) {
	files := openTextFiles(t, derivedfile.TextStores{}, domain.Vault{Path: t.TempDir()})
	record := newLecture()
	if _, err := files.WriteTextFile(t.Context(), record, []domain.TextSegment{{Selector: "invalid"}}); !errors.Is(err, textfile.ErrInvalidSelector) {
		t.Errorf("invalid selector = %v", err)
	}
	record.WriteTime = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := files.WriteTextFile(t.Context(), record, nil); err == nil {
		t.Error("an out-of-range timestamp was accepted")
	} else if _, ok := errors.AsType[*json.MarshalerError](err); !ok {
		t.Errorf("timestamp = %v, want a marshaling error", err)
	}
}

func TestTextFilesReturnMissingAndStoreErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{Path: t.TempDir()}
	files := openTextFiles(t, derivedfile.TextStores{}, v)
	record := newLecture()
	name, err := files.WriteTextFile(ctx, record, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := files.DeleteTextFile(ctx, name); err != nil {
		t.Fatal(err)
	}
	if _, err := files.ReadTextRecord(ctx, name); !errors.Is(err, text.ErrNoText) {
		t.Errorf("missing record = %v, want no text", err)
	}
	if err := os.RemoveAll(v.Path); err != nil {
		t.Fatal(err)
	}
	if got, err := files.ListTextFiles(ctx); err != nil || got != nil {
		t.Errorf("missing folder = %v, %v, want nil", got, err)
	}
	if err := files.DeleteTextFile(ctx, name); err != nil {
		t.Errorf("deletion from a missing folder = %v", err)
	}
	if _, err := files.WriteTextFile(ctx, record, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("write to a missing folder = %v", err)
	}
}

func TestTextFilesPropagateStoreFailuresOtherThanMissingFiles(t *testing.T) {
	v := domain.Vault{Path: t.TempDir()}
	files := openTextFiles(t, derivedfile.TextStores{}, v)
	ctx := t.Context()
	name, err := files.WriteTextFile(ctx, newLecture(), nil)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Dir(getFilePath(v, name))
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.ListTextFiles(ctx); err == nil {
		t.Error("listing a regular file succeeded")
	}
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	path := getFilePath(v, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "child"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := files.DeleteTextFile(ctx, name); err == nil {
		t.Error("deleting a nonempty directory as a text succeeded")
	}
}
