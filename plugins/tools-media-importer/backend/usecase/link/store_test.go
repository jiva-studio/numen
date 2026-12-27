package link

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/linkrecord"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/linkjson"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/testsupport"
)

func TestATextWithCuesIsCaptionsAndAnyOtherAnArticle(t *testing.T) {
	if got := getKind(fetch.Text{}); got != kindArticle {
		t.Errorf("getKind(empty) = %q, want %q", got, kindArticle)
	}
	if got := getKind(fetch.Text{Cues: []fetch.Cue{{Text: "one"}}}); got != kindCaptions {
		t.Errorf("getKind(1 cue) = %q, want %q", got, kindCaptions)
	}
}

func TestTheRecordOfALinkReadsBackAsItWasWritten(t *testing.T) {
	stub := testsupport.NewFolder()
	kept := records{store: Folder{Files: stub, Writer: stub}, files: linkjson.Codec{}}

	if rec, isFound, err := kept.findRecord(t.Context(), "k"); err != nil || isFound || rec != (linkrecord.Record{}) {
		t.Errorf("findRecord of a key with no record = %+v, %v, %v", rec, isFound, err)
	}
	want := linkrecord.Record{Address: "https://a.example", Kind: kindArticle}
	if err := kept.writeRecord(t.Context(), "k", want); err != nil {
		t.Fatal(err)
	}
	if rec, isFound, err := kept.findRecord(t.Context(), "k"); err != nil || !isFound || rec != want {
		t.Errorf("findRecord = %+v, %v, %v, want %+v", rec, isFound, err, want)
	}
}

func TestAnErrorOfTheFolderIsReturned(t *testing.T) {
	boom := errors.New("the folder is away")
	stub := testsupport.NewFolder()
	files := Folder{Files: stub, Writer: stub}
	kept := records{store: files, files: linkjson.Codec{}}

	stub.SetError("Read", boom)
	if _, isFound, err := kept.findRecord(t.Context(), "k"); !errors.Is(err, boom) || isFound {
		t.Errorf("findRecord = %v, %v, want %v", isFound, err, boom)
	}
	stub.SetError("Read", nil)
	stub.SetError("Write", boom)
	if err := kept.writeText(t.Context(), "k", []domain.TextSegment{{Text: "hi"}}, linkrecord.Record{}); !errors.Is(err, boom) {
		t.Errorf("writeText = %v, want %v", err, boom)
	}
	stub.SetError("Write", nil)
	stub.SetError("List", boom)
	if _, isFound, err := (folder{store: files}).findCopy(t.Context(), "k", fetch.MediaVideo); !errors.Is(err, boom) || isFound {
		t.Errorf("findCopy = %v, %v, want %v", isFound, err, boom)
	}
	if _, err := (folder{store: files}).listCopies(t.Context(), "k"); !errors.Is(err, boom) {
		t.Errorf("listCopies = %v, want %v", err, boom)
	}

	if err := stub.Write(t.Context(), "bad.json", []byte("{invalid")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := kept.findRecord(t.Context(), "bad"); err == nil {
		t.Error("findRecord of a file that is no JSON succeeded")
	}
}

func TestACopyIsAFileOfTheKeyTheMediaAndAPlayedType(t *testing.T) {
	stub := testsupport.NewFolder()
	copies := folder{store: Folder{Files: stub, Writer: stub}}
	write := func(names ...string) {
		for _, name := range names {
			if err := stub.Write(t.Context(), name, []byte("mp4")); err != nil {
				t.Fatal(err)
			}
		}
	}

	write("000_other.txt", "h1.json", "h1.part", "h1.video.txt", "h2.video.mp4")
	if found, isFound, err := copies.findCopy(t.Context(), "h1", fetch.MediaVideo); err != nil || isFound || found != (host.StoreFile{}) {
		t.Errorf("findCopy with no copy = %+v, %v, %v", found, isFound, err)
	}

	write("h1.video.mp4", "h1.audio.m4a")
	for media, want := range map[fetch.Media]string{fetch.MediaVideo: "h1.video.mp4", fetch.MediaAudio: "h1.audio.m4a"} {
		if found, isFound, err := copies.findCopy(t.Context(), "h1", media); err != nil || !isFound || found != (host.StoreFile{Name: want, Size: 3}) {
			t.Errorf("findCopy(%s) = %+v, %v, %v, want %s", media, found, isFound, err, want)
		}
	}
	if names, err := copies.listCopies(t.Context(), "h1"); err != nil || !slices.Equal(names, []string{"h1.audio.m4a", "h1.video.mp4"}) {
		t.Errorf("listCopies = %v, %v, want the video and the sound alone", names, err)
	}
}

func TestStoreWriterLimitsAndChunks(t *testing.T) {
	if copyChunk != 1048576 {
		t.Fatalf("copyChunk = %d, want 1048576", copyChunk)
	}
	var chunks [][]byte
	var reports []int64
	w := &storeWriter{
		limit: copyChunk + 5,
		appendChunk: func(chunk []byte) error {
			chunks = append(chunks, bytes.Clone(chunk))
			return nil
		},
		report: func(n int64) {
			reports = append(reports, n)
		},
	}
	if err := w.flush(); err != nil || len(chunks) != 0 {
		t.Fatalf("empty flush = %v, chunks = %d", err, len(chunks))
	}
	block := make([]byte, copyChunk)
	n, err := w.Write(block)
	if err != nil || n != copyChunk || len(chunks) != 1 || len(chunks[0]) != copyChunk || len(reports) != 1 || reports[0] != copyChunk {
		t.Fatalf("Write(copyChunk) = (%d, %v), chunks=%d, reports=%v", n, err, len(chunks), reports)
	}
	n, err = w.Write([]byte("12345"))
	if err != nil || n != 5 {
		t.Fatalf("Write(5) = (%d, %v)", n, err)
	}
	if n, err := w.Write([]byte("6")); !errors.Is(err, ErrTooLarge) || n != 0 {
		t.Fatalf("Write past limit = (%d, %v), want (0, ErrTooLarge)", n, err)
	}
	if err := w.flush(); err != nil || len(chunks) != 2 || string(chunks[1]) != "12345" || reports[1] != copyChunk+5 {
		t.Fatalf("flush = %v, chunks=%d, reports=%v", err, len(chunks), reports)
	}

	boom := errors.New("append failed")
	wErr := &storeWriter{
		limit:       1,
		appendChunk: func([]byte) error { return boom },
		report:      func(int64) {},
	}
	if _, err := wErr.Write([]byte("ab")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Write(2) with limit 1 = %v, want ErrTooLarge", err)
	}
	if _, err := wErr.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := wErr.flush(); !errors.Is(err, boom) {
		t.Errorf("flush with append error = %v, want %v", err, boom)
	}
	wChunkErr := &storeWriter{
		limit:       0,
		appendChunk: func([]byte) error { return boom },
		report:      func(int64) {},
	}
	if _, err := wChunkErr.Write(make([]byte, copyChunk)); !errors.Is(err, boom) {
		t.Errorf("Write(copyChunk) with append error = %v, want %v", err, boom)
	}
}
