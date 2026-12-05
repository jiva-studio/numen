package dropunsynced_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropunsynced"
)

const guidePath = "Books/Guide.pdf"

func TestDropUnsynced_KeepsTheListedFileThatTheSyncHasARecordOf(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)

	if err := dropunsynced.NewDropUnsynced(w.Phone.UnsyncedDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("the phone does not list the guide any more although the sync has a record of it")
	}
}

func TestDropUnsynced_DropsTheListedFileThatNoRecordOfTheSyncStandsBehind(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	if err := w.Phone.State.WriteRecords(t.Context(), synctest.PhoneVault, nil); err != nil {
		t.Fatal(err)
	}

	if err := dropunsynced.NewDropUnsynced(w.Phone.UnsyncedDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if files := w.Phone.ListAbsent(t, synctest.PhoneVault); len(files) != 0 {
		t.Errorf("the phone lists %+v, want nothing: the sync has no record of the vault", files)
	}
}

func TestDropUnsynced_LeavesAFileOfTheVaultThatIsOnTheDevice(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	content := w.WriteGuide(t, guidePath)
	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}
	if err := w.Phone.State.WriteRecords(t.Context(), synctest.PhoneVault, nil); err != nil {
		t.Fatal(err)
	}

	if err := dropunsynced.NewDropUnsynced(w.Phone.UnsyncedDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != content {
		t.Error("the file on the device was removed with the entries")
	}
}
