package pulltest

import (
	"bytes"
	"context"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Blobs is the blobs of the server by id. It counts the most reads at once; with Gather above one a read waits, up to
// gatherWait, for Gather reads to be on their way at once. Located is the blobs each LocateBlobs call asked for.
type Blobs struct {
	Bodies     map[string][]byte
	Err        error
	Gather     int
	MostAtOnce int
	Located    [][][]byte
	mu         sync.Mutex
	inFlight   int
	gathered   chan struct{}
}

// gatherWait is how long a read of Blobs waits for the others of a gather before it goes on alone.
const gatherWait = 2 * time.Second

func (f *Blobs) GetBlob(ctx context.Context, _, blobID []byte) ([]byte, error) {
	defer f.enter(ctx)()
	if f.Err != nil {
		return nil, f.Err
	}
	body, isFound := f.Bodies[string(blobID)]
	if !isFound {
		return nil, transfer.ErrBlobMissing
	}
	return body, nil
}

func (f *Blobs) OpenBlob(_ context.Context, _, _ []byte, _ int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

func (f *Blobs) LocateBlobs(_ context.Context, _ []byte, blobs [][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Located = append(f.Located, slices.Clone(blobs))
}

func (f *Blobs) enter(ctx context.Context) func() {
	f.mu.Lock()
	if f.gathered == nil {
		f.gathered = make(chan struct{})
	}
	f.inFlight++
	f.MostAtOnce = max(f.MostAtOnce, f.inFlight)
	if f.inFlight == f.Gather {
		close(f.gathered)
	}
	gathered, gather := f.gathered, f.Gather
	f.mu.Unlock()
	if gather > 1 {
		select {
		case <-gathered:
		case <-ctx.Done():
		case <-time.After(gatherWait):
		}
	}
	return func() {
		f.mu.Lock()
		f.inFlight--
		f.mu.Unlock()
	}
}

// ByteCounter counts the bytes a pull must bring down and brought down, for every vault together.
type ByteCounter struct {
	mu      sync.Mutex
	pending int64
	moved   int64
}

func (f *ByteCounter) AddPendingBytes(_ domain.VaultID, n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pending += n
}

func (f *ByteCounter) AddMovedBytes(_ domain.VaultID, n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.moved += n
}

func (f *ByteCounter) GetMovedBytes(_ domain.VaultID) (moved, pending int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.moved, f.pending
}
