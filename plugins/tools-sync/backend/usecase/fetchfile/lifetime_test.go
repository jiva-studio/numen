package fetchfile_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
)

func TestFetchFile_GetProgress_AnotherVaultWithTheSamePath_IsNotRunning(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	deps := w.Phone.FetchDeps()
	gate := &gatedBlobs{BlobReader: deps.Blobs, allowed: 1, reached: make(chan struct{}), release: make(chan struct{})}
	deps.Blobs = gate
	use := deps.NewFetchFile()
	finished := make(chan error, 1)
	go func() { finished <- use.Execute(t.Context(), synctest.PhoneVault, guidePath) }()
	<-gate.reached

	_, isOtherRunning := use.GetProgress(domain.VaultID("another vault"), guidePath)
	_, isOwnRunning := use.GetProgress(synctest.PhoneVault, guidePath)

	close(gate.release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if isOtherRunning {
		t.Error("the download of one vault shows as the download of another vault with the same path")
	}
	if !isOwnRunning {
		t.Error("the download does not show for its own vault")
	}
}

func TestFetchFile_Close_RunningDownload_EndsItBeforeReturning(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	deps := w.Phone.FetchDeps()
	gate := &gatedBlobs{BlobReader: deps.Blobs, allowed: 1, reached: make(chan struct{}), release: make(chan struct{})}
	deps.Blobs = gate
	use := deps.NewFetchFile()
	finished := make(chan error, 1)
	go func() { finished <- use.Execute(t.Context(), synctest.PhoneVault, guidePath) }()
	<-gate.reached

	use.Close()

	if _, isRunning := use.GetProgress(synctest.PhoneVault, guidePath); isRunning {
		t.Error("a download still runs after Close returned")
	}
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Errorf("the call of the stopped download returned %v, want context.Canceled", err)
	}
	if !w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("a stopped download placed the file")
	}
}

func TestFetchFile_Close_NewCall_ReturnsErrClosed(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	use := w.Phone.FetchDeps().NewFetchFile()
	use.Close()

	err := use.Execute(t.Context(), synctest.PhoneVault, guidePath)

	if !errors.Is(err, fetchfile.ErrClosed) {
		t.Errorf("error = %v, want ErrClosed", err)
	}
}

const fillsAtOnce = 4

type heldFills struct {
	started chan string
	release chan struct{}
}

func (f heldFills) Execute(ctx context.Context, _ ports.FetchCount, _ domain.VaultID, path string) error {
	f.started <- path
	select {
	case <-f.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestFetchFile_ManyTaps_FillFourFilesAtOnce(t *testing.T) {
	fills := heldFills{started: make(chan string, 16), release: make(chan struct{})}
	use := fetchfile.NewFetchFile(fetchfile.Deps{Fill: fills})
	finished := make(chan error, 2*fillsAtOnce)
	for i := range 2 * fillsAtOnce {
		go func() {
			finished <- use.Execute(t.Context(), synctest.PhoneVault, fmt.Sprintf("Books/Volume %d.pdf", i))
		}()
	}
	for range fillsAtOnce {
		<-fills.started
	}

	select {
	case path := <-fills.started:
		t.Errorf("%s began to come down while %d files came down", path, fillsAtOnce)
	case <-time.After(100 * time.Millisecond):
	}

	close(fills.release)
	for range 2 * fillsAtOnce {
		if err := <-finished; err != nil {
			t.Errorf("a tap failed: %v", err)
		}
	}
}
