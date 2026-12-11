package fetchfile_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/fill"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
)

const guidePath = "Books/Guide.pdf"

func getRanges(t *testing.T, w *synctest.PhoneWorld) []synctest.PartLogEntry {
	t.Helper()
	var ranges []synctest.PartLogEntry
	for _, one := range w.Server.GetPartLog(t) {
		if one.Direction == "get-range" {
			ranges = append(ranges, one)
		}
	}
	return ranges
}

func TestFetchFile_PlacesTheWholeFileAndListsItNoMore(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	want := w.WriteGuide(t, guidePath)

	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}

	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != want {
		t.Errorf("file of %d bytes (there: %v), want the 5 MiB of the computer", len(got), ok)
	}
	if w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("the file is still listed as absent")
	}
}

func TestFetchFile_ProducesNoChangeForThePassToSend(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	before := len(w.Phone.ReadChanges(t, w.Phone.GetRemoteID(t, synctest.PhoneVault)))
	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}
	w.Clock.Advance(time.Minute)

	w.SyncPhone(t)

	after := w.Phone.ReadChanges(t, w.Phone.GetRemoteID(t, synctest.PhoneVault))
	if len(after) != before {
		t.Errorf("the server holds %d revisions after the pass, want the %d it held: a fill is no change", len(after), before)
	}
}

func TestFetchFile_ReadsNoChangesOfTheVault(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	want := w.WriteGuide(t, guidePath)
	before := w.Server.CountCalls(syncv1connect.RevisionServiceGetChangesProcedure)

	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}

	if got := w.Server.CountCalls(syncv1connect.RevisionServiceGetChangesProcedure) - before; got != 0 {
		t.Errorf("the fetch read %d pages of changes, want none: the pull that listed the file kept its head", got)
	}
	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != want {
		t.Errorf("file of %d bytes (there: %v), want the 5 MiB of the computer", len(got), ok)
	}
}

func TestFetchFile_AsksForTheFileOnceOnAHealthyConnection(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	before := w.Server.CountBlobGets()

	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}

	if got := w.Server.CountBlobGets() - before; got != 1 {
		t.Errorf("the server took %d blob requests, want 1 for the whole file", got)
	}
}

func TestFetchFile_ResumesWhereAnInterruptedDownloadStopped(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Server.StopAfterDownloadBytes(t, 2*fill.RangeSize)
	if err := w.Fetch(t.Context(), guidePath); err == nil {
		t.Fatal("a download that lost the server succeeded")
	}
	if !w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Fatal("a partial download is a file in the vault")
	}
	w.Server.SetDown(false)
	before := w.Server.CountBlobGets()
	ranges := getRanges(t, w)

	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}

	resumed := getRanges(t, w)[len(ranges):]
	if got := w.Server.CountBlobGets() - before; got != 1 || len(resumed) != 1 || resumed[0].From != 2*fill.RangeSize {
		t.Errorf("the second try took %d blob requests from %+v, want one from the byte the first try reached", got, resumed)
	}
	if _, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok {
		t.Error("the file is not in the vault after the resumed download")
	}
}

func TestFetchFile_PlacesNothingWhenTheBytesAreDamaged(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Server.SetBlobCorruption(true)

	err := w.Fetch(t.Context(), guidePath)

	if !errors.Is(err, pull.ErrCorruptBlob) {
		t.Errorf("error = %v, want ErrCorruptBlob", err)
	}
	if _, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); ok {
		t.Error("a file was placed from damaged bytes")
	}
	if !w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("the file stopped being listed after a damaged download")
	}
}

func TestFetchFile_ReturnsUnreachableWhenTheServerIsAway(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Server.SetDown(true)

	err := w.Fetch(t.Context(), guidePath)

	if !errors.Is(err, syncprotocol.ErrUnreachable) {
		t.Errorf("error = %v, want ErrUnreachable", err)
	}
	if _, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); ok {
		t.Error("a file was placed while the server was away")
	}
}

func TestFetchFile_RunsOneDownloadForOnePathAtATime(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	before := w.Server.CountBlobGets()
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	for range 2 {
		wg.Go(func() { failures <- w.Fetch(t.Context(), guidePath) })
	}
	wg.Wait()
	close(failures)

	for err := range failures {
		if err != nil {
			t.Errorf("a download failed: %v", err)
		}
	}
	if got := w.Server.CountBlobGets() - before; got != 1 {
		t.Errorf("the server took %d blob requests for two taps, want the one of one download", got)
	}
}

func TestFetchFile_ReturnsAnErrorForAFileThatIsNotListedAsAbsent(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.Phone.WriteNote(synctest.PhoneVault, "Shopping list.md", "milk")

	if err := w.Fetch(t.Context(), "Shopping list.md"); err == nil {
		t.Error("a file that is held was downloaded again")
	}
}

func listFetchFiles(t *testing.T, w *synctest.PhoneWorld) []string {
	t.Helper()
	files, err := w.Phone.Host.Store(synctest.PhoneVault).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		if strings.HasPrefix(file.Name, "fetch-") {
			names = append(names, file.Name)
		}
	}
	return names
}

func TestFetchFile_PlacedFile_StoreHasNoFetchFiles(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)

	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}

	if left := listFetchFiles(t, w); len(left) != 0 {
		t.Errorf("the store keeps %v after the placement", left)
	}
}

func TestFetchFile_DamagedBytes_StoreHasNoFetchFiles(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Server.SetBlobCorruption(true)

	if err := w.Fetch(t.Context(), guidePath); err == nil {
		t.Fatal("damaged bytes were placed")
	}

	if left := listFetchFiles(t, w); len(left) != 0 {
		t.Errorf("the store keeps %v after the damaged download", left)
	}
}

func TestFetchFile_PlacesAFileSealedAtALaterEpochOfTheVault(t *testing.T) {
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	computer := synctest.NewFirstComputer(t, server, clock, synctest.ComputerVault, words)
	computer.Connect(t, synctest.ComputerVault)
	if _, err := chaincourier.NewAdopt(computer.ChainDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := computer.Fake.AdvanceEpoch(); err != nil {
		t.Fatal(err)
	}
	if published, err := chaincourier.NewPublish(computer.ChainDeps()).Execute(t.Context()); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the chain of the epoch published", published, err)
	}
	if rotated, err := rotatevaultkeys.NewRotateVaultKeys(computer.RotateDeps()).Execute(t.Context()); err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated", rotated, err)
	}
	want := computer.WriteFileOfSize(synctest.ComputerVault, guidePath, 5<<20)
	clock.Advance(time.Minute)
	if err := computer.Sync(t.Context(), synctest.ComputerVault); err != nil {
		t.Fatal(err)
	}
	phone := synctest.NewPhone(t, server, clock, synctest.PhoneVault, words)
	phone.ConnectExisting(t, synctest.PhoneVault, computer.Link(t, synctest.ComputerVault).RemoteVaultID)
	if err := phone.Sync(t.Context(), synctest.PhoneVault); err != nil {
		t.Fatal(err)
	}

	if err := phone.FetchDeps().NewFetchFile().Execute(t.Context(), synctest.PhoneVault, guidePath); err != nil {
		t.Fatal(err)
	}

	if got, ok := phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != want {
		t.Errorf("file of %d bytes (there: %v), want the 5 MiB of the computer", len(got), ok)
	}
}

type goneBlobs struct {
	ports.BlobReader
	mu   sync.Mutex
	gone int
}

func (g *goneBlobs) OpenBlob(ctx context.Context, vault, blob []byte, from int64) (io.ReadCloser, error) {
	g.mu.Lock()
	isGone := g.gone > 0
	g.gone--
	g.mu.Unlock()
	if isGone {
		return nil, transfer.ErrBlobMissing
	}
	return g.BlobReader.OpenBlob(ctx, vault, blob, from)
}

func TestFetchFile_BlobOfTheRecordMissing_RefusesAHeadOfTheServerWithABadSignature(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	deps := w.Phone.FetchDeps()
	deps.Revisions = cloud.NewRevisions(synctest.ForgedSignatures{Revisions: w.Phone.Cloud})
	deps.Blobs = &goneBlobs{BlobReader: deps.Blobs, mu: sync.Mutex{}, gone: 1}

	err := deps.NewFetchFile().Execute(t.Context(), synctest.PhoneVault, guidePath)

	if !errors.Is(err, note.ErrUnverified) {
		t.Errorf("error = %v, want ErrUnverified", err)
	}
	if _, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); ok {
		t.Error("a file was placed from a revision with a bad signature")
	}
}

func TestFetchFile_BlobOfTheRecordMissing_UsesTheHeadOfTheServer(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	want := w.WriteGuide(t, guidePath)
	deps := w.Phone.FetchDeps()
	deps.Blobs = &goneBlobs{BlobReader: deps.Blobs, mu: sync.Mutex{}, gone: 1}
	before := w.Server.CountCalls(syncv1connect.RevisionServiceGetChangesProcedure)

	if err := deps.NewFetchFile().Execute(t.Context(), synctest.PhoneVault, guidePath); err != nil {
		t.Fatal(err)
	}

	if got := w.Server.CountCalls(syncv1connect.RevisionServiceGetChangesProcedure) - before; got == 0 {
		t.Error("the fetch did not ask the server for the head after the blob of the record was gone")
	}
	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != want {
		t.Errorf("file of %d bytes (there: %v), want the 5 MiB of the computer", len(got), ok)
	}
}

func TestFetchFile_SecondTapStillGetsTheFileWhenTheFirstTapIsCanceled(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	want := w.WriteGuide(t, guidePath)
	before := w.Server.CountBlobGets()
	first, cancelFirst := context.WithCancel(t.Context())
	t.Cleanup(cancelFirst)
	var wg sync.WaitGroup
	wg.Go(func() {
		if err := w.Fetch(first, guidePath); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("the first tap failed with %v, want it canceled or done", err)
		}
	})
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for w.Server.CountBlobGets() == before {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the first tap never requested the blob")
		}
	}
	second := make(chan error, 1)
	wg.Go(func() { second <- w.Fetch(t.Context(), guidePath) })
	cancelFirst()
	wg.Wait()

	if err := <-second; err != nil {
		t.Errorf("the second tap failed with %v, want the file", err)
	}
	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != want {
		t.Errorf("file of %d bytes (there: %v), want the 5 MiB of the computer", len(got), ok)
	}
}

func TestFetchFile_EndsTheDownloadWhenNoCallWaitsForIt(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	gone, cancel := context.WithCancel(t.Context())
	cancel()

	err := w.Fetch(gone, guidePath)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Errorf("a download after a canceled one failed: %v", err)
	}
}

// gatedBlobs lets a download take the bytes of the given number of ranges and holds the read of the next byte until
// released.
type gatedBlobs struct {
	ports.BlobReader
	allowed int
	reached chan struct{}
	release chan struct{}
	mu      sync.Mutex
	taken   int64
	isHeld  bool
}

func (g *gatedBlobs) OpenBlob(ctx context.Context, vault, blob []byte, from int64) (io.ReadCloser, error) {
	body, err := g.BlobReader.OpenBlob(ctx, vault, blob, from)
	if err != nil {
		return nil, err
	}
	return gatedBody{ReadCloser: body, gate: g, ctx: ctx}, nil
}

// gatedBody is a body whose reads pass the gate.
type gatedBody struct {
	io.ReadCloser
	gate *gatedBlobs
	ctx  context.Context
}

func (b gatedBody) Read(p []byte) (int, error) {
	g := b.gate
	g.mu.Lock()
	limit := int64(g.allowed)*fill.RangeSize - g.taken
	isHeld := limit <= 0 && !g.isHeld
	g.isHeld = g.isHeld || isHeld
	g.mu.Unlock()
	if isHeld {
		close(g.reached)
		select {
		case <-g.release:
		case <-b.ctx.Done():
			return 0, b.ctx.Err()
		}
	}
	if limit > 0 {
		p = p[:min(int64(len(p)), limit)]
	}
	n, err := b.ReadCloser.Read(p)
	g.mu.Lock()
	g.taken += int64(n)
	g.mu.Unlock()
	return n, err
}

func TestFetchFile_GetProgress_RunningDownload_ReturnsTheBytesOfTheRangesThatCameAndTheSizeOfTheFile(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	deps := w.Phone.FetchDeps()
	gate := &gatedBlobs{BlobReader: deps.Blobs, allowed: 2, reached: make(chan struct{}), release: make(chan struct{})}
	deps.Blobs = gate
	use := deps.NewFetchFile()
	finished := make(chan error, 1)
	go func() { finished <- use.Execute(t.Context(), synctest.PhoneVault, guidePath) }()
	<-gate.reached

	got, isRunning := use.GetProgress(synctest.PhoneVault, guidePath)

	close(gate.release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	want := ports.FetchProgress{Vault: synctest.PhoneVault, Bytes: 2 * fill.RangeSize, Total: 5 << 20, IsStaged: false}
	if !isRunning || got != want {
		t.Errorf("progress = %+v (running: %v), want %+v", got, isRunning, want)
	}
}

func TestFetchFile_GetProgress_NoDownloadRuns_ReturnsNotRunning(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	use := w.Phone.FetchDeps().NewFetchFile()

	if _, isRunning := use.GetProgress(synctest.PhoneVault, guidePath); isRunning {
		t.Error("a download runs before any was started")
	}
	if err := use.Execute(t.Context(), synctest.PhoneVault, guidePath); err != nil {
		t.Fatal(err)
	}
	if _, isRunning := use.GetProgress(synctest.PhoneVault, guidePath); isRunning {
		t.Error("a download runs after it ended")
	}
}

func TestFetchFile_GetProgress_ResumedDownload_StartsAtTheBytesOfThePart(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Server.StopAfterDownloadBytes(t, 2*fill.RangeSize)
	if err := w.Fetch(t.Context(), guidePath); err == nil {
		t.Fatal("a download that lost the server succeeded")
	}
	w.Server.SetDown(false)
	deps := w.Phone.FetchDeps()
	gate := &gatedBlobs{BlobReader: deps.Blobs, allowed: 0, reached: make(chan struct{}), release: make(chan struct{})}
	deps.Blobs = gate
	use := deps.NewFetchFile()
	finished := make(chan error, 1)
	go func() { finished <- use.Execute(t.Context(), synctest.PhoneVault, guidePath) }()
	<-gate.reached

	got, isRunning := use.GetProgress(synctest.PhoneVault, guidePath)

	close(gate.release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if !isRunning || got.Bytes != 2*fill.RangeSize {
		t.Errorf("progress = %+v (running: %v), want the 2 ranges of the first try", got, isRunning)
	}
}
