package restore_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/report"
)

const guide = "Books/Guide.pdf"

func syncVault(t *testing.T, c *synctest.Computer, id domain.VaultID) {
	t.Helper()
	if err := c.Sync(t.Context(), id); err != nil {
		t.Fatal(err)
	}
}

func readHeadRev(t *testing.T, row synctest.FileRow) []byte {
	t.Helper()
	var rev []byte
	if err := json.Unmarshal(row.HeadRev, &rev); err != nil {
		t.Fatal(err)
	}
	return rev
}

func wantHeadOfServer(t *testing.T, phone *synctest.Computer, path string) {
	t.Helper()
	if phone.HasItemKey(report.KeyRollback) {
		t.Error("the phone reports a rollback, want the head of the server taken")
	}
	if !phone.IsAbsent(t, phoneVault, path) {
		t.Errorf("the phone no longer lists %s", path)
	}
	row, isThere := phone.GetFileRow(t, phoneVault, path)
	if !isThere {
		t.Fatalf("the phone has no record of %s", path)
	}
	head, isThere := readHead(t, phone, phoneVault, readFileID(t, row))
	if !isThere || head.GetRevision().GetDeleted() {
		t.Fatalf("server holds %v for %s, want a live head", head, path)
	}
	if got := readHeadRev(t, row); !bytes.Equal(got, head.GetRevId()) {
		t.Errorf("head of the record of %s = %x, want %x of the server", path, got, head.GetRevId())
	}
	files, err := phone.State.ReadUnrestoredFiles(t.Context(), phoneVault)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("unrestored files = %+v, want none", files)
	}
}

func TestSyncVault_AppliesTheFileAnotherComputerSendsAgainAfterTheServerLostIt(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	kept := p.own.CreateSnapshot(t)
	p.writeAbsentFile(t, phone, guide, 5<<20)
	p.restoreAndAnnounce(t, kept)

	syncVault(t, phone, phoneVault)
	syncVault(t, p.a, source)
	syncVault(t, phone, phoneVault)

	wantHeadOfServer(t, phone, guide)
}

func TestSyncVault_AppliesTheFileAnotherComputerSendsOnTopOfAnOlderServerHead(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	p.writeAbsentFile(t, phone, guide, 5<<20)
	kept := p.own.CreateSnapshot(t)
	p.writeAbsentFile(t, phone, guide, 6<<20)
	p.restoreAndAnnounce(t, kept)

	syncVault(t, phone, phoneVault)
	if phone.HasItemKey(report.KeyRollback) {
		t.Error("the phone reports a rollback after its recovery, want the older server head skipped")
	}
	syncVault(t, p.a, source)
	syncVault(t, phone, phoneVault)

	wantHeadOfServer(t, phone, guide)
}

// servingOnce answers the first change request with the page it was given and every other one as the server does.
type servingOnce struct {
	stacktest.Revisions
	page   *syncv1.GetChangesResponse
	isUsed bool
}

func (s *servingOnce) GetChanges(ctx context.Context, vaultID []byte, since uint64, limit uint32) (*syncv1.GetChangesResponse, error) {
	if s.isUsed {
		return s.Revisions.GetChanges(ctx, vaultID, since, limit)
	}
	s.isUsed = true
	return s.page, nil
}

func pullServing(t *testing.T, phone *synctest.Computer, changes ...*syncv1.StoredRevision) {
	t.Helper()
	live, err := phone.Cloud.GetChanges(t.Context(), phone.GetRemoteID(t, phoneVault), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	deps := phone.PullDeps()
	deps.Revisions = cloud.NewRevisions(&servingOnce{
		Revisions: phone.Cloud,
		page: &syncv1.GetChangesResponse{
			Changes: changes, NextSeq: live.GetHeadSeq() + 1, HeadSeq: live.GetHeadSeq() + 1, RestoreEpochId: live.GetRestoreEpochId(),
		},
		isUsed: false,
	})
	in := ports.PullInput{VaultID: phoneVault, IsAuthor: func([]byte) bool { return true }, Shares: nil}
	if _, err := deps.NewPullChanges(phone.NewUploadFile()).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
}

func TestPullChanges_ReportsARollbackBelowTheServerHeadOfAFileTheRecoveryCouldNotSend(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	p.writeAbsentFile(t, phone, guide, 5<<20)
	older := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))
	p.writeAbsentFile(t, phone, guide, 6<<20)
	kept := p.own.CreateSnapshot(t)
	before := p.writeAbsentFile(t, phone, guide, 7<<20)
	p.restoreAndAnnounce(t, kept)
	syncVault(t, phone, phoneVault)

	pullServing(t, phone, older...)

	if !phone.HasItemKey(report.KeyRollback) {
		t.Error("no health item names the revision older than the server head at the recovery")
	}
	checkStillListed(t, phone, guide, before)
}

func isSameRow(a, b synctest.FileRow) bool {
	return bytes.Equal(a.FileID, b.FileID) && a.Path == b.Path && a.BaseHash == b.BaseHash && bytes.Equal(a.HeadRev, b.HeadRev)
}

func checkStillListed(t *testing.T, phone *synctest.Computer, path string, before synctest.FileRow) {
	t.Helper()
	if !phone.IsAbsent(t, phoneVault, path) {
		t.Errorf("the phone no longer lists %s", path)
	}
	if row, isThere := phone.GetFileRow(t, phoneVault, path); !isThere || !isSameRow(row, before) {
		t.Errorf("record of %s = %+v (there: %v), want %+v unchanged", path, row, isThere, before)
	}
}
