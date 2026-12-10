package download

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// gatheredParts serves the parts of a blob and counts the most requests on their way at once; each request waits, up
// to a second, for gather requests to be on their way together.
type gatheredParts struct {
	blob       []byte
	gather     int
	mu         sync.Mutex
	inFlight   int
	mostAtOnce int
	froms      []int64
	gathered   chan struct{}
}

func (g *gatheredParts) GetBlobPart(ctx context.Context, _, _ []byte, from, size int64) ([]byte, error) {
	g.mu.Lock()
	g.inFlight++
	g.mostAtOnce = max(g.mostAtOnce, g.inFlight)
	g.froms = append(g.froms, from)
	if g.inFlight == g.gather {
		close(g.gathered)
	}
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.inFlight--
		g.mu.Unlock()
	}()
	select {
	case <-g.gathered:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
	}
	return bytes.Clone(g.blob[from : from+size]), nil
}

func TestPartReader_ReadsFourPartsOfABigBlobAtOnceAndReturnsThemInOrder(t *testing.T) {
	blob := make([]byte, 5*partSize+123)
	for i := range blob {
		blob[i] = byte(i * 7)
	}
	parts := &gatheredParts{blob: blob, gather: partsAtOnce, gathered: make(chan struct{})}
	reader := newPartReader(t.Context(), parts, transfer.DownloadInput{BlobSize: uint64(len(blob))}, 100)

	got, err := io.ReadAll(reader)
	if closeErr := reader.Close(); err == nil {
		err = closeErr
	}

	if err != nil || !bytes.Equal(got, blob[100:]) {
		t.Fatalf("read %d bytes (%v), want the %d bytes of the blob from byte 100", len(got), err, len(blob)-100)
	}
	if parts.mostAtOnce != partsAtOnce {
		t.Errorf("most parts on their way at once = %d, want %d", parts.mostAtOnce, partsAtOnce)
	}
	if len(parts.froms) != 6 {
		t.Errorf("parts asked = %v, want 6 parts of up to %d bytes", parts.froms, partSize)
	}
}

func TestPartReader_FailsFromThePartThatFailed(t *testing.T) {
	failure := io.ErrUnexpectedEOF
	parts := failingParts{failAt: partSize, err: failure}
	reader := newPartReader(t.Context(), parts, transfer.DownloadInput{BlobSize: 3 * partSize}, 0)
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	})

	got, err := io.ReadAll(reader)

	if !errors.Is(err, failure) || len(got) != partSize {
		t.Errorf("read %d bytes (%v), want the first part and then %v", len(got), err, failure)
	}
}

type failingParts struct {
	failAt int64
	err    error
}

func (f failingParts) GetBlobPart(_ context.Context, _, _ []byte, from, size int64) ([]byte, error) {
	if from == f.failAt {
		return nil, f.err
	}
	return make([]byte, size), nil
}
