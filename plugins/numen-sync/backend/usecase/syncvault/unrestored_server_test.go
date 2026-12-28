package syncvault_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

const phoneVault domain.VaultID = "Phone"

const (
	textLostFile     = "1 file could not be restored: it was not downloaded on this device and the sync server lost it"
	textLostTwoFiles = "2 files could not be restored: they were not downloaded on this device and the sync server lost them"
)

type restoredPhone struct {
	phoneClock *stacktest.Clock
	a          *synctest.Computer
	phone      *synctest.Computer
}

func newRestoredPhone(t *testing.T, paths ...string) *restoredPhone {
	t.Helper()
	own := ownstacktest.Get(t)
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	phoneClock := stacktest.NewClock(stacktest.GetNow())
	words := stacktest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	phone := synctest.NewPhone(t, server, phoneClock, string(phoneVault), words, a)
	phone.ConnectExisting(t, phoneVault, a.Link(t, source).RemoteVaultID)
	kept := own.CreateSnapshot(t)
	for _, path := range paths {
		a.WriteFileOfSize(source, path, 5<<20)
	}
	clock.Advance(time.Minute)
	sync(t, a, source)
	sync(t, phone, phoneVault)
	for _, path := range paths {
		if !phone.IsAbsent(t, phoneVault, path) {
			t.Fatalf("the phone does not list %s as not downloaded", path)
		}
	}
	own.RollBack(t, kept)
	own.CreateRestoreEpoch(t)
	// The rollback ends the session of the phone, and the server refuses a sign-in challenge more than 120 s from its clock.
	phoneClock.Advance(stacktest.GetNow().Sub(phoneClock.Now()))
	return &restoredPhone{phoneClock: phoneClock, a: a, phone: phone}
}

func (r *restoredPhone) getWarning() (health.Item, bool) {
	key := healthkey.Create("restore-lost-files", string(phoneVault))
	for _, item := range r.phone.Health.List() {
		if item.Key == key {
			return item, true
		}
	}
	return health.Item{}, false
}

func (r *restoredPhone) wantWarning(t *testing.T, text, detail string) {
	t.Helper()
	item, isThere := r.getWarning()
	if !isThere {
		t.Fatalf("health items = %+v, want the warning of the files the restore could not bring back", r.phone.Health.List())
	}
	if item.Severity != health.Warning || item.Text != text || item.Detail != detail {
		t.Errorf("warning = %+v, want a warning %q naming %q", item, text, detail)
	}
}

func (r *restoredPhone) wantNoWarning(t *testing.T) {
	t.Helper()
	if item, isThere := r.getWarning(); isThere {
		t.Errorf("warning = %+v, want none", item)
	}
}

func (r *restoredPhone) recoverAndWarn(t *testing.T) {
	t.Helper()
	sync(t, r.phone, phoneVault)
	r.phoneClock.Advance(time.Hour)
	sync(t, r.phone, phoneVault)
	r.wantWarning(t, textLostFile, "Books/Guide.pdf")
}

func TestSyncVault_WarnsOfAFileTheRestoreCouldNotBringBackOnlyAfterAnHourWithoutItsHead(t *testing.T) {
	r := newRestoredPhone(t, "Books/Guide.pdf")

	sync(t, r.phone, phoneVault)
	r.wantNoWarning(t)
	r.phoneClock.Advance(time.Hour - time.Minute)
	sync(t, r.phone, phoneVault)
	r.wantNoWarning(t)
	r.phoneClock.Advance(time.Minute)
	sync(t, r.phone, phoneVault)

	r.wantWarning(t, textLostFile, "Books/Guide.pdf")
}

func TestSyncVault_NamesEveryFileTheRestoreCouldNotBringBack(t *testing.T) {
	r := newRestoredPhone(t, "Books/Guide.pdf", "Books/Receipt.pdf")
	sync(t, r.phone, phoneVault)
	r.phoneClock.Advance(time.Hour)

	sync(t, r.phone, phoneVault)

	r.wantWarning(t, textLostTwoFiles, "Books/Guide.pdf, Books/Receipt.pdf")
}

func TestSyncVault_ClearsTheWarningOfALostFileWhenAnotherComputerSendsItsNewHead(t *testing.T) {
	r := newRestoredPhone(t, "Books/Guide.pdf")
	r.recoverAndWarn(t)
	sync(t, r.a, source)
	r.a.WriteFileOfSize(source, "Books/Guide.pdf", 6<<20)
	r.a.Clock.Advance(time.Minute)
	sync(t, r.a, source)

	sync(t, r.phone, phoneVault)

	r.wantNoWarning(t)
	if got, err := r.phone.State.ReadUnrestoredFiles(t.Context(), phoneVault); err != nil || len(got) != 0 {
		t.Errorf("unrestored files = %+v (%v), want none", got, err)
	}
}

func TestSyncVault_ClearsTheWarningOfALostFileWhenAnotherComputerRemovesIt(t *testing.T) {
	r := newRestoredPhone(t, "Books/Guide.pdf")
	r.recoverAndWarn(t)
	sync(t, r.a, source)
	r.a.Vaults.With(source).Remove("Books/Guide.pdf")
	sync(t, r.a, source)
	r.a.Clock.Advance(synctest.RemovalDelay)
	sync(t, r.a, source)

	sync(t, r.phone, phoneVault)

	if _, isThere := r.phone.GetFileRow(t, phoneVault, "Books/Guide.pdf"); isThere {
		t.Fatal("the phone keeps the record of Books/Guide.pdf after its removal")
	}
	r.wantNoWarning(t)
}
