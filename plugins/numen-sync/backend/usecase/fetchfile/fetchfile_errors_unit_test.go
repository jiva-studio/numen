package fetchfile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestFetchFile_BlobAndPlaceErrorPaths(t *testing.T) {
	t.Parallel()

	t.Run("zero blob size returns ErrCorruptBlob", func(t *testing.T) {
		t.Parallel()
		h := newFetchHarness(t, "Zero.pdf", []byte("a"))
		h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Zero.pdf", []byte("a"), 0, 0, h.vaultKey)
		if err := h.uc.Execute(t.Context(), testFetchVault, "Zero.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("err = %v, want %v", err, note.ErrCorruptBlob)
		}
	})

	t.Run("store Read, Append, and Write errors propagate", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h1.store.readErr = errFakeRead
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeRead) {
			t.Fatalf("store.Read err = %v, want %v", err, errFakeRead)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h2.store.appendErr = errFakeFetchBoom
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("store.Append err = %v, want %v", err, errFakeFetchBoom)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h3.store.writeErr = errFakeFetchBoom
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("store.Write err = %v, want %v", err, errFakeFetchBoom)
		}
	})

	t.Run("OpenBlob missing, read error, close error, and premature EOF", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h1.blobs.openErr = ErrBlobMissing
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrBlobMissing) {
			t.Fatalf("ErrBlobMissing: err = %v", err)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h2.blobs.readErr = errFakeRead
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeRead) {
			t.Fatalf("body read: err = %v, want %v", err, errFakeRead)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h3.blobs.closeErr = errFakeClose
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeClose) {
			t.Fatalf("body close: err = %v, want %v", err, errFakeClose)
		}

		h4 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h4.blobs.emptyEOF = true
		if err := h4.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("premature EOF: err = %v, want %v", err, note.ErrCorruptBlob)
		}
	})

	t.Run("corrupt blob drops part file", func(t *testing.T) {
		t.Parallel()
		h := newFetchHarness(t, "Corrupt.pdf", []byte("abc"))
		h.opener.err = errFakeFetchBoom
		if err := h.uc.Execute(t.Context(), testFetchVault, "Corrupt.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("err = %v, want %v", err, note.ErrCorruptBlob)
		}
		if h.store.has(note.GetFetchPartName(h.blobID)) {
			t.Fatal("expected part file to be dropped on corrupt blob")
		}
		if h.absent.fillCalls != 0 || len(h.absent.listed) != 1 {
			t.Fatalf("fillCalls=%d listed=%v, want nothing placed and the file still listed", h.absent.fillCalls, h.absent.listed)
		}
	})

	t.Run("FillFile ErrHashMismatch drops part while other FillFile error keeps part", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "Hash.pdf", []byte("abc"))
		h1.absent.fillErr = host.ErrHashMismatch
		if err := h1.uc.Execute(t.Context(), testFetchVault, "Hash.pdf"); !errors.Is(err, host.ErrHashMismatch) {
			t.Fatalf("err = %v, want %v", err, host.ErrHashMismatch)
		}
		if h1.store.has(note.GetFetchPartName(h1.blobID)) || h1.store.has(note.GetFetchPlainName(h1.fileID)) {
			t.Fatal("expected both part and plain files deleted on ErrHashMismatch")
		}

		h2 := newFetchHarness(t, "Temp.pdf", []byte("abc"))
		h2.absent.fillErr = errFakeFill
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Temp.pdf"); !errors.Is(err, errFakeFill) {
			t.Fatalf("err = %v, want %v", err, errFakeFill)
		}
		if !h2.store.has(note.GetFetchPartName(h2.blobID)) {
			t.Fatal("expected part file kept on non-hash FillFile error")
		}
		if h2.store.has(note.GetFetchPlainName(h2.fileID)) {
			t.Fatal("expected plain file deleted on FillFile error")
		}
	})
}

func TestFetchFile_LargeFileStagerPath(t *testing.T) {
	t.Parallel()

	t.Run("blob above BigFileLimit delegates to Stager, sets IsStaged progress, and cleans up", func(t *testing.T) {
		t.Parallel()
		plain := []byte("large-stub")
		h := newFetchHarness(t, "Big.bin", plain)
		bigSize := uint64(note.BigFileLimit) + 1
		h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Big.bin", plain, bigSize, 0, h.vaultKey)
		h.store.files[h.stager.stagedName] = slices.Clone(plain)

		var sawStaged bool
		h.stager.onExec = func(ctx context.Context, _ transfer.DownloadInput) (string, error) {
			prog, ok := h.uc.GetProgress(testFetchVault, "Big.bin")
			sawStaged = ok && prog.IsStaged && prog.Vault == testFetchVault && prog.Total == int64(len(plain))
			return h.stager.stagedName, nil
		}

		if err := h.uc.Execute(t.Context(), testFetchVault, "Big.bin"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !sawStaged {
			t.Fatal("expected GetProgress to report IsStaged=true during large download")
		}
		if h.stager.execCalls != 1 || h.stager.forgetCalls != 1 {
			t.Fatalf("execCalls=%d forgetCalls=%d, want 1 and 1", h.stager.execCalls, h.stager.forgetCalls)
		}
		if h.stager.lastInput.BlobSize != bigSize || h.stager.lastInput.Path != "Big.bin" || h.stager.lastInput.Key != h.fileKey {
			t.Fatalf("DownloadInput = %+v", h.stager.lastInput)
		}
		if !slices.Equal(h.stager.heldNames, []string{note.GetStoredName(h.fileID)}) || h.stager.releasedCnt != 1 {
			t.Fatalf("held=%v released=%d", h.stager.heldNames, h.stager.releasedCnt)
		}
		if h.store.has(h.stager.stagedName) {
			t.Fatal("expected staged file deleted after fill")
		}
	})

	t.Run("Stager ErrIntegrity wraps ErrCorruptBlob and generic error skips FillFile", func(t *testing.T) {
		t.Parallel()
		plain := []byte("large-stub")
		bigSize := uint64(note.BigFileLimit) + 1

		h1 := newFetchHarness(t, "Big.bin", plain)
		h1.revisions.pages[0].Changes[0] = h1.makeStoredRevision(t, 1, h1.fileID, h1.blobID, "Big.bin", plain, bigSize, 0, h1.vaultKey)
		h1.stager.execErr = transfer.ErrIntegrity
		err := h1.uc.Execute(t.Context(), testFetchVault, "Big.bin")
		if !errors.Is(err, note.ErrCorruptBlob) || !errors.Is(err, transfer.ErrIntegrity) {
			t.Fatalf("err = %v, want both ErrCorruptBlob and ErrIntegrity", err)
		}

		h2 := newFetchHarness(t, "Big.bin", plain)
		h2.revisions.pages[0].Changes[0] = h2.makeStoredRevision(t, 1, h2.fileID, h2.blobID, "Big.bin", plain, bigSize, 0, h2.vaultKey)
		h2.stager.execErr = errFakeFetchBoom
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Big.bin"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("err = %v, want %v", err, errFakeFetchBoom)
		}
		if h2.absent.fillCalls != 0 || h2.stager.forgetCalls != 0 {
			t.Fatalf("fillCalls=%d forgetCalls=%d, want 0", h2.absent.fillCalls, h2.stager.forgetCalls)
		}
	})

	t.Run("large FillFile failure keeps the staged file and its download state", func(t *testing.T) {
		t.Parallel()
		plain := []byte("large-stub")
		bigSize := uint64(note.BigFileLimit) + 1
		h := newFetchHarness(t, "Big.bin", plain)
		h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Big.bin", plain, bigSize, 0, h.vaultKey)
		h.absent.fillErr = errFakeFill
		h.store.files[h.stager.stagedName] = slices.Clone(plain)

		err := h.uc.Execute(t.Context(), testFetchVault, "Big.bin")
		if !errors.Is(err, errFakeFill) {
			t.Fatalf("err = %v, want errFakeFill", err)
		}
		if h.stager.forgetCalls != 0 {
			t.Fatalf("forgetCalls = %d, want 0", h.stager.forgetCalls)
		}
		if !h.store.has(h.stager.stagedName) {
			t.Fatal("expected the staged file to stay for the next try")
		}
	})
}

func TestFetchFile_ConcurrencyProgressCancellationAndClose(t *testing.T) {
	t.Parallel()

	t.Run("concurrent callers share one download and clamp progress to total", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			plain := []byte("shared-bytes-1234567890")
			h := newFetchHarness(t, "Shared.pdf", plain)
			// Entry size smaller than blob size tests min(bytes, total) clamping.
			h.absent.listed[0].Size = 10

			entered := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			releaseWorker := func() { releaseOnce.Do(func() { close(release) }) }
			defer releaseWorker()

			h.blobs.onOpen = func(ctx context.Context, _ int64) error {
				close(entered)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}

			errs := make(chan error, 2)
			go func() { errs <- h.uc.Execute(t.Context(), testFetchVault, "Shared.pdf") }()
			<-entered

			// Verify GetProgress while running (and false for another path/vault), plus clamping when bytes > total.
			if prog, ok := h.uc.GetProgress(testFetchVault, "Shared.pdf"); !ok || prog.Total != 10 || prog.Bytes != 0 || prog.IsStaged {
				t.Fatalf("prog = %+v (ok=%v)", prog, ok)
			}
			h.uc.mu.Lock()
			h.uc.running[string(testFetchVault)+"\x00Shared.pdf"].progress.SetBytes(25)
			h.uc.mu.Unlock()
			if prog, ok := h.uc.GetProgress(testFetchVault, "Shared.pdf"); !ok || prog.Bytes != 10 || prog.Total != 10 {
				t.Fatalf("clamped prog = %+v (ok=%v), want Bytes=10 Total=10", prog, ok)
			}
			if _, ok := h.uc.GetProgress(testFetchVault, "Other.pdf"); ok {
				t.Fatal("expected false for unrelated path")
			}
			if _, ok := h.uc.GetProgress("other-vault", "Shared.pdf"); ok {
				t.Fatal("expected false for unrelated vault")
			}

			// Second caller joins the same in-flight download.
			go func() { errs <- h.uc.Execute(t.Context(), testFetchVault, "Shared.pdf") }()
			synctest.Wait()

			h.uc.mu.Lock()
			own := h.uc.running[string(testFetchVault)+"\x00Shared.pdf"]
			waiters := 0
			if own != nil {
				waiters = own.waiters
			}
			h.uc.mu.Unlock()
			if waiters != 2 {
				t.Fatalf("waiters = %d, want 2", waiters)
			}

			releaseWorker()
			for range 2 {
				if err := <-errs; err != nil {
					t.Fatalf("caller err = %v, want nil", err)
				}
			}
			if h.absent.listCalls != 1 {
				t.Fatalf("listCalls = %d, want 1 (deduplicated)", h.absent.listCalls)
			}
		})
	})

	t.Run("canceling first caller keeps download alive for second caller", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			plain := []byte("keep-alive")
			h := newFetchHarness(t, "Keep.pdf", plain)

			entered := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			releaseWorker := func() { releaseOnce.Do(func() { close(release) }) }
			defer releaseWorker()

			h.blobs.onOpen = func(ctx context.Context, _ int64) error {
				close(entered)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}

			ctx1, cancel1 := context.WithCancel(t.Context())
			err1 := make(chan error, 1)
			err2 := make(chan error, 1)
			go func() { err1 <- h.uc.Execute(ctx1, testFetchVault, "Keep.pdf") }()
			<-entered
			go func() { err2 <- h.uc.Execute(t.Context(), testFetchVault, "Keep.pdf") }()
			synctest.Wait()

			h.uc.mu.Lock()
			own := h.uc.running[string(testFetchVault)+"\x00Keep.pdf"]
			waiters := 0
			if own != nil {
				waiters = own.waiters
			}
			h.uc.mu.Unlock()
			if waiters != 2 {
				t.Fatalf("waiters = %d, want 2", waiters)
			}

			cancel1()
			if err := <-err1; !errors.Is(err, context.Canceled) {
				t.Fatalf("first caller err = %v, want context.Canceled", err)
			}
			releaseWorker()
			if err := <-err2; err != nil {
				t.Fatalf("second caller err = %v, want nil", err)
			}
		})
	})

	t.Run("canceling sole caller drains download and new caller waits then starts fresh", func(t *testing.T) {
		t.Parallel()
		plain := []byte("restart")
		h := newFetchHarness(t, "Restart.pdf", plain)

		firstEntered := make(chan struct{})
		allowFirstExit := make(chan struct{})
		var openCount int
		var mu sync.Mutex
		h.blobs.onOpen = func(ctx context.Context, _ int64) error {
			mu.Lock()
			openCount++
			n := openCount
			mu.Unlock()
			if n == 1 {
				close(firstEntered)
				<-ctx.Done()
				<-allowFirstExit
				return ctx.Err()
			}
			return nil
		}

		ctx1, cancel1 := context.WithCancel(t.Context())
		err1 := make(chan error, 1)
		go func() { err1 <- h.uc.Execute(ctx1, testFetchVault, "Restart.pdf") }()
		<-firstEntered

		cancel1()
		if err := <-err1; !errors.Is(err, context.Canceled) {
			t.Fatalf("first caller err = %v, want context.Canceled", err)
		}

		// Caller 2 arrives while download 1 has waiters == 0 and cancels while waiting for drain.
		ctx2, cancel2 := context.WithCancel(t.Context())
		cancel2()
		if err := h.uc.Execute(ctx2, testFetchVault, "Restart.pdf"); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled waiting caller err = %v, want context.Canceled", err)
		}

		// Caller 3 arrives while download 1 is draining, waits for drain, and succeeds on fresh run.
		err3 := make(chan error, 1)
		go func() { err3 <- h.uc.Execute(t.Context(), testFetchVault, "Restart.pdf") }()
		close(allowFirstExit)
		if err := <-err3; err != nil {
			t.Fatalf("third caller err = %v, want nil", err)
		}
	})

	t.Run("Close returns after the running download ended and placed nothing", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			h := newFetchHarness(t, "Slow.pdf", []byte("closing"))
			if _, isRunning := h.uc.GetProgress(testFetchVault, "Slow.pdf"); isRunning {
				t.Fatal("a download runs before the first call")
			}
			h.blobs.onOpen = func(ctx context.Context, _ int64) error {
				<-ctx.Done()
				time.Sleep(time.Second)
				return ctx.Err()
			}
			errCh := make(chan error, 1)
			go func() { errCh <- h.uc.Execute(t.Context(), testFetchVault, "Slow.pdf") }()
			synctest.Wait()

			h.uc.Close()

			if _, isRunning := h.uc.GetProgress(testFetchVault, "Slow.pdf"); isRunning {
				t.Error("a download still runs after Close returned")
			}
			if err := <-errCh; !errors.Is(err, context.Canceled) {
				t.Errorf("in-flight err after Close = %v, want context.Canceled", err)
			}
			if h.absent.fillCalls != 0 {
				t.Errorf("fillCalls = %d, want the stopped download to place nothing", h.absent.fillCalls)
			}
		})
	})

	t.Run("Close cancels running downloads and refuses subsequent calls with ErrClosed", func(t *testing.T) {
		t.Parallel()
		plain := []byte("closing")
		h := newFetchHarness(t, "Close.pdf", plain)

		entered := make(chan struct{})
		h.blobs.onOpen = func(ctx context.Context, _ int64) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		}

		errCh := make(chan error, 1)
		go func() { errCh <- h.uc.Execute(t.Context(), testFetchVault, "Close.pdf") }()
		<-entered

		h.uc.Close()
		if err := <-errCh; !errors.Is(err, context.Canceled) {
			t.Fatalf("in-flight err after Close = %v, want context.Canceled", err)
		}
		if err := h.uc.Execute(t.Context(), testFetchVault, "Close.pdf"); !errors.Is(err, ErrClosed) {
			t.Fatalf("post-Close Execute err = %v, want %v", err, ErrClosed)
		}
	})
}

type blockedFills struct {
	started chan string
	release chan struct{}
}

func (f blockedFills) Execute(ctx context.Context, _ ports.FetchCount, _ domain.VaultID, path string) error {
	f.started <- path
	select {
	case <-f.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestFetchFile_FillsFourFilesAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const calls = 8
		fills := blockedFills{started: make(chan string, calls), release: make(chan struct{})}
		use := NewFetchFile(Deps{Fill: fills})
		finished := make(chan error, calls)
		for i := range calls {
			go func() { finished <- use.Execute(t.Context(), testFetchVault, fmt.Sprintf("Books/Volume %d.pdf", i)) }()
		}
		synctest.Wait()

		if got := len(fills.started); got != 4 {
			t.Errorf("fills running at once = %d, want 4", got)
		}

		close(fills.release)
		for range calls {
			if err := <-finished; err != nil {
				t.Errorf("a download failed: %v", err)
			}
		}
		if got := len(fills.started); got != calls {
			t.Errorf("fills started = %d, want one for each of the %d files", got, calls)
		}
	})
}
