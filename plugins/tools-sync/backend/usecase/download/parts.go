package download

import (
	"context"
	"io"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// partSize and partsAtOnce are the parts a blob too big to read whole comes in, and how many of them are on their way
// or read and not yet taken at once.
const (
	partSize    = 16 << 20
	partsAtOnce = 4
)

// partResult is one part of a blob as it came, or the failure of its request.
type partResult struct {
	content []byte
	err     error
}

// partReader reads a blob from one byte to its end in parts of partSize, up to partsAtOnce of them at once, and gives
// their bytes in order. A part that failed fails every read from it on.
type partReader struct {
	cancel  context.CancelFunc
	stopped <-chan struct{}
	parts   []chan partResult
	slots   chan struct{}
	group   sync.WaitGroup
	current []byte
	next    int
	failure error
}

func newPartReader(ctx context.Context, source ports.BlobParts, in transfer.DownloadInput, from int64) *partReader {
	size := checkedint.ClampUint64ToInt64(in.BlobSize)
	count := 0
	if from < size {
		count = int((size - from + partSize - 1) / partSize)
	}
	ctx, cancel := context.WithCancel(ctx)
	r := &partReader{
		cancel: cancel, stopped: ctx.Done(), parts: make([]chan partResult, count), slots: make(chan struct{}, partsAtOnce),
		group: sync.WaitGroup{}, current: nil, next: 0, failure: nil,
	}
	for i := range r.parts {
		r.parts[i] = make(chan partResult, 1)
	}
	r.group.Go(func() { r.fetchParts(ctx, source, in, from, size) })
	return r
}

func (r *partReader) fetchParts(ctx context.Context, source ports.BlobParts, in transfer.DownloadInput, from, size int64) {
	for i := range r.parts {
		select {
		case r.slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		start := from + int64(i)*partSize
		r.group.Go(func() {
			content, err := source.GetBlobPart(ctx, in.RemoteID, in.BlobID, start, min(partSize, size-start))
			r.parts[i] <- partResult{content: content, err: err}
		})
	}
}

// Read gives the bytes of the parts in order, waiting for the next part when the current one is read.
func (r *partReader) Read(p []byte) (int, error) {
	for len(r.current) == 0 {
		if r.failure != nil {
			return 0, r.failure
		}
		if r.next == len(r.parts) {
			return 0, io.EOF
		}
		r.takePart()
	}
	n := copy(p, r.current)
	r.current = r.current[n:]
	return n, nil
}

// takePart waits for the next part and frees the slot of the part before it, which is read.
func (r *partReader) takePart() {
	select {
	case result := <-r.parts[r.next]:
		r.current, r.failure = result.content, result.err
	case <-r.stopped:
		r.failure = context.Canceled
		return
	}
	if r.next > 0 {
		<-r.slots
	}
	r.next++
}

// Close stops the parts on their way and waits for them.
func (r *partReader) Close() error {
	r.cancel()
	r.group.Wait()
	return nil
}
