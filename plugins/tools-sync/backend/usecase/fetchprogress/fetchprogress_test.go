package fetchprogress_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchprogress"
)

const (
	vault domain.VaultID = "vault-a"
	path  string         = "Books/Large.pdf"
)

type runs struct {
	running ports.FetchProgress
	isOn    bool
}

func (r runs) GetProgress(domain.VaultID, string) (ports.FetchProgress, bool) {
	return r.running, r.isOn
}

type entries struct {
	list []transfer.DownloadEntry
	err  error
}

func (e entries) ReadDownloads(context.Context, domain.VaultID) ([]transfer.DownloadEntry, error) {
	return e.list, e.err
}

func (entries) WriteDownloads(context.Context, domain.VaultID, []transfer.DownloadEntry) error {
	return nil
}

func newUse(running runs, read entries) *fetchprogress.GetFetchProgress {
	return fetchprogress.NewGetFetchProgress(fetchprogress.Deps{
		Runs: running, Entries: read,
		GetReceivedBytes: func(_ []byte, nextChunk uint64) int64 { return checkedint.ClampUint64ToInt64(nextChunk) * 100 },
	})
}

func TestGetFetchProgress_NoDownloadRuns_IsNotKnown(t *testing.T) {
	got, err := newUse(runs{}, entries{}).Execute(t.Context(), vault, path)

	if err != nil || got != (fetchprogress.Progress{}) {
		t.Errorf("progress = %+v, %v, want unknown", got, err)
	}
}

func TestGetFetchProgress_DirectDownload_ReportsItsBytes(t *testing.T) {
	running := runs{isOn: true, running: ports.FetchProgress{Vault: vault, Bytes: 120, Total: 500}}

	got, err := newUse(running, entries{}).Execute(t.Context(), vault, path)

	if err != nil || got != (fetchprogress.Progress{IsKnown: true, BytesDone: 120, BytesTotal: 500}) {
		t.Errorf("progress = %+v, %v, want {true 120 500}", got, err)
	}
}

func TestGetFetchProgress_StagedDownload(t *testing.T) {
	staged := runs{isOn: true, running: ports.FetchProgress{Vault: vault, Total: 500, IsStaged: true}}
	readFailure := errors.New("read failed")
	for name, tc := range map[string]struct {
		read    entries
		want    fetchprogress.Progress
		wantErr error
	}{
		"counts the bytes of its entry": {
			read: entries{list: []transfer.DownloadEntry{{Path: "Books/Other.pdf", NextChunk: 9}, {Path: path, NextChunk: 3}}},
			want: fetchprogress.Progress{IsKnown: true, BytesDone: 300, BytesTotal: 500},
		},
		"stops at the size of the file": {
			read: entries{list: []transfer.DownloadEntry{{Path: path, NextChunk: 8}}},
			want: fetchprogress.Progress{IsKnown: true, BytesDone: 500, BytesTotal: 500},
		},
		"counts nothing without an entry": {
			read: entries{list: []transfer.DownloadEntry{{Path: "Books/Other.pdf", NextChunk: 2}}},
			want: fetchprogress.Progress{IsKnown: true, BytesDone: 0, BytesTotal: 500},
		},
		"is not known when the entries cannot be read": {
			read: entries{err: readFailure}, wantErr: readFailure,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newUse(staged, tc.read).Execute(t.Context(), vault, path)

			if !errors.Is(err, tc.wantErr) || got != tc.want {
				t.Errorf("progress = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
