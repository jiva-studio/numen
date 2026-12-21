package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func newStoredEntry(id byte, path string, parent []byte) transfer.UploadEntry {
	return transfer.UploadEntry{FileID: unitFileID(id), Path: path, ParentRev: parent, BlobID: []byte{id}, PartSize: 100, PartCount: 3}
}

func getFileIDs(entries []transfer.UploadEntry) [][]byte {
	ids := make([][]byte, len(entries))
	for i, e := range entries {
		ids[i] = e.FileID
	}
	return ids
}

func TestUploadFile_FindsTheNewFileOfThePath(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{
		newStoredEntry(1, "Notes/Other.md", nil),
		newStoredEntry(2, "Notes/Plan.md", []byte("rev")),
		newStoredEntry(3, "Notes/Plan.md", nil),
	}}

	got, err := NewUploadFile(Deps{Entries: entries}).FindNewFileID(t.Context(), unitVaultID, "Notes/Plan.md")

	if err != nil || !bytes.Equal(got, unitFileID(3)) {
		t.Errorf("FindNewFileID = %x, %v, want the file never committed at the path", got, err)
	}
}

func TestUploadFile_ReturnsTheFailureToReadTheStoredUploads(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the entries cannot be read")
	use := NewUploadFile(Deps{Entries: &fakeUploadEntries{readErr: rejected}, Uploads: &fakeUploads{}})

	if _, err := use.FindNewFileID(t.Context(), unitVaultID, "Notes/Plan.md"); !errors.Is(err, rejected) {
		t.Errorf("FindNewFileID = %v, want the failure to read", err)
	}
	if err := use.Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(1)); !errors.Is(err, rejected) {
		t.Errorf("Drop = %v, want the failure to read", err)
	}
	if err := use.DropNewFiles(t.Context(), unitVaultID, unitRemoteID(), nil); !errors.Is(err, rejected) {
		t.Errorf("DropNewFiles = %v, want the failure to read", err)
	}
}

func TestUploadFile_DropsTheUploadOfTheFileOnly(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil), newStoredEntry(2, "b.md", nil)}}
	uploads := &fakeUploads{}

	if err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(2)); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(uploads.lastAbortedBlob, []byte{2}) || len(entries.entries) != 1 || !bytes.Equal(entries.entries[0].FileID, unitFileID(1)) {
		t.Errorf("aborted %x and stored %x, want blob 2 aborted and the upload of file 1 stored", uploads.lastAbortedBlob, getFileIDs(entries.entries))
	}
}

func TestUploadFile_DropsNothingForAFileWithNoStoredUpload(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}
	uploads := &fakeUploads{}

	if err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(9)); err != nil {
		t.Fatal(err)
	}

	if uploads.abortCalls != 0 || entries.writeCalls != 0 {
		t.Errorf("aborts = %d and writes = %d, want none", uploads.abortCalls, entries.writeCalls)
	}
}

func TestUploadFile_KeepsTheUploadWhoseAbortFailed(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}
	uploads := &fakeUploads{abortErr: errors.New("the server rejected the abort")}

	err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(1))

	if !errors.Is(err, uploads.abortErr) || len(entries.entries) != 1 {
		t.Errorf("Drop = %v with %d entries, want the rejected abort and the upload stored", err, len(entries.entries))
	}
}

func TestUploadFile_DropsAnUploadMissingOnTheServer(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}
	uploads := &fakeUploads{abortErr: transfer.ErrUploadGone}

	err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).Drop(t.Context(), unitVaultID, unitRemoteID(), unitFileID(1))

	if err != nil || len(entries.entries) != 0 {
		t.Errorf("Drop = %v with %d entries, want the upload dropped", err, len(entries.entries))
	}
}

func TestUploadFile_DropsTheNewFilesWhosePathHasARecord(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{
		newStoredEntry(1, "committed.md", []byte{9}),
		newStoredEntry(2, "unrecorded.md", nil),
		newStoredEntry(3, "recorded.md", nil),
		newStoredEntry(4, "replaced.md", nil),
		newStoredEntry(5, "rejected.md", nil),
	}}
	rejected := errors.New("the server rejected the abort")
	uploads := &abortErrors{fakeUploads: &fakeUploads{}, rejected: map[byte]error{5: rejected}}
	records := []transfer.FileRecord{
		{Path: "recorded.md", FileID: unitFileID(3)},
		{Path: "committed.md", FileID: unitFileID(8)},
		{Path: "replaced.md", FileID: unitFileID(7)},
		{Path: "rejected.md", FileID: unitFileID(6)},
	}

	err := NewUploadFile(Deps{Entries: entries, Uploads: uploads}).DropNewFiles(t.Context(), unitVaultID, unitRemoteID(), records)

	if !errors.Is(err, rejected) {
		t.Errorf("DropNewFiles = %v, want the rejected abort", err)
	}
	if got := getFileIDs(entries.entries); len(got) != 3 || !bytes.Equal(got[0], unitFileID(1)) || !bytes.Equal(got[1], unitFileID(2)) || !bytes.Equal(got[2], unitFileID(5)) {
		t.Errorf("stored uploads = %x, want those of files 1, 2 and 5", got)
	}
	if !bytes.Equal(bytes.Join(uploads.aborted, nil), []byte{4, 5}) {
		t.Errorf("aborted blobs = %v, want 4 and 5", uploads.aborted)
	}
}

func TestUploadFile_WritesNoUploadsWhenNoNewFileIsDropped(t *testing.T) {
	t.Parallel()
	entries := &fakeUploadEntries{entries: []transfer.UploadEntry{newStoredEntry(1, "a.md", nil)}}

	err := NewUploadFile(Deps{Entries: entries, Uploads: &fakeUploads{}}).DropNewFiles(t.Context(), unitVaultID, unitRemoteID(), nil)

	if err != nil || entries.writeCalls != 0 {
		t.Errorf("DropNewFiles = %v after %d writes, want no write", err, entries.writeCalls)
	}
}

// abortErrors rejects the abort of the blobs it names and keeps the blobs of every abort.
type abortErrors struct {
	*fakeUploads
	rejected map[byte]error
	aborted  [][]byte
}

func (u *abortErrors) Abort(_ context.Context, up transfer.Upload) error {
	u.aborted = append(u.aborted, up.Blob)
	return u.rejected[up.Blob[0]]
}

func TestPlainReader_ReturnsTheBytesReadBeforeAFailure(t *testing.T) {
	t.Parallel()
	stat := domain.FileStat{Hash: "h1", Size: 10, ModTime: fixedTime()}
	data := []byte("0123456789")
	for _, tc := range []struct {
		name   string
		second func(start int64) (host.ByteRange, error)
		want   error
	}{
		{name: "a failed read", second: func(int64) (host.ByteRange, error) { return host.ByteRange{}, errFailedRead }, want: errFailedRead},
		{name: "a changed stat", second: func(start int64) (host.ByteRange, error) {
			return host.ByteRange{Content: data[start:], Stat: domain.FileStat{Hash: "h2", Size: 10, ModTime: fixedTime()}}, nil
		}, want: ErrFileChanged},
		{name: "no bytes", second: func(int64) (host.ByteRange, error) { return host.ByteRange{Content: nil, Stat: stat}, nil }, want: io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reads := 0
			pr := &plainReader{stat: stat, size: 10, read: func(start, _ int64) (host.ByteRange, error) {
				reads++
				if reads == 1 {
					return host.ByteRange{Content: data[start : start+3], Stat: stat}, nil
				}
				return tc.second(start)
			}}

			n, err := pr.ReadAt(make([]byte, 8), 0)

			if n != 3 || !errors.Is(err, tc.want) {
				t.Errorf("ReadAt = %d, %v, want the 3 bytes read and %v", n, err, tc.want)
			}
		})
	}
}

var errFailedRead = errors.New("the file cannot be read")
