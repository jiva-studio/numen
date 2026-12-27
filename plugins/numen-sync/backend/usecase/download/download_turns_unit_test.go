package download

import (
	"context"
	"errors"
	"io"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func (u *DownloadFile) countTurns() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.files)
}

func TestDownloadFile_RunsOneDownloadOfAFileAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUnitHarness().use
		fileID := makeFileID(0x51)
		leaveFirst, err := u.takeTurn(t.Context(), unitVault, fileID)
		if err != nil {
			t.Fatal(err)
		}
		acquired := make(chan func())
		go func() {
			leave, err := u.takeTurn(t.Context(), unitVault, fileID)
			if err != nil {
				t.Error(err)
			}
			acquired <- leave
		}()
		synctest.Wait()
		select {
		case <-acquired:
			t.Fatal("a second download took the turn of the file while the first blocked it")
		default:
		}

		leaveFirst()
		leaveSecond := <-acquired

		if got := u.countTurns(); got != 1 {
			t.Errorf("turns = %d while the second download holds its turn, want 1", got)
		}
		leaveSecond()
		if got := u.countTurns(); got != 0 {
			t.Errorf("turns = %d after both downloads ended, want none", got)
		}
	})
}

func TestDownloadFile_ForgetsTheTurnOfADownloadThatEnded(t *testing.T) {
	t.Parallel()
	h := newUnitHarness()
	in := makeWholeInput([]byte("sealed"), []byte("plain"))
	h.blobs.getBlobData, h.cipher.openPlain = []byte("sealed"), []byte("plain")

	if _, err := h.use.Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if err := h.use.Discard(t.Context(), unitVault, in.FileID); err != nil {
		t.Fatal(err)
	}

	if got := h.use.countTurns(); got != 0 {
		t.Errorf("turns = %d after the downloads ended, want none", got)
	}
}

func TestDownloadFile_ReturnsWhenTheContextEndsWhileAnotherDownloadOfTheFileRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("sealed"), []byte("plain"))
		leave, err := h.use.takeTurn(t.Context(), unitVault, in.FileID)
		if err != nil {
			t.Fatal(err)
		}
		defer leave()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, executeErr := h.use.Execute(ctx, in)
		discardErr := h.use.Discard(ctx, unitVault, in.FileID)

		if !errors.Is(executeErr, context.Canceled) || !errors.Is(discardErr, context.Canceled) {
			t.Errorf("Execute = %v and Discard = %v, want both canceled", executeErr, discardErr)
		}
		if h.blobs.getBlobCalls != 0 || len(h.host.storeFor(unitVault).deleteCalls) != 0 {
			t.Errorf("blob reads = %d and deletes = %v, want none", h.blobs.getBlobCalls, h.host.storeFor(unitVault).deleteCalls)
		}
	})
}

func TestStageWhole_CountsTheBytesOfTheBlobOfACountedDownload(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		blob      []byte
		isCounted bool
		want      []int64
	}{
		{name: "a counted blob of one byte", blob: []byte("x"), isCounted: true, want: []int64{1}},
		{name: "a counted empty blob", blob: []byte{}, isCounted: true, want: nil},
		{name: "a blob not counted", blob: []byte("x"), isCounted: false, want: nil},
		{name: "a counted blob with no progress", blob: []byte("x"), isCounted: true, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newUnitHarness()
			progress := &countedProgress{}
			if tc.name != "a counted blob with no progress" {
				h.use.deps.Progress = progress
			}
			in := makeWholeInput(tc.blob, []byte("plain"))
			in.IsCounted = tc.isCounted
			h.blobs.getBlobData, h.cipher.openPlain = tc.blob, []byte("plain")

			if _, err := h.use.Execute(t.Context(), in); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(progress.moved, tc.want) {
				t.Errorf("counts = %v, want %v", progress.moved, tc.want)
			}
		})
	}
}

func TestStageWhole_FailsTheIntegrityOfABlobThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	h := newUnitHarness()
	in := makeWholeInput([]byte("sealed"), nil)
	h.blobs.getBlobData, h.cipher.openErr = []byte("sealed"), errUnitDecode

	_, err := h.use.Execute(t.Context(), in)

	if !errors.Is(err, ErrIntegrity) {
		t.Errorf("Execute = %v, want ErrIntegrity for an empty file whose blob does not open", err)
	}
	if _, isStaged := h.host.storeFor(unitVault).files[note.GetStoredName(in.FileID)]; isStaged {
		t.Error("the blob that does not open was staged")
	}
}

func TestStagePlain_StagesTheBytesInAppendsOfOneMebibyte(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		size int
		want []int
	}{
		{size: 0, want: []int{0}},
		{size: 2 << 20, want: []int{1 << 20, 1 << 20}},
		{size: 2<<20 + 5, want: []int{1 << 20, 1 << 20, 5}},
	} {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.appendErr, store.appendErrAt = errUnitStoreApp, len(tc.want)+1

		if _, err := h.use.StagePlain(t.Context(), unitVault, makeFileID(0x61), make([]byte, tc.size)); err != nil {
			t.Fatal(err)
		}

		var lengths []int
		for _, call := range store.appendCalls {
			lengths = append(lengths, call.length)
		}
		if !slices.Equal(lengths, tc.want) {
			t.Errorf("appends of %d bytes = %v, want %v", tc.size, lengths, tc.want)
		}
	}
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

// overlappingEntries lets the other goroutines run between the read and the write of a change.
type overlappingEntries struct {
	mu      sync.Mutex
	entries *fakeEntries
	onRead  func(id domain.VaultID)
}

func (e *overlappingEntries) ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	e.mu.Lock()
	read, err := e.entries.ReadDownloads(ctx, id)
	e.mu.Unlock()
	e.onRead(id)
	return read, err
}

func (e *overlappingEntries) WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.entries.WriteDownloads(ctx, id, entries)
}

func TestForget_LosesNoChangeOfAnotherFileMadeAtOnce(t *testing.T) {
	h := newUnitHarness()
	const files = byte(40)
	for file := range files {
		h.entries.byVault[unitVault] = append(h.entries.byVault[unitVault], transfer.DownloadEntry{FileID: makeFileID(file)})
	}
	h.use.deps.Entries = &overlappingEntries{entries: h.entries, onRead: func(domain.VaultID) {
		for range 100 {
			runtime.Gosched()
		}
	}}

	var group sync.WaitGroup
	for file := range files {
		group.Go(func() {
			if err := h.use.Forget(t.Context(), unitVault, makeFileID(file)); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	if left := h.entries.byVault[unitVault]; len(left) != 0 {
		t.Errorf("%d entries are left, want none", len(left))
	}
}

func TestForget_DoesNotWaitForAChangeOfAnotherVault(t *testing.T) {
	h := newUnitHarness()
	fileID := makeFileID(1)
	h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileID}}
	h.entries.byVault[unitOtherVault] = []transfer.DownloadEntry{{FileID: fileID}}
	h.use.deps.Entries = &overlappingEntries{entries: h.entries, onRead: func(id domain.VaultID) {
		if id != unitVault {
			return
		}
		if err := h.use.Forget(t.Context(), unitOtherVault, fileID); err != nil {
			t.Error(err)
		}
	}}

	if err := h.use.Forget(t.Context(), unitVault, fileID); err != nil {
		t.Fatal(err)
	}

	if len(h.entries.byVault[unitVault]) != 0 || len(h.entries.byVault[unitOtherVault]) != 0 {
		t.Errorf("entries = %+v, want none in either vault", h.entries.byVault)
	}
}
