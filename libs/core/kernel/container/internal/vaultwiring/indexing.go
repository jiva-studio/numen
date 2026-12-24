package vaultwiring

import (
	"cmp"
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// coreFolder is the folder of a vault's store that holds the core's own files.
const coreFolder = "core"

// NoteProfiles finds the profile a note type is cut by.
type NoteProfiles interface {
	ResolveNoteProfile(noteType domain.NoteType) (domain.NoteProfile, bool)
}

type ChunkPolicy struct {
	Chunks   *sourcebridge.ChunkTokens
	Profiles NoteProfiles
}

type IndexPlan struct {
	CollectionReader   embedchunks.CollectionReader
	ChunkPolicy        ChunkPolicy
	ShouldRebuildIndex bool
	VaultReaders       vaultport.VaultReaders
	Writers            vaultwriter.VaultWriters
	TextReaders        textport.Readers
	HandleError        func(error)
}

type TextSearch struct {
	Collections  search.CollectionRanker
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
		db.Vaults().Repository(),
		db.Notes().Repository(),
		db.Notes().Queries(),
		db.Maintenance(),
		db.Chunks().Sources(),
	)
	setNoteCut(chunks, &scan)
	scan.Walks = &db.Walks
	return indexing.NewScanWithVersions(scan, orphans)
}

func ReadWholeVault(c IndexPlan,
	db *Index, source searchsourceport.Source, v domain.Vault, refresh indexing.Refresh,
) (indexing.ReadWholeVault, error) {
	refresh.Force = true
	texts, err := IndexTexts(c, db, v, indexing.NewReadNoteAgain(refresh).Execute)
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	embed, err := SearchEmbed(c, db, source, v)
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	fit := indexing.NewFitIndex(db.Chunks().VectorIndex(), c.HandleError, c.ShouldRebuildIndex)
	return indexing.NewReadWholeVault(SearchScan(c, db), texts, embed.EmbedWithProgress).WithFit(fit, source), nil
}

func SearchEmbed(c IndexPlan, db *Index, source searchsourceport.Source, v domain.Vault) (embedchunks.Embed, error) {
	store, err := derivedfile.OpenDerived(v.Path, c.Writers.Options, coreFolder)
	if err != nil {
		return embedchunks.Embed{}, err
	}
	sources := db.Chunks().Sources()
	embed := embedchunks.NewEmbed(c.VaultReaders, sources, sources, store.NewIndexClaim(coreFolder+"/indexing"), c.TextReaders, cmp.Or[searchsourceport.Source](source, none.SearchSource{}))
	embed.Collections = NewCollectionWorker(c, db)
	return embed, nil
}

func NewCollectionWorker(c IndexPlan, db *Index) embedchunks.CollectionWorker {
	return embedchunks.CollectionWorker{Reader: c.CollectionReader, Index: db.Chunks().Collections()}
}

func IndexTexts(
	c IndexPlan, db *Index, v domain.Vault, readNote func(ctx context.Context, v domain.Vault, path string) error,
) (indexing.Index, error) {
	if _, err := c.VaultReaders.Open(v); err != nil {
		return indexing.Index{}, err
	}
	cutter := CutNotes(c.ChunkPolicy)
	index := indexing.NewIndex(indexing.IndexDeps{
		Readers: c.VaultReaders, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
		Texts: c.TextReaders, Sizes: cutter.Sizes, Legibility: cutter.Legibility, ShouldRebuildIndex: c.ShouldRebuildIndex,
		Versions: newOrphanVersions(c.VaultReaders, c.Writers, db),
	})
	return indexing.NewHandlingIndex(index, c.HandleError, readNote), nil
}
