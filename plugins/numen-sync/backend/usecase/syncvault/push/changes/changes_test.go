package changes

import (
	"context"
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

func TestGetBasesMapsEachPathToItsBaseHash(t *testing.T) {
	bases := getBases([]transfer.FileRecord{
		{Path: "a.md", BaseHash: "ha"},
		{Path: "b.md", BaseHash: "hb"},
	})
	if bases["a.md"] != "ha" || bases["b.md"] != "hb" || len(bases) != 2 {
		t.Errorf("getBases = %+v", bases)
	}
}

type fakeState struct {
	records []transfer.FileRecord
	link    vaultlink.Link
}

func (f *fakeState) ReadLink(_ context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	return f.link, nil
}

func (f *fakeState) WriteLink(_ context.Context, _ domain.VaultID, link vaultlink.Link) error {
	f.link = link
	return nil
}

func (f *fakeState) UpdateLink(_ context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	return change(&f.link)
}

func (f *fakeState) ReadRecords(_ context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	return f.records, nil
}

func (f *fakeState) WriteRecords(_ context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	f.records = records
	return nil
}

type fakeScanner struct {
	changes   []transfer.Change
	sightings map[string]note.FileSnapshot
}

func (f *fakeScanner) Execute(_ context.Context, _ transfer.ScanInput) ([]transfer.Change, map[string]note.FileSnapshot, error) {
	return f.changes, f.sightings, nil
}

type fakeDetector struct {
	seen map[string]note.FileSnapshot
	scan transfer.Scan
}

func (f *fakeDetector) Execute(_ context.Context, _ transfer.ScanInput, seen map[string]note.FileSnapshot) (transfer.Scan, error) {
	f.seen = seen
	return f.scan, nil
}

func TestReadChangesPassesScanSightingsToDetect(t *testing.T) {
	wantSightings := map[string]note.FileSnapshot{
		"a.md": {Hash: "ha", Size: 4, SourceID: 1},
	}
	detector := &fakeDetector{}
	uc := NewReadChanges(Deps{
		State:  &fakeState{records: []transfer.FileRecord{{Path: "a.md", BaseHash: "ha"}}},
		Scan:   &fakeScanner{sightings: wantSightings},
		Detect: detector,
	})

	if _, err := uc.Execute(t.Context(), "v1", transfer.ScanMode{IsSettlingListed: false, IsUnreadableRefused: false}); err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	if !maps.Equal(detector.seen, wantSightings) {
		t.Errorf("detector received sightings = %+v, want %+v", detector.seen, wantSightings)
	}
}
