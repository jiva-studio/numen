// Package textstore opens the stores of the text versions of one vault for tests: an index of the test's own and the
// files under the folder of the vault.
package textstore

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/version"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textfake"
)

// Stores is the stores of the text versions of a vault.
type Stores struct {
	Vault    domain.Vault
	Index    *index.DB
	Versions version.IndexVersions
	Files    derivedfile.TextStores
	Folders  derivedfile.PluginStores
	clock    *textfake.SteppingClock
}

// Open opens the stores of a vault with no file in a folder of the test's own.
func Open(tb testing.TB, id domain.VaultID) *Stores {
	tb.Helper()
	v := domain.Vault{ID: id, Name: string(id), Path: tb.TempDir()}
	return NewStores(indexfile.Open(tb, v), v)
}

// NewStores returns the stores of a vault that the index holds.
func NewStores(db *index.DB, v domain.Vault) *Stores {
	return &Stores{
		Vault: v, Index: db, Versions: version.NewIndexVersions(db.Vaults().TextVersions()), clock: textfake.NewSteppingClock(),
	}
}

// GetParts returns what the use cases of the text versions are built over: the records, the files of the texts, the files
// of the vault on the disk and a clock.
func (s *Stores) GetParts() (version.IndexVersions, derivedfile.TextStores, vaultreader.Readers, *textfake.SteppingClock) {
	return s.Versions, s.Files, vaultreader.Readers{}, s.clock
}

// ListRecords lists the records filed at the path or under it, and with the path "" every one of the vault.
func (s *Stores) ListRecords(tb testing.TB, path string) []text.Record {
	tb.Helper()
	records, err := s.Index.Vaults().TextVersions().ListVersionsUnder(tb.Context(), s.Vault.ID, path)
	if err != nil {
		tb.Fatal(err)
	}
	return records
}

// ListFiles lists the names of the files of the texts of the vault.
func (s *Stores) ListFiles(tb testing.TB) []string {
	tb.Helper()
	files, err := s.Files.Open(s.Vault)
	if err != nil {
		tb.Fatal(err)
	}
	found, err := files.ListTextFiles(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}
	names := make([]string, 0, len(found))
	for _, one := range found {
		names = append(names, one.Path)
	}
	return names
}

// SaveSource records a file of the vault as a scan does.
func (s *Stores) SaveSource(tb testing.TB, source domain.Source) {
	tb.Helper()
	if source.FileStat.Kind == "" {
		source.FileStat.Kind = domain.KindFile
	}
	if err := s.Index.Chunks().Sources().SaveSource(tb.Context(), s.Vault.ID, source); err != nil {
		tb.Fatal(err)
	}
}
