package resolveconflict_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
)

// barrier lets no caller past until two callers have come.
type barrier struct {
	mu    sync.Mutex
	count int
	both  chan struct{}
}

func newBarrier() *barrier { return &barrier{mu: sync.Mutex{}, count: 0, both: make(chan struct{})} }

func (b *barrier) wait() {
	b.mu.Lock()
	b.count++
	if b.count == 2 {
		close(b.both)
	}
	b.mu.Unlock()
	<-b.both
}

// gatedHost holds both conflicts before they read the local file and again before they place their copies.
type gatedHost struct {
	ports.Host
	read, place *barrier
}

func (h gatedHost) GetTransfers(id domain.VaultID) ports.Transfers {
	return gatedTransfers{Transfers: h.Host.GetTransfers(id), host: h}
}

type gatedTransfers struct {
	ports.Transfers
	host gatedHost
}

func (t gatedTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	t.host.read.wait()
	return t.Transfers.ReadBytes(ctx, path, start, length)
}

func (t gatedTransfers) PlaceFile(ctx context.Context, name, path, expectedHash string, baseline *domain.FileStat) (domain.FileStat, error) {
	t.host.place.wait()
	return t.Transfers.PlaceFile(ctx, name, path, expectedHash, baseline)
}

func TestResolve_KeepsTwoFilesWithTheSameBytesInTheirCopiesAtTheSameTime(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(pdf, "scanned page \x89\x00\xff")
	s.root.WriteFile("Papers/Scan.pdf", "scanned page \x89\x00\xff")
	inputs := []ports.ConflictInput{
		s.input(t, pdf, "edited there", new(int)),
		s.input(t, "Papers/Scan.pdf", "scanned there", new(int)),
	}
	gated := gatedHost{Host: s.host, read: newBarrier(), place: newBarrier()}
	res := resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: gated})
	errs := make([]error, len(inputs))
	var done sync.WaitGroup
	for i, in := range inputs {
		done.Go(func() { _, errs[i] = res.Execute(t.Context(), in) })
	}
	done.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("conflict on %s: %v", inputs[i].Path, err)
		}
	}
	for _, copyPath := range []string{"Papers/Report (conflict 2026-11-23).pdf", "Papers/Scan (conflict 2026-11-23).pdf"} {
		if got, _ := s.text(copyPath); got != "scanned page \x89\x00\xff" {
			t.Errorf("copy %s = %q, want the local bytes", copyPath, got)
		}
	}
}
