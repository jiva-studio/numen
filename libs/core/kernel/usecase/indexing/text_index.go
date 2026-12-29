package indexing

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// sourcesPerQuery is the page size of the query for sources that need text,
// so a library of any size is processed in pages.
const sourcesPerQuery = 100

// Index cuts the live text versions of the files a vault holds into chunks, in two passes.
// The first records every file of the vault, without opening it. The second reads the live text of every
// file that has text and needs it, and cuts it into chunks, one write per file.
type Index struct {
	readers vaultport.VaultReaders
	sources sourceport.SourceRepository
	queries sourceQueries
	texts   textport.Readers

	sizes              chunking.Sizes
	legibility         chunking.Legibility
	shouldRebuildIndex bool

	lostTexts    LostTexts
	errorHandler window.ErrorHandler
	readNote     func(ctx context.Context, v domain.Vault, path string) error
}

// LostTexts deletes the texts of the files that were deleted from a vault, once the index holds every file of it.
type LostTexts interface {
	Execute(ctx context.Context, v domain.Vault) error
}

// IndexDeps is what NewIndex takes: the vault readers, the source repository that stores sources and chunks,
// the queries that report which sources the index records, which still need text and the text kept for the
// ones that left, the text readers, the sizes and the legibility of a cut, and whether the index is rebuilt.
// Nil Texts means no file has text, and nil LostTexts deletes no text.
type IndexDeps struct {
	Readers vaultport.VaultReaders
	Sources sourceport.SourceRepository
	Records SourceRecords
	Backlog SourceBacklog
	Lookup  RemovalLookup
	Texts   textport.Readers

	LostTexts LostTexts

	Sizes              chunking.Sizes
	Legibility         chunking.Legibility
	ShouldRebuildIndex bool
}

// NewIndex creates an Index. The result ignores the errors a pass reports and reads no note again before it
// is cut; NewHandlingIndex adds both.
func NewIndex(d IndexDeps) Index {
	return Index{
		readers: d.Readers, sources: d.Sources, texts: d.Texts, lostTexts: d.LostTexts,
		sizes: d.Sizes, legibility: d.Legibility, shouldRebuildIndex: d.ShouldRebuildIndex,
		queries: sourceQueries{records: d.Records, backlog: d.Backlog, lookup: d.Lookup},
	}
}

// NewHandlingIndex returns base with errorHandler receiving the errors a pass reports and readNote called
// to read a note again before it is cut. A nil errorHandler or readNote does neither.
func NewHandlingIndex(base Index, errorHandler window.ErrorHandler, readNote func(ctx context.Context, v domain.Vault, path string) error) Index {
	base.errorHandler, base.readNote = errorHandler, readNote
	return base
}

// IndexWithProgress runs Execute with onProgress reporting each step when
// non-nil, and leaves uncut every source isSkipped names when non-nil.
func (u Index) IndexWithProgress(
	ctx context.Context, v domain.Vault, onProgress func(vaultreading.IndexResult), isSkipped func(path string) bool,
) (vaultreading.IndexResult, error) {
	return u.run(ctx, v, onProgress, isSkipped)
}

// Execute brings the chunks of one vault's file texts up to date with what is
// on disk.
func (u Index) Execute(ctx context.Context, v domain.Vault) (vaultreading.IndexResult, error) {
	return u.run(ctx, v, nil, nil)
}

func (u Index) run(
	ctx context.Context, v domain.Vault, onProgress func(vaultreading.IndexResult), isSkipped func(path string) bool,
) (vaultreading.IndexResult, error) {
	var res vaultreading.IndexResult

	on, err := u.open(v)
	if err != nil {
		return res, err
	}
	noteStats, notePaths, err := newDiscoverer(u).discover(ctx, v, on, &res)
	if err != nil {
		return res, err
	}
	notePaths, err = newOutdatedIndex(u).dropOutdatedText(ctx, v, on, notePaths, &res)
	if err != nil {
		return res, err
	}
	if err := newCutter(u, onProgress, isSkipped).cut(ctx, v, on, noteStats, notePaths, &res); err != nil {
		return res, err
	}
	return res, u.deleteLostTexts(ctx, v)
}

func (u Index) deleteLostTexts(ctx context.Context, v domain.Vault) error {
	if u.lostTexts == nil {
		return nil
	}
	if err := u.lostTexts.Execute(ctx, v); err != nil {
		return fmt.Errorf("delete the texts of the removed files of %s: %w", v.Name, err)
	}
	return nil
}

// IndexOne brings a single file's chunks up to date with its live text
// version. It is what the index does when the versions of a file change.
func (u Index) IndexOne(ctx context.Context, v domain.Vault, path string) (vaultreading.IndexResult, error) {
	var res vaultreading.IndexResult
	on, err := u.open(v)
	if err != nil {
		return res, err
	}
	return res, newCutter(u, nil, nil).readSource(ctx, v, on, path, u.sizes.Resolve(), &res)
}

// openVault is one vault as a cut reads it: its files and the text versions of them.
type openVault struct {
	files vaultport.VaultReader
	texts textport.VaultTexts
}

func (u Index) open(v domain.Vault) (openVault, error) {
	files, err := u.readers.Open(v)
	if err != nil {
		return openVault{}, err
	}
	if u.texts == nil {
		return openVault{files: files, texts: noTexts{files: files}}, nil
	}
	texts, err := u.texts.Open(v)
	if err != nil {
		return openVault{}, err
	}
	return openVault{files: files, texts: texts}, nil
}

// noTexts is a vault with no text versions: every file has no text, and no
// text is requested.
type noTexts struct {
	files vaultport.VaultReader
}

// GetContentHash hashes the file from a stream on every call: with no versions there is no record to keep.
func (t noTexts) GetContentHash(ctx context.Context, path string) (string, error) {
	return hashStream(ctx, t.files, path)
}

func (noTexts) FindLiveVersion(context.Context, string, string) (domain.TextVersionID, error) {
	return "", text.ErrNoText
}

func (noTexts) GetLiveText(context.Context, string, string) (domain.VersionText, error) {
	return domain.VersionText{}, text.ErrNoText
}

func (noTexts) GetVersionText(context.Context, string, domain.TextVersionID) (domain.VersionText, error) {
	return domain.VersionText{}, text.ErrNoText
}

func (noTexts) IsTextSource(context.Context, string) (bool, error) { return false, nil }

// Recipe returns the recipe that names the version reader and the chunk sizes.
func (u Index) Recipe() string { return chunking.GetTextVersionRecipe(u.sizes.Resolve()) }

// IsRebuildingIndex reports whether a source the index remembers is cut again.
func (u Index) IsRebuildingIndex() bool { return u.shouldRebuildIndex }
