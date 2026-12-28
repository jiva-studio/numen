package fetchfile_test

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile/fill"
)

const guidePath = "Books/Guide.pdf"

func getRanges(t *testing.T, w *synctest.PhoneWorld) []stacktest.PartLogEntry {
	t.Helper()
	var ranges []stacktest.PartLogEntry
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

func TestFetchFile_ReturnsUnreachableWhenTheServerIsAway(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Server.SetDown(true)

	err := w.Fetch(t.Context(), guidePath)

	if !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Errorf("error = %v, want ErrUnreachable", err)
	}
	if _, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); ok {
		t.Error("a file was placed while the server was away")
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
	deps.Revisions = cloud.NewRevisions(stacktest.ForgedSignatures{Revisions: w.Phone.Cloud})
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
