package resolveconflict_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"runtime"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
)

const (
	video     = "Videos/Trip.mp4"
	videoCopy = "Videos/Trip (conflict 2026-11-23).mp4"
	videoSize = 96 << 20
)

// streamingHost serves a large local file by ranges and keeps only the hash of the bytes written, so the heap the use
// case holds is what a test measures. It reads the live heap at every write.
type streamingHost struct {
	ports.Host
	source *synctest.Source

	mu      sync.Mutex
	staged  map[string]hash.Hash
	placed  map[string]string
	reads   int
	maxRead int64
	peak    uint64
}

func newStreamingHost(source *synctest.Source) *streamingHost {
	return &streamingHost{
		Host: synctest.Host{Root: hosttest.New(string(vaultID)), Names: nil}, source: source, mu: sync.Mutex{},
		staged: map[string]hash.Hash{}, placed: map[string]string{}, reads: 0, maxRead: 0, peak: 0,
	}
}

func (h *streamingHost) measure() {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	h.peak = max(h.peak, stats.HeapAlloc)
}

func (h *streamingHost) GetFiles(domain.VaultID) ports.Files { return streamingFiles{host: h} }

func (h *streamingHost) GetTransfers(domain.VaultID) ports.Transfers {
	return streamingTransfers{host: h}
}

func (h *streamingHost) Store(domain.VaultID) ports.Store { return streamingStore{host: h} }

type streamingFiles struct {
	ports.Files
	host *streamingHost
}

func (f streamingFiles) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	f.host.mu.Lock()
	defer f.host.mu.Unlock()
	if path == f.host.source.GetPath() {
		return f.host.source.GetStat(), nil
	}
	if sum, isPlaced := f.host.placed[path]; isPlaced {
		return domain.FileStat{Path: path, Kind: "", Size: videoSize, ModTime: synctest.GetStart(), FileID: 0, Hash: sum, Version: 0}, nil
	}
	return domain.FileStat{}, host.ErrNotExist
}

func (f streamingFiles) Read(_ context.Context, path string) ([]byte, domain.FileStat, error) {
	if path != f.host.source.GetPath() {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return f.host.source.GetBytes(0, videoSize), f.host.source.GetStat(), nil
}

func (f streamingFiles) Create(_ context.Context, path string, content []byte) error {
	f.host.mu.Lock()
	defer f.host.mu.Unlock()
	f.host.measure()
	sum := sha256.Sum256(content)
	f.host.placed[path] = hex.EncodeToString(sum[:])
	return nil
}

type streamingTransfers struct {
	ports.Transfers
	host *streamingHost
}

func (t streamingTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	t.host.mu.Lock()
	t.host.reads++
	t.host.maxRead = max(t.host.maxRead, length)
	t.host.mu.Unlock()
	if path != t.host.source.GetPath() {
		return host.ByteRange{}, host.ErrNotExist
	}
	return t.host.source.ReadBytes(ctx, start, length)
}

func (t streamingTransfers) PlaceFile(_ context.Context, name, path, expectedHash string, baseline *domain.FileStat) (domain.FileStat, error) {
	t.host.mu.Lock()
	defer t.host.mu.Unlock()
	t.host.measure()
	staged, isStaged := t.host.staged[name]
	switch {
	case !isStaged:
		return domain.FileStat{}, host.ErrNotExist
	case hex.EncodeToString(staged.Sum(nil)) != expectedHash:
		return domain.FileStat{}, host.ErrHashMismatch
	case baseline == nil && t.host.placed[path] != "":
		return domain.FileStat{}, host.ErrAlreadyExists
	}
	delete(t.host.staged, name)
	t.host.placed[path] = expectedHash
	return domain.FileStat{}, nil
}

type streamingStore struct {
	ports.Store
	host *streamingHost
}

func (s streamingStore) Write(_ context.Context, name string, content []byte) error {
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	s.host.staged[name] = sha256.New()
	s.host.staged[name].Write(content)
	return nil
}

func (s streamingStore) Append(_ context.Context, name string, content []byte) error {
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	s.host.measure()
	staged, isStaged := s.host.staged[name]
	if !isStaged {
		staged = sha256.New()
		s.host.staged[name] = staged
	}
	staged.Write(content)
	return nil
}

func (s streamingStore) Delete(_ context.Context, name string) error {
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	delete(s.host.staged, name)
	return nil
}

func (h *streamingHost) getStagedCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.staged)
}

func newVideoInput(source *synctest.Source, replaced *int) ports.ConflictInput {
	stat := source.GetStat()
	return ports.ConflictInput{
		Vault: vaultID, Path: video, Local: ports.FileSide{Hash: stat.Hash, Stat: stat},
		Head: ports.HeadSide{Hash: "", Size: 0, Replace: func(context.Context, domain.FileStat) error {
			*replaced++
			return nil
		}},
		Day: synctest.GetStart(),
	}
}

func TestResolve_KeepsALargeLocalFileInACopyWithoutHoldingItInMemory(t *testing.T) {
	source := synctest.NewSource(video, videoSize, 1, synctest.GetStart())
	h := newStreamingHost(source)
	res := resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: h})
	var replaced int
	in := newVideoInput(source, &replaced)
	h.measure()
	before := h.peak

	outcome, err := res.Execute(t.Context(), in)

	if err != nil {
		t.Fatal(err)
	}
	if got := h.placed[videoCopy]; outcome.Copy != videoCopy || got != source.GetStat().Hash {
		t.Errorf("copy %q holds the hash %q, want %q to hold the local file", outcome.Copy, got, videoCopy)
	}
	if replaced != 1 {
		t.Errorf("the head replaced the file %d times, want once", replaced)
	}
	if held, limit := h.peak-before, uint64(4*host.MaxReadBytes); held > limit {
		t.Errorf("the copy held %d bytes of the heap at once, want at most %d for a file of %d bytes", held, limit, videoSize)
	}
	if h.maxRead > host.MaxReadBytes {
		t.Errorf("the largest read asked for %d bytes, want at most %d", h.maxRead, host.MaxReadBytes)
	}
}

func TestResolve_KeepsTheConflictWhenTheLocalFileChangesWhileItIsCopied(t *testing.T) {
	source := synctest.NewSource(video, videoSize, 1, synctest.GetStart())
	h := newStreamingHost(source)
	changed := synctest.NewSource(video, videoSize, 2, synctest.GetStart())
	res := resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: changedAfterFirstRead{streamingHost: h, changed: changed}})
	var replaced int

	_, err := res.Execute(t.Context(), newVideoInput(source, &replaced))

	if err == nil || replaced != 0 {
		t.Errorf("error = %v with the head written %d times, want an error and the local file kept", err, replaced)
	}
	if got := h.placed[videoCopy]; got != "" {
		t.Errorf("copy holds the hash %q, want no copy of a file that changed", got)
	}
	if got := h.getStagedCount(); got != 0 {
		t.Errorf("%d staged files are left, want none", got)
	}
}

// changedAfterFirstRead serves the file as it was for the first range and as another file after it.
type changedAfterFirstRead struct {
	*streamingHost
	changed *synctest.Source
}

func (c changedAfterFirstRead) GetTransfers(id domain.VaultID) ports.Transfers {
	return changedTransfers{Transfers: c.streamingHost.GetTransfers(id), host: c.streamingHost, changed: c.changed}
}

type changedTransfers struct {
	ports.Transfers
	host    *streamingHost
	changed *synctest.Source
}

func (t changedTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	if start == 0 {
		return t.Transfers.ReadBytes(ctx, path, start, length)
	}
	if path != t.changed.GetPath() {
		return host.ByteRange{}, errors.New("read of another file")
	}
	return t.changed.ReadBytes(ctx, start, length)
}
