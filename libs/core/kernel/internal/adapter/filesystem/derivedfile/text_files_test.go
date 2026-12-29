package derivedfile_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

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
	} {
		if err := os.WriteFile(getFilePath(v, name), one.raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := files.ReadTextFile(t.Context(), name); !errors.Is(err, one.want) {
			t.Errorf("a file %s: got %v, want %v", one.state, err, one.want)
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
	}
}
