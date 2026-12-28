package downloadwire

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile/fill"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchprogress"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listdownloads"
)

type stubAbsent struct {
	ports.Absent
	listed      []host.AbsentFile
	evictedPath string
	evictedHash string
}

func (a *stubAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	return a.listed, nil
}

func (a *stubAbsent) EvictFile(_ context.Context, path, expectedHash string) error {
	a.evictedPath = path
	a.evictedHash = expectedHash
	return nil
}

type stubFiles struct{ ports.Files }

func (f *stubFiles) StatFile(context.Context, string) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

type stubHost struct {
	ports.Host
	absent map[domain.VaultID]*stubAbsent
	files  map[domain.VaultID]*stubFiles
}

func (h *stubHost) GetVaults(context.Context) ([]domain.Vault, error) {
	return []domain.Vault{{ID: "vault-a"}}, nil
}

func (h *stubHost) GetAbsent(id domain.VaultID) ports.Absent { return h.absent[id] }

func (h *stubHost) GetFiles(id domain.VaultID) ports.Files { return h.files[id] }

type stubState struct {
	ports.Links
	ports.Records
	records map[domain.VaultID][]transfer.FileRecord
}

func (s *stubState) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	return vaultlink.Link{}, nil
}

func (s *stubState) ReadRecords(_ context.Context, id domain.VaultID) ([]transfer.FileRecord, error) {
	return s.records[id], nil
}

type stubDownloadEntries struct{ started []transfer.DownloadEntry }

func (e *stubDownloadEntries) ReadDownloads(context.Context, domain.VaultID) ([]transfer.DownloadEntry, error) {
	return e.started, nil
}

func (*stubDownloadEntries) WriteDownloads(context.Context, domain.VaultID, []transfer.DownloadEntry) error {
	return nil
}

func TestDownloads_CloseAndFetchAndDropDelegation(t *testing.T) {
	t.Parallel()
	const vaultID domain.VaultID = "vault-a"
	absent := &stubAbsent{}
	h := &stubHost{
		absent: map[domain.VaultID]*stubAbsent{vaultID: absent},
		files:  map[domain.VaultID]*stubFiles{vaultID: {}},
	}
	st := &stubState{
		records: map[domain.VaultID][]transfer.FileRecord{
			vaultID: {{Path: "Books/Guide.pdf", BaseHash: "base-hash-1"}},
		},
	}
	fetch := fetchfile.NewFetchFile(fetchfile.Deps{Fill: fill.NewFill(fill.Deps{Stage: nil, Opener: nil, Blobs: nil, Crypto: nil, Host: h, State: st, Head: nil})})
	entries := &stubDownloadEntries{}
	d := New(
		fetch,
		dropdownload.NewDropDownload(dropdownload.Deps{Host: h, State: st}),
		listdownloads.NewListDownloads(listdownloads.Deps{Host: h, Entries: entries, GetReceivedBytes: nil}),
		fetchprogress.NewGetFetchProgress(fetchprogress.Deps{Runs: fetch, Entries: entries, GetReceivedBytes: nil}),
	)

	// FetchFile when file is already present succeeds without downloading.
	if _, err := d.FetchFile(t.Context(), api.FetchFileRequest{VaultID: string(vaultID), Path: "Books/Guide.pdf"}); err != nil {
		t.Fatalf("FetchFile(present) error = %v", err)
	}

	// DropDownload delegates to dropdownload and calls EvictFile with record's BaseHash.
	if _, err := d.DropDownload(t.Context(), api.DropDownloadRequest{VaultID: string(vaultID), Path: "Books/Guide.pdf"}); err != nil {
		t.Fatalf("DropDownload() error = %v", err)
	}
	if absent.evictedPath != "Books/Guide.pdf" || absent.evictedHash != "base-hash-1" {
		t.Errorf("EvictFile = (%q, %q), want (Books/Guide.pdf, base-hash-1)", absent.evictedPath, absent.evictedHash)
	}

	// DropDownload propagates error for unknown file.
	if _, err := d.DropDownload(t.Context(), api.DropDownloadRequest{VaultID: string(vaultID), Path: "Missing.pdf"}); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("DropDownload(missing) = %v, want ErrNotExist", err)
	}

	// Close stops new FetchFile calls with fetchfile.ErrClosed.
	d.Close()
	if _, err := d.FetchFile(t.Context(), api.FetchFileRequest{VaultID: string(vaultID), Path: "Books/Guide.pdf"}); !errors.Is(err, fetchfile.ErrClosed) {
		t.Errorf("FetchFile(after Close) = %v, want fetchfile.ErrClosed", err)
	}
}

func TestGetDownloads_ListsAStartedDownloadWhoseProgressIsNotKnownWhileItDoesNotRun(t *testing.T) {
	t.Parallel()
	entries := &stubDownloadEntries{started: []transfer.DownloadEntry{{Path: "Books/Guide.pdf", NextChunk: 2}}}
	h := &stubHost{absent: map[domain.VaultID]*stubAbsent{"vault-a": {listed: []host.AbsentFile{{Path: "Books/Guide.pdf", Size: 500}}}}}
	fetch := fetchfile.NewFetchFile(fetchfile.Deps{Fill: fill.NewFill(fill.Deps{Host: h})})
	getReceivedBytes := func(_ []byte, chunk uint64) int64 { return map[uint64]int64{2: 200}[chunk] }
	d := New(
		fetch,
		dropdownload.NewDropDownload(dropdownload.Deps{Host: h}),
		listdownloads.NewListDownloads(listdownloads.Deps{Host: h, Entries: entries, GetReceivedBytes: getReceivedBytes}),
		fetchprogress.NewGetFetchProgress(fetchprogress.Deps{Runs: fetch, Entries: entries, GetReceivedBytes: getReceivedBytes}),
	)

	listed, err := d.GetDownloads(t.Context(), api.GetDownloadsRequest{})

	want := api.Download{VaultID: "vault-a", Path: "Books/Guide.pdf", Bytes: 200, Total: 500}
	if err != nil || len(listed.Downloads) != 1 || listed.Downloads[0] != want {
		t.Errorf("GetDownloads = %+v, %v, want %+v", listed, err, want)
	}
	progress, err := d.GetDownloadProgress(t.Context(), api.GetDownloadProgressRequest{VaultID: "vault-a", Path: "Books/Guide.pdf"})
	if err != nil || progress.IsKnown || progress.BytesDone != 0 || progress.BytesTotal != 0 {
		t.Errorf("GetDownloadProgress = %+v, %v, want nothing known", progress, err)
	}
}
