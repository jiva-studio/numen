package vaultwiring

import (
	"cmp"
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/fitindex"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// coreFolder is the folder of a vault's store that holds the core's own files.
const coreFolder = "core"

// NoteProfiles finds the profile a note type is cut by.
type NoteProfiles interface {
	ResolveNoteProfile(noteType domain.NoteType) (domain.NoteProfile, bool)
}

type ChunkPolicy struct {
	Chunks   *note.ChunkTokens
	Profiles NoteProfiles
}

type IndexPlan struct {
	ChunkPolicy        ChunkPolicy
	ShouldRebuildIndex bool
	VaultReaders       vaultport.VaultReaders
	Writers            vaultwriter.VaultWriters
	TextReaders        textport.Readers
	HandleError        func(error)
}

type TextSearch struct {
	VaultReaders vaultport.VaultReaders
	TextReaders  textport.Readers
	Workers      int
}

func NewTextSearch(plan IndexPlan, workers int) TextSearch {
	return TextSearch{VaultReaders: plan.VaultReaders, TextReaders: plan.TextReaders, Workers: workers}
}

func CutNotes(c ChunkPolicy) chunking.CutNotes {
	cutter := chunking.NewCutNotes(c.Chunks.Get())
	if c.Profiles != nil {
		cutter.FindProfile = c.Profiles.ResolveNoteProfile
	}
	return cutter
}

func setNoteCut(c ChunkPolicy, scan *indexing.Scan) {
	scan.Cut = CutNotes(c)
	scan.ShouldRecut = c.Chunks.Get() > 0
}

func SearchScan(c IndexPlan, db *Index) indexing.Scan {
	walking := vaultreader.IdentifiedReaders{Readers: c.VaultReaders, Options: c.Writers.Options}
	return createScan(walking, db, c.ChunkPolicy, newOrphanVersions(c.VaultReaders, c.Writers, db)).SetRebuild(c.ShouldRebuildIndex)
}

func createScan(walking vaultport.VaultReaders, db *Index, chunks ChunkPolicy, orphans indexing.OrphanVersions) indexing.Scan {
	scan := indexing.NewScan(
		walking,
		db.Vaults(),
		db.Notes(),
		db.NoteQueries(),
		db.Maintenance(),
		db.Sources(),
	)
	setNoteCut(chunks, &scan)
	scan.Walks = &db.Walks
	return indexing.NewScanWithVersions(scan, orphans)
}

func ReadWholeVault(c IndexPlan,
	ctx context.Context, db *Index, source searchsourceport.Source, v domain.Vault, refresh indexing.Refresh,
) (indexing.ReadWholeVault, error) {
	fit := fitindex.New(db.VectorIndex(), c.HandleError, c.ShouldRebuildIndex)
	if err := fit.Execute(ctx, source); err != nil {
		return indexing.ReadWholeVault{}, err
	}
	return buildReadWholeVault(c, db, source, v, refresh)
}

func buildReadWholeVault(c IndexPlan,
	db *Index, source searchsourceport.Source, v domain.Vault, refresh indexing.Refresh,
) (indexing.ReadWholeVault, error) {
	refresh.Force = true
	texts, err := IndexTexts(c, db, v, file.NewReadNoteAgain(createUnreadableFinder(refresh)).Execute)
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	embed, err := SearchEmbed(c, db, source, v)
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	return indexing.NewReadWholeVault(SearchScan(c, db), texts, embed.EmbedWithProgress), nil
}

func createUnreadableFinder(refresh indexing.Refresh) func(ctx context.Context, v domain.Vault, paths []string) ([]string, error) {
	return func(ctx context.Context, v domain.Vault, paths []string) ([]string, error) {
		result, err := refresh.Execute(ctx, v, paths)
		return result.Unreadable, err
	}
}

func SearchEmbed(c IndexPlan, db *Index, source searchsourceport.Source, v domain.Vault) (embedchunks.Embed, error) {
	store, err := derivedfile.OpenDerived(v.Path, c.Writers.Options, coreFolder)
	if err != nil {
		return embedchunks.Embed{}, err
	}
	return embedchunks.NewEmbed(c.VaultReaders, db.Sources(), db.Sources(), store.NewIndexClaim(coreFolder+"/indexing"), c.TextReaders, cmp.Or[searchsourceport.Source](source, none.SearchSource{})), nil
}

func IndexTexts(
	c IndexPlan, db *Index, v domain.Vault, readNote func(ctx context.Context, v domain.Vault, path string) error,
) (indexing.Index, error) {
	if _, err := c.VaultReaders.Open(v); err != nil {
		return indexing.Index{}, err
	}
	cutter := CutNotes(c.ChunkPolicy)
	index := indexing.NewIndex(indexing.IndexDeps{
		Readers: c.VaultReaders, Sources: db.Sources(), Records: db.Sources(), Backlog: db.Sources(), Lookup: db.Sources(),
		Texts: c.TextReaders, Sizes: cutter.Sizes, Legibility: cutter.Legibility, ShouldRebuildIndex: c.ShouldRebuildIndex,
		Versions: newOrphanVersions(c.VaultReaders, c.Writers, db),
	})
	return indexing.NewHandlingIndex(index, c.HandleError, readNote), nil
}
