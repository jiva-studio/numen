package hostvault

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestReadRangeReturnsTheTextOfTheRangeAndTheFileStat(t *testing.T) {
	access, _ := diskVault(t, map[string]string{"Rivers.txt": "the Danube flows east"}, diskHooks{})

	got, err := access.Files.ReadRange(t.Context(), "Rivers.txt", 4, 6)
	if err != nil {
		t.Fatal(err)
	}

	if got.Text != "Danube" || got.Start != 4 {
		t.Errorf("the range is %q at %d, want \"Danube\" at 4", got.Text, got.Start)
	}
	if got.Stat.Path != "Rivers.txt" || got.Stat.Size != int64(len("the Danube flows east")) || got.Stat.ModTime.IsZero() {
		t.Errorf("the file stat is %+v, want the file stat of Rivers.txt with its size", got.Stat)
	}
}

func TestReadRangeWithoutAVaultReturnsErrNoVault(t *testing.T) {
	access := NewAccess(
		Session{GetCurrent: func() (domain.Vault, bool) { return domain.Vault{}, false }},
		Files{}, Writer{}, Lookups{}, Arranger{}, Stores{},
	)

	if _, err := access.Files.ReadRange(t.Context(), "Rivers.txt", 0, 10); !errors.Is(err, plugin.ErrNoVault) {
		t.Errorf("a ranged read with no vault was %v, want plugin.ErrNoVault", err)
	}
}
