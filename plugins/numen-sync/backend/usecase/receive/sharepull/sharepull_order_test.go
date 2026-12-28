package sharepull

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

// renamingShares renames the vault in the link while the pull reads the changes of the share.
type renamingShares struct {
	*fakeShareReader

	links *fakeLinks
}

func (r renamingShares) GetSharePage(ctx context.Context, id []byte, since uint64, limit uint32) (note.SharePage, error) {
	r.links.link.CatalogName = "Renamed"
	return r.fakeShareReader.GetSharePage(ctx, id, since, limit)
}

func TestPullShare_KeepsAChangeOfTheLinkMadeWhileItRuns(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	h.links.link.CatalogName = "Food"
	h.shares.pages = []note.SharePage{{Changes: nil, NextSeq: 7, HasMore: false}}
	h.uc.deps.Shares = renamingShares{fakeShareReader: h.shares, links: h.links}

	if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
		t.Fatal(err)
	}

	if got := h.links.link; got.CatalogName != "Renamed" || got.ServerSeq != 7 {
		t.Errorf("link = name %q at seq %d, want Renamed at seq 7", got.CatalogName, got.ServerSeq)
	}
}

// fileCheckingRecords collects the paths of the records written before their files.
type fileCheckingRecords struct {
	*receivetest.Records

	files   *receivetest.Files
	missing []string
}

func (f *fileCheckingRecords) WriteRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) error {
	for _, record := range records {
		if _, isWritten := f.files.Data[record.Path]; !isWritten {
			f.missing = append(f.missing, record.Path)
		}
	}
	return f.Records.WriteRecords(ctx, id, records)
}

func TestPullShare_WritesTheFileBeforeItPersistsTheRecordOfIt(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	change := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{0xc1}, 16), "Bread.md", []byte("flour"), 1, 0, h.epochKey0)
	h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{change}, NextSeq: 1, HasMore: false}}
	records := &fileCheckingRecords{Records: h.records, files: h.files, missing: nil}
	h.uc.deps.Records = records
	h.uc.deps.Runs = shareRuns{
		host: &fakeHost{files: h.files}, notes: &receivetest.NoteHost{Notes: h.notes}, shares: h.shares, opener: h.opener, records: records, format: h.revFormat,
	}

	if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
		t.Fatal(err)
	}

	if len(records.missing) != 0 {
		t.Errorf("records of %v were persisted before their files were written", records.missing)
	}
	if !slices.ContainsFunc(h.records.Records, func(record transfer.FileRecord) bool { return record.Path == "Bread.md" }) {
		t.Errorf("records = %+v, want Bread.md", h.records.Records)
	}
}
