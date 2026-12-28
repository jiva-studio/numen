package commit

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/upload"
)

const (
	memPartSize                = 16 << 20
	memVault    domain.VaultID = "Test"
)

var errConnectionDropped = errors.New("the connection dropped")

type memBlob struct {
	partCount int
	done      []int
}

// memMultipart keeps multipart uploads as the sync server does and drops the connection of every upload of one part.
type memMultipart struct {
	mu           sync.Mutex
	blobs        map[string]*memBlob
	reservations int
	puts         []int
	droppedPart  int
}

func (m *memMultipart) dropPart(number int) { m.droppedPart = number }

func (m *memMultipart) Start(_ context.Context, vault []byte, storedSize int64) (transfer.Upload, error) {
	m.reservations++
	id := []byte{0xb1, byte(m.reservations & 0xff)}
	count := int((storedSize + memPartSize - 1) / memPartSize)
	m.blobs[string(id)] = &memBlob{partCount: count, done: nil}
	return transfer.Upload{Vault: vault, URL: "", ExpiresAt: time.Time{}, Blob: id, PartSize: memPartSize, PartCount: count, Done: nil}, nil
}

func (m *memMultipart) Resume(_ context.Context, vault, blob []byte) (transfer.Upload, error) {
	held, ok := m.blobs[string(blob)]
	if !ok {
		return transfer.Upload{}, transfer.ErrUploadGone
	}
	return transfer.Upload{Vault: vault, URL: "", ExpiresAt: time.Time{}, Blob: blob, PartSize: memPartSize, PartCount: held.partCount, Done: slices.Clone(held.done)}, nil
}

func (m *memMultipart) PutPart(_ context.Context, up transfer.Upload, number int, _ []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if number == m.droppedPart {
		return errConnectionDropped
	}
	held, ok := m.blobs[string(up.Blob)]
	if !ok {
		return transfer.ErrUploadGone
	}
	m.puts = append(m.puts, number)
	held.done = append(held.done, number)
	return nil
}

func (m *memMultipart) Finish(context.Context, transfer.Upload) error { return nil }

func (m *memMultipart) Abort(_ context.Context, up transfer.Upload) error {
	delete(m.blobs, string(up.Blob))
	return nil
}

type memUploadEntries struct{ entries []transfer.UploadEntry }

func (m *memUploadEntries) ReadUploads(context.Context, domain.VaultID) ([]transfer.UploadEntry, error) {
	return slices.Clone(m.entries), nil
}

func (m *memUploadEntries) WriteUploads(_ context.Context, _ domain.VaultID, entries []transfer.UploadEntry) error {
	m.entries = slices.Clone(entries)
	return nil
}

type memFile struct {
	ports.Transfers
	stat    domain.FileStat
	content []byte
}

func (m *memFile) ReadBytes(_ context.Context, _ string, start, length int64) (host.ByteRange, error) {
	end := min(start+length, int64(len(m.content)))
	return host.ByteRange{Content: m.content[start:end], Stat: m.stat}, nil
}

type memHost struct {
	ports.Host
	file *memFile
}

func (m *memHost) GetTransfers(domain.VaultID) ports.Transfers { return m.file }

func newVideo(path string, size int) *memFile {
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i*31 + i>>16)
	}
	stat := domain.FileStat{Path: path, Size: int64(size), ModTime: time.Date(2026, time.November, 30, 8, 0, 0, 0, time.UTC), Hash: note.Hash(content)}
	return &memFile{Transfers: nil, stat: stat, content: content}
}

func TestBigUploadOfANewFileResumesAfterAnInterruption(t *testing.T) {
	h := newBatchHarness()
	server := &memMultipart{blobs: map[string]*memBlob{}, reservations: 0, puts: nil, droppedPart: 0}
	entries := &memUploadEntries{entries: nil}
	video := newVideo("Videos/Trip.bin", 65<<20)
	h.run.deps.Uploads = upload.NewUploadFile(upload.Deps{
		Uploads: server, Cipher: blobseal.New(), Entries: entries, Crypto: h.crypto, Host: &memHost{Host: nil, file: video}, Random: rand.Reader, Digests: digest.Sha256{},
	})
	file := transfer.File{Path: video.stat.Path, ModifiedAt: video.stat.ModTime.UnixNano(), Stat: &video.stat}
	input := ports.CommitInput{VaultID: memVault, Vault: h.run.in.Vault, Files: []transfer.File{file}}
	use := NewCommitRevisions(h.run.deps)

	for attempt := 1; attempt <= 2; attempt++ {
		server.dropPart(3)
		if _, err := use.Execute(t.Context(), input); !errors.Is(err, errConnectionDropped) {
			t.Fatalf("attempt %d: err = %v, want the dropped connection", attempt, err)
		}
	}
	server.dropPart(0)
	if len(entries.entries) != 1 {
		t.Errorf("upload entries after two interrupted uploads of one new file = %d, want 1", len(entries.entries))
	}
	outcomes, err := use.Execute(t.Context(), input)

	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		t.Fatalf("outcomes = %+v, want one committed", outcomes)
	}
	slices.Sort(server.puts)
	if want := []int{1, 2, 3, 4, 5}; !slices.Equal(server.puts, want) {
		t.Errorf("parts sent over three attempts = %v, want %v: each part sent once", server.puts, want)
	}
	if server.reservations != 1 {
		t.Errorf("multipart reservations = %d, want the one reservation kept over the interruptions", server.reservations)
	}
	if len(entries.entries) != 0 {
		t.Errorf("upload entries after the commit = %d, want none", len(entries.entries))
	}
	if !bytes.Equal(h.revisions.calls[0].revisions[0].BlobID, []byte{0xb1, 1}) {
		t.Errorf("the revision names blob %x, want the blob of the first reservation", h.revisions.calls[0].revisions[0].BlobID)
	}
	revision := h.revisions.calls[0].revisions[0]
	meta, err := h.run.deps.Metas.OpenVaultMeta(h.run.in.Vault.Key, h.run.in.Vault.ID, revision.FileID, revision.EncryptedMeta)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Path != "Videos/Trip.bin" || meta.Hash != video.stat.Hash || meta.Size != video.stat.Size || meta.Kind != note.KindBinary {
		t.Errorf("meta = %+v, want the path, the hash, the size and the kind of the video", meta)
	}
}

func TestBigUploadReportsAStaleEpochWhenTheServerRefusesTheEpochOfTheShare(t *testing.T) {
	h := newBatchHarness()
	server := &memMultipart{blobs: map[string]*memBlob{}, reservations: 0, puts: nil, droppedPart: 0}
	video := newVideo("Videos/Trip.bin", 65<<20)
	h.run.deps.Uploads = upload.NewUploadFile(upload.Deps{
		Uploads: server, Cipher: blobseal.New(), Entries: &memUploadEntries{entries: nil}, Crypto: h.crypto, Host: &memHost{Host: nil, file: video}, Random: rand.Reader, Digests: digest.Sha256{},
	})
	h.revisions.commitFn = func(_ int, _ []byte, revisions []*note.Revision) (note.CommitResult, error) {
		return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{{FileID: revisions[0].FileID, Kind: note.ConflictShareEpoch}}}, nil
	}
	file := transfer.File{Path: video.stat.Path, ModifiedAt: video.stat.ModTime.UnixNano(), Stat: &video.stat}

	outcomes, err := NewCommitRevisions(h.run.deps).Execute(t.Context(), ports.CommitInput{VaultID: memVault, Vault: h.run.in.Vault, Files: []transfer.File{file}})

	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %d, want 1", len(outcomes))
	}
	if got := outcomes[0]; got.Status != transfer.StaleEpoch {
		t.Errorf("status = %v with head %v, want StaleEpoch (%v) for a conflict of the share epoch", got.Status, got.Head, transfer.StaleEpoch)
	}
}

func TestBigUploadOfANewFileDropsItsUploadWhenThePathIsTaken(t *testing.T) {
	h := newBatchHarness()
	server := &memMultipart{blobs: map[string]*memBlob{}, reservations: 0, puts: nil, droppedPart: 0}
	entries := &memUploadEntries{entries: nil}
	video := newVideo("Videos/Trip.bin", 65<<20)
	h.run.deps.Uploads = upload.NewUploadFile(upload.Deps{
		Uploads: server, Cipher: blobseal.New(), Entries: entries, Crypto: h.crypto, Host: &memHost{Host: nil, file: video}, Random: rand.Reader, Digests: digest.Sha256{},
	})
	h.revisions.commitFn = func(_ int, _ []byte, revisions []*note.Revision) (note.CommitResult, error) {
		return note.CommitResult{IsCommitted: false, Conflicts: []note.RevisionConflict{{FileID: revisions[0].FileID, Kind: note.ConflictPathTaken, ExistingFileID: []byte("other-file-id-16")}}}, nil
	}
	file := transfer.File{Path: video.stat.Path, ModifiedAt: video.stat.ModTime.UnixNano(), Stat: &video.stat}

	outcomes, err := NewCommitRevisions(h.run.deps).Execute(t.Context(), ports.CommitInput{VaultID: memVault, Vault: h.run.in.Vault, Files: []transfer.File{file}})

	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 1 || outcomes[0].Status != transfer.PathTaken {
		t.Fatalf("outcomes = %+v, want one PathTaken", outcomes)
	}
	if len(entries.entries) != 0 {
		t.Errorf("upload entries after a clash on the path of a new file = %d, want none", len(entries.entries))
	}
	if len(server.blobs) != 0 {
		t.Errorf("open multipart reservations after a clash on the path of a new file = %d, want none", len(server.blobs))
	}
}

func TestBigUploadReportsAFileOverTheSizeLimitAndCommitsTheNextFile(t *testing.T) {
	h := newBatchHarness()
	server := &memMultipart{blobs: map[string]*memBlob{}, reservations: 0, puts: nil, droppedPart: 0}
	stat := domain.FileStat{Path: "Videos/Huge.bin", Size: syncprotocol.MaxMultipartSize + 1, ModTime: time.Date(2026, time.November, 30, 8, 0, 0, 0, time.UTC), Hash: "not read"}
	h.run.deps.Uploads = upload.NewUploadFile(upload.Deps{
		Uploads: server, Cipher: blobseal.New(), Entries: &memUploadEntries{entries: nil}, Crypto: h.crypto, Host: &memHost{Host: nil, file: nil}, Random: rand.Reader, Digests: digest.Sha256{},
	})
	files := []transfer.File{{Path: stat.Path, ModifiedAt: 1, Stat: &stat}, {Path: "Shopping list.md", Content: []byte("milk")}}

	outcomes, err := NewCommitRevisions(h.run.deps).Execute(t.Context(), ports.CommitInput{VaultID: memVault, Vault: h.run.in.Vault, Files: files})

	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 2 || outcomes[0].Status != transfer.TooLarge || outcomes[0].Path != "Videos/Huge.bin" || outcomes[1].Status != transfer.Committed {
		t.Errorf("outcomes = %+v, want the first file reported as too large and the note committed", outcomes)
	}
	if server.reservations != 0 {
		t.Errorf("multipart reservations = %d, want none", server.reservations)
	}
}
