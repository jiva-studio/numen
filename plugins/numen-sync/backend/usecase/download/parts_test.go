package download

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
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

// blockedParts serves each part of a blob as one byte once the test releases it, and counts the parts requested and the
// requests still on their way.
type blockedParts struct {
	mu         sync.Mutex
	froms      []int64
	sizes      []int64
	release    []chan struct{}
	inFlight   int
	isReleased bool
}

func newBlockedParts(count int) *blockedParts {
	p := &blockedParts{release: make([]chan struct{}, count)}
	for i := range p.release {
		p.release[i] = make(chan struct{})
	}
	return p
}

func (p *blockedParts) GetBlobPart(ctx context.Context, _, _ []byte, from, size int64) ([]byte, error) {
	p.mu.Lock()
	index := int(from / (16 << 20))
	p.froms, p.sizes = append(p.froms, from), append(p.sizes, size)
	p.inFlight++
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.inFlight--
		p.mu.Unlock()
	}()
	select {
	case <-p.getRelease(index):
		return []byte(strconv.Itoa(index)), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p *blockedParts) countRequests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.froms)
}

func (p *blockedParts) releaseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isReleased = true
}

func (p *blockedParts) getRelease(index int) <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isReleased {
		released := make(chan struct{})
		close(released)
		return released
	}
	return p.release[index]
}

func readByte(t *testing.T, r *partReader) byte {
	t.Helper()
	b := make([]byte, 1)
	if _, err := r.Read(b); err != nil {
		t.Fatal(err)
	}
	return b[0]
}

func TestPartReader_AsksForPartsOf16MiB(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		size  uint64
		from  int64
		froms []int64
		sizes []int64
	}{
		{name: "two whole parts", size: 32 << 20, froms: []int64{0, 16 << 20}, sizes: []int64{16 << 20, 16 << 20}},
		{name: "two parts and a byte", size: 32<<20 + 1, froms: []int64{0, 16 << 20, 32 << 20}, sizes: []int64{16 << 20, 16 << 20, 1}},
		{name: "two parts from byte 100", size: 32<<20 + 100, from: 100, froms: []int64{100, 16<<20 + 100}, sizes: []int64{16 << 20, 16 << 20}},
		{name: "nothing from the end", size: 32 << 20, from: 32 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parts := newBlockedParts(len(tc.froms))
			parts.releaseAll()
			reader := newPartReader(t.Context(), parts, transfer.DownloadInput{BlobSize: tc.size}, tc.from)

			if _, err := io.ReadAll(reader); err != nil {
				t.Fatal(err)
			}
			if closeErr := reader.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}

			slices.Sort(parts.froms)
			slices.Sort(parts.sizes)
			slices.Sort(tc.sizes)
			if !slices.Equal(parts.froms, tc.froms) || !slices.Equal(parts.sizes, tc.sizes) {
				t.Errorf("parts requested from %v of sizes %v, want from %v of sizes %v", parts.froms, parts.sizes, tc.froms, tc.sizes)
			}
		})
	}
}

func TestPartReader_LimitsThePartsInFlightOrUnreadToFour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parts := newBlockedParts(6)
		reader := newPartReader(t.Context(), parts, transfer.DownloadInput{BlobSize: 6 * 16 << 20}, 0)
		defer func() {
			if err := reader.Close(); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		if got := parts.countRequests(); got != 4 {
			t.Fatalf("parts requested at once = %d, want 4", got)
		}

		close(parts.release[0])
		if got := readByte(t, reader); got != '0' {
			t.Fatalf("first byte = %d, want the byte of part 0", got)
		}
		synctest.Wait()
		if got := parts.countRequests(); got != 4 {
			t.Fatalf("parts requested while part 0 is read = %d, want 4", got)
		}

		close(parts.release[1])
		if got := readByte(t, reader); got != '1' {
			t.Fatalf("second byte = %d, want the byte of part 1", got)
		}
		synctest.Wait()
		if got := parts.countRequests(); got != 5 {
			t.Errorf("parts requested once part 1 is acquired = %d, want 5", got)
		}
	})
}

func TestPartReader_EndsThePartsOnTheirWayWhenItCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parts := newBlockedParts(3)
		reader := newPartReader(t.Context(), parts, transfer.DownloadInput{BlobSize: 3 * 16 << 20}, 0)
		synctest.Wait()

		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}

		parts.mu.Lock()
		defer parts.mu.Unlock()
		if parts.inFlight != 0 {
			t.Errorf("requests on their way after Close = %d, want none", parts.inFlight)
		}
	})
}
