package filelist_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/filelist"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

const bookPath = "Books/Tides.epub"

type sightings map[string]note.FileSnapshot

func (s sightings) ReadSightings(context.Context, domain.VaultID) (map[string]note.FileSnapshot, error) {
	return s, nil
}

func (sightings) WriteSightings(context.Context, domain.VaultID, map[string]note.FileSnapshot) error {
	return nil
}

// listingHost is a vault whose files are those of HostFiles and those listed as absent.
type listingHost struct {
	syncvaulttest.Host
	absent *pulltest.Absent
}

func (h *listingHost) GetAbsent(domain.VaultID) ports.Absent { return h.absent }

type shareFiles struct {
	syncvaulttest.HostFiles
	feedID string
}

func (f *shareFiles) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{Next: host.FileChangeCursor{FeedID: f.feedID}, IsReset: q.Since.FeedID != f.feedID}, nil
}

type shareHost struct {
	listingHost
	files *shareFiles
}

func (h *shareHost) GetFiles(domain.VaultID) ports.Files { return h.files }

func TestReportCompleteListListsTheCloudFilesOfAReceivedShareAfterIndexLoss(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC)
	harvest := transfer.FileRecord{FileID: []byte{1}, Path: "Harvest.csv", Size: 9, ModifiedAt: start.UnixNano(), BaseHash: note.Hash([]byte("beans,40\n"))}
	state := &syncvaulttest.State{
		Link:    vaultlink.Link{Kind: vaultlink.KindReceived},
		Records: []transfer.FileRecord{harvest, {FileID: []byte{2}, Path: bookPath, BaseHash: note.Hash([]byte("the first edition"))}},
	}
	absent := &pulltest.Absent{Listed: []host.AbsentFile{{Path: harvest.Path, Hash: harvest.BaseHash}}}
	files := &shareFiles{feedID: "old", HostFiles: syncvaulttest.HostFiles{
		Stats:   map[string]domain.FileStat{bookPath: {Path: bookPath, Hash: note.Hash([]byte("the second edition"))}},
		StatErr: map[string]error{harvest.Path: host.ErrFileAbsent},
	}}
	vault := &shareHost{listingHost: listingHost{absent: absent}, files: files}
	report := filelist.NewReportCompleteList(filelist.Deps{
		Host: vault, Records: state, Links: state, Missing: missingfiles.NewListMissingFiles(vault, nil),
	})
	if err := report.ExecuteReceived(t.Context(), "garden", start); err != nil {
		t.Fatal(err)
	}

	files.feedID = "new"
	absent.Listed = nil
	delete(files.StatErr, harvest.Path)
	failure := errors.New("the host cannot list the files")
	absent.PutErr = failure
	if err := report.ExecuteReceived(t.Context(), "garden", start); !errors.Is(err, failure) {
		t.Fatalf("ExecuteReceived() = %v, want %v", err, failure)
	}
	if len(absent.CompletedAt) != 1 {
		t.Fatalf("the list was stated complete at %v, want only the first pass", absent.CompletedAt)
	}
	absent.PutErr = nil
	if err := report.ExecuteReceived(t.Context(), "garden", start); err != nil {
		t.Fatal(err)
	}
	// The reader removed the file from the list on this device.
	absent.Listed = nil
	if err := report.ExecuteReceived(t.Context(), "garden", start); err != nil {
		t.Fatal(err)
	}

	want := host.AbsentFile{Path: harvest.Path, Size: harvest.Size, ModTime: time.Unix(0, harvest.ModifiedAt), Hash: harvest.BaseHash}
	if !slices.Equal(absent.Put, []host.AbsentFile{want}) {
		t.Errorf("listed files = %+v, want %+v once", absent.Put, want)
	}
}

func TestReportCompleteList_StatesTheTimeOnlyWhenEveryFileIsHereOrListed(t *testing.T) {
	t.Parallel()
	startedAt := time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC)
	book, edited := note.Hash([]byte("the pages of the tides")), note.Hash([]byte("the second edition"))
	for name, tc := range map[string]struct {
		seen    string
		listed  string
		stat    domain.FileStat
		statErr error
		base    string
		want    bool
	}{
		"held":                        {seen: book, base: book, want: true},
		"listed":                      {listed: book, base: book, want: true},
		"held and not sighted yet":    {stat: domain.FileStat{Hash: book}, base: book, want: true},
		"ignored by the vault":        {statErr: host.ErrNotANote, base: book, want: true},
		"deleted here and not sent":   {statErr: host.ErrNotExist, base: book},
		"changed here and not sent":   {seen: edited, stat: domain.FileStat{Hash: edited}, base: book},
		"listed with another content": {listed: edited, statErr: host.ErrFileAbsent, base: book},
		"kept after a removal":        {stat: domain.FileStat{Hash: book}, base: ""},
		"cannot be read":              {statErr: errors.New("the disk is unreadable"), base: book},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := &syncvaulttest.HostFiles{Stats: map[string]domain.FileStat{bookPath: tc.stat}, StatErr: map[string]error{}}
			if tc.statErr != nil {
				files.StatErr[bookPath] = tc.statErr
			}
			seen, absent := sightings{}, &pulltest.Absent{}
			if tc.seen != "" {
				seen[bookPath] = note.FileSnapshot{Hash: tc.seen}
			}
			if tc.listed != "" {
				absent.Listed = []host.AbsentFile{{Path: bookPath, Hash: tc.listed}}
			}
			report := filelist.NewReportCompleteList(filelist.Deps{
				Host: &listingHost{Host: syncvaulttest.Host{Files: files}, absent: absent}, Sightings: seen,
				Records: &syncvaulttest.State{Records: []transfer.FileRecord{
					{FileID: []byte{1}, Path: bookPath, BaseHash: tc.base},
					{FileID: []byte{2}, Path: ".numen/texts/tides.text.gz", BaseHash: "a file of the service folder"},
				}},
			})

			if err := report.Execute(t.Context(), "garden", startedAt); err != nil {
				t.Fatal(err)
			}

			if got := slices.Equal(absent.CompletedAt, []time.Time{startedAt}); got != tc.want || !tc.want && len(absent.CompletedAt) != 0 {
				t.Errorf("the list was stated complete at %v, want it stated: %v", absent.CompletedAt, tc.want)
			}
		})
	}
}

func TestReportCompleteList_StatesNothingWhenTheListCannotBeRead(t *testing.T) {
	t.Parallel()
	errList := errors.New("the list cannot be read")
	absent := &pulltest.Absent{ListErr: errList}
	report := filelist.NewReportCompleteList(filelist.Deps{
		Host: &listingHost{absent: absent}, Sightings: sightings{}, Records: &syncvaulttest.State{},
	})

	err := report.Execute(t.Context(), "garden", time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC))

	if !errors.Is(err, errList) || len(absent.CompletedAt) != 0 {
		t.Errorf("err = %v, stated at %v, want the failure and nothing stated", err, absent.CompletedAt)
	}
}

func TestReportCompleteList_SendsAnEmptyListOfAbsentFiles(t *testing.T) {
	t.Parallel()
	absent := &pulltest.Absent{}
	report := filelist.NewReportCompleteList(filelist.Deps{Host: &listingHost{absent: absent}})

	if err := report.PutFileList(t.Context(), "garden"); err != nil {
		t.Fatal(err)
	}
	if absent.PutCount != 1 || len(absent.Put) != 0 {
		t.Errorf("PutAbsentFiles ran %d times with %v, want once with no file", absent.PutCount, absent.Put)
	}

	absent.PutErr = errors.New("the vault is closed")
	if err := report.PutFileList(t.Context(), "garden"); !errors.Is(err, absent.PutErr) {
		t.Errorf("PutFileList() = %v, want the error of the host", err)
	}
}
