package fetchfile_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func countStagedBytes(t *testing.T, w *synctest.PhoneWorld) int64 {
	t.Helper()
	files, err := w.Phone.Host.Store(synctest.PhoneVault).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	total := int64(0)
	for _, file := range files {
		if strings.HasSuffix(file.Name, ".part") {
			total += file.Size
		}
	}
	return total
}

func TestFetchFile_KeepsTheBytesOfALargeFileWhenTheVaultRefusesToPlaceIt(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	path := "Videos/Lecture.mp4"
	want := w.Computer.WriteFileOfSize(synctest.ComputerVault, path, 65<<20)
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)
	w.SyncPhone(t)
	vault := w.Phone.Vaults.With(synctest.PhoneVault)
	vault.Refuse(path, errRefused)

	err := w.Fetch(t.Context(), path)

	if !errors.Is(err, errRefused) {
		t.Fatalf("error = %v, want the refusal of the vault", err)
	}
	if got := countStagedBytes(t, w); got < int64(len(want)) {
		t.Errorf("the store keeps %d downloaded bytes, want the %d of the file", got, len(want))
	}
	vault.Refuse(path, nil)
	if err := w.Fetch(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, path); !ok || got != want {
		t.Errorf("file of %d bytes (there: %v), want the %d bytes of the computer", len(got), ok, len(want))
	}
}
