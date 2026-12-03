package restore_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
)

func readHeadRev(t *testing.T, row synctest.FileRow) []byte {
	t.Helper()
	var rev []byte
	if err := json.Unmarshal(row.HeadRev, &rev); err != nil {
		t.Fatal(err)
	}
	return rev
}

func (p *pair) wantUnrestored(t *testing.T, phone *synctest.Computer, rows ...synctest.FileRow) {
	t.Helper()
	got, err := phone.State.ReadUnrestored(t.Context(), phoneVault)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(rows) {
		t.Fatalf("unrestored files = %+v, want %d", got, len(rows))
	}
	for _, row := range rows {
		isListed := slices.ContainsFunc(got, func(one restore.UnrestoredFile) bool {
			return one.Path == row.Path && bytes.Equal(one.FileID, readFileID(t, row)) && bytes.Equal(one.HeadRev, readHeadRev(t, row)) &&
				one.RecordedAt == p.clock.Now().Unix()
		})
		if !isListed {
			t.Errorf("unrestored files = %+v, want %s with the file id and head of its record, recorded now", got, row.Path)
		}
	}
}

func TestRecoverVault_RecordsTheFilesThatAreNotDownloadedAndThatTheServerLost(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	p.writeAbsentFile(t, phone, "Books/Guide.pdf", 5<<20)
	kept := p.own.CreateSnapshot(t)
	receipt := p.writeAbsentFile(t, phone, "Books/Receipt.pdf", 1<<10)
	manual := p.writeAbsentFile(t, phone, "Books/Manual.pdf", 5<<20)
	phone.WriteNote(phoneVault, "Shopping list.md", "milk")
	if err := phone.Sync(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}
	p.restoreAndAnnounce(t, kept)

	if err := usecase.NewRecoverVault(phone.RestoreDeps()).Execute(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}

	p.wantUnrestored(t, phone, receipt, manual)
}

func TestRecoverVault_RecordsAFileThatIsNotDownloadedWhoseBodyTheServerLost(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	row := p.writeAbsentFile(t, phone, "Books/Guide.pdf", 5<<20)
	head, isThere := readHead(t, p.a, source, readFileID(t, row))
	if !isThere {
		t.Fatal("server holds no head of Books/Guide.pdf")
	}
	p.a.DropBlob(t, p.a.GetRemoteID(t, source), head.GetRevision().GetBlobId())

	if err := usecase.NewRecoverVault(phone.RestoreDeps()).Execute(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}

	p.wantUnrestored(t, phone, row)
}

func TestRecoverVault_RecordsNothingWhenTheServerHasTheHeadsOfTheFilesThatAreNotDownloaded(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	p.writeAbsentFile(t, phone, "Books/Guide.pdf", 5<<20)

	if err := usecase.NewRecoverVault(phone.RestoreDeps()).Execute(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}

	p.wantUnrestored(t, phone)
}
