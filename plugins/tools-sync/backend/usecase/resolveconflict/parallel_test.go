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

// gatedHost lets no conflict read the local file until both conflicts have started their copy.
type gatedHost struct {
	ports.Host
	mu      *sync.Mutex
	waiting *int
	both    chan struct{}
}

func (h gatedHost) GetTransfers(id domain.VaultID) ports.Transfers {
	return gatedTransfers{Transfers: h.Host.GetTransfers(id), host: h}
}

type gatedTransfers struct {
	ports.Transfers
	host gatedHost
}

func (t gatedTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	t.host.mu.Lock()
	*t.host.waiting++
	if *t.host.waiting == 2 {
		close(t.host.both)
	}
	t.host.mu.Unlock()
	<-t.host.both
	return t.Transfers.ReadBytes(ctx, path, start, length)
}

func TestResolve_KeepsTwoFilesWithTheSameBytesInTheirCopiesAtTheSameTime(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(pdf, "scanned page \x89\x00\xff")
	s.root.WriteFile("Papers/Scan.pdf", "scanned page \x89\x00\xff")
	inputs := []ports.ConflictInput{
		s.input(t, pdf, "edited there", new(int)),
		s.input(t, "Papers/Scan.pdf", "scanned there", new(int)),
	}
	gated := gatedHost{Host: s.host, mu: &sync.Mutex{}, waiting: new(int), both: make(chan struct{})}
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
