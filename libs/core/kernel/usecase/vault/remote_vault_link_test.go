package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestAPathInsideAVaultReachedThroughALinkIsRefusedBeforeItsFolderIsMade(t *testing.T) {
	f := newRemoteFixture(t)
	library := f.makeFolder("Library")
	if _, err := f.open.Execute(t.Context(), "r-0", library); err != nil {
		t.Fatal(err)
	}
	f.provider.connected = nil
	link := filepath.Join(t.TempDir(), "Shelf")
	if err := os.Symlink(library, link); err != nil {
		t.Skipf("this machine does not make symlinks: %v", err)
	}
	earlier := testsupport.GetMachine().Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(library, earlier, earlier); err != nil {
		t.Fatal(err)
	}

	_, err := f.open.Execute(t.Context(), "r-1", filepath.Join(link, "Travel"))

	var overlap *domain.OverlapError
	if !errors.As(err, &overlap) || !overlap.IsInside {
		t.Fatalf("the error is %v, want the path inside the vault Library", err)
	}
	info, statErr := os.Stat(library)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if !info.ModTime().Equal(earlier) {
		t.Errorf("the folder of the vault changed at %v: a folder was made in it", info.ModTime())
	}
	if len(f.provider.connected) != 0 {
		t.Errorf("the provider was asked to connect %+v", f.provider.connected)
	}
	if listed := f.listVaults(); len(listed) != 1 {
		t.Errorf("the list holds %d vaults, want Library alone", len(listed))
	}
}
