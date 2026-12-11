package editor

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"

	"path/filepath"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"

	indexnote "github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/clock"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
	"github.com/jiva-studio/numen/libs/core/kernel/port/indexport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"

	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"

	themeusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/theme"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// derivedCoreFolder is the folder of a vault's store that holds the core's own files.
const derivedCoreFolder = "core"

// readingParts is the parts of an installation that read a vault into a cache at a path. The
// composition root imports this package, so its tests assemble them here.
type readingParts struct {
	indexPath          string
	shouldRebuildIndex bool
	texts              textport.Readers
	chunks             *sourcebridge.ChunkTokens
	watches            *vaultwatch.Hub
}

func newReadingParts(indexPath string, shouldRebuildIndex bool, texts textport.Readers) readingParts {
	return readingParts{
		indexPath:          indexPath,
		shouldRebuildIndex: shouldRebuildIndex,
		texts:              texts,
		chunks:             &sourcebridge.ChunkTokens{},
		watches:            vaultwatch.NewHub(),
	}
}

// OpenIndex opens the cache. The caller closes it.
func (w readingParts) OpenIndex(ctx context.Context) (*testIndex, error) {
	db, err := index.Open(ctx, w.indexPath)
	if err != nil {
		return nil, err
	}
	queries := db.NoteQueries()
	target := &testIndex{closer: db, vectors: db.VectorIndex(), ledger: indexing.NewLedger()}
	target.Stores.Vaults, target.Stores.Notes, target.Stores.Maintenance = db.Vaults(), db.Notes(), db.Maintenance()
	target.NoteQueries.FileStats, target.NoteQueries.Headings, target.NoteQueries.Links = queries, queries, queries
	target.NoteQueries.LinkBatches = db.NoteQueryReads()
	target.NoteQueries.NamedPaths, target.NoteQueries.NoteRefs, target.NoteQueries.NoteTypes = queries, queries, queries
	target.NoteQueries.OpeningNote = queries
	target.Chunks.Lexical, target.Chunks.Nearest, target.Chunks.Progress = db.ChunkSearch(), db.ChunkSearch(), db.ChunkVectors()
	target.Chunks.Vectors, target.Chunks.VectorQueries = db.Sources(), db.Sources()
	target.Source.Sources, target.Source.SourceRecords, target.Source.SourceBacklog = db.Sources(), db.Sources(), db.Sources()
	target.Source.RemovalLookup = db.Sources()
	return target, nil
}

// testIndex is the part of an open index the tests of the window read and write.
type testIndex struct {
	closer  io.Closer
	vectors indexing.VectorIndex
	walks   indexing.Walks
	ledger  *indexing.Ledger

	Stores struct {
		Vaults      indexport.VaultRepository
		Notes       noteport.NoteRepository
		Maintenance indexing.IndexMaintenance
	}
	NoteQueries struct {
		FileStats   indexing.FileStats
		Headings    query.Headings
		Links       noteport.LinkQueries
		LinkBatches noteport.LinkBatches
		NamedPaths  query.NamedPaths
		NoteRefs    noteport.NoteRefs
		NoteTypes   noteport.NoteTypes
		OpeningNote query.OpeningNote
	}
	Chunks struct {
		Lexical       search.LexicalQueries
		Nearest       search.NearestQueries
		Progress      indexing.IndexProgress
		Vectors       embedchunks.VectorRepository
		VectorQueries embedchunks.VectorQueries
	}
	Source struct {
		Sources       sourceport.SourceRepository
		SourceRecords indexing.SourceRecords
		SourceBacklog indexing.ScanSources
		RemovalLookup indexing.RemovalLookup
	}
}

func (i *testIndex) Close() error { return i.closer.Close() }

func (i *testIndex) Walks() *indexing.Walks { return &i.walks }

func (i *testIndex) Ledger() *indexing.Ledger { return i.ledger }

func (i *testIndex) VectorIndex() indexing.VectorIndex { return i.vectors }

func (w readingParts) GetVaultReaders() vaultport.VaultReaders { return vaultreader.Readers{} }

// GetVaultWatcher monitors vaults for external filesystem changes.
func (w readingParts) GetVaultWatcher() indexing.VaultWatcher {
	return vaultwatch.Watcher{Hub: w.watches.GetShared()}
}

func (w readingParts) cutNotes() chunking.CutNotes {
	return chunking.NewCutNotes(w.chunks.Get())
}

func (w readingParts) setNoteCut(scan *indexing.Scan) {
	scan.Cut = w.cutNotes()
	scan.ShouldRecut = w.chunks.Get() > 0
}

func (w readingParts) scan(db *testIndex, rebuild bool) indexing.Scan {
	scan := indexing.NewScan(w.GetVaultReaders(), db.Stores.Vaults, db.Stores.Notes, db.NoteQueries.FileStats, db.Stores.Maintenance, db.Source.SourceBacklog)
	w.setNoteCut(&scan)
	scan.Walks = db.Walks()
	return scan.SetRebuild(rebuild)
}

// GetRefresh brings named notes up to date in the index, over the notes of the cache.
func (w readingParts) GetRefresh(db *testIndex) indexing.Refresh {
	return w.makeRefresh(db, db.Stores.Notes)
}

func (w readingParts) makeRefresh(db *testIndex, notes noteport.NoteRepository) indexing.Refresh {
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: w.GetVaultReaders(), Vaults: db.Stores.Vaults, Notes: notes,
		Queries: db.Source.RemovalLookup, Sources: db.Source.Sources, Now: clock.System{},
		Ledger: indexing.NewLedger(),
	})
	refresh.Cut = w.cutNotes()
	refresh.Ledger = db.Ledger()
	return refresh
}

// OpenVaultWith is how a vault is opened over the readers and the watcher given.
func (w readingParts) OpenVaultWith(
	db *testIndex, walkCountingReaders vaultport.VaultReaders, watcher indexing.VaultWatcher,
) *indexing.VaultOpener {
	scan := indexing.NewScan(walkCountingReaders, db.Stores.Vaults, db.Stores.Notes, db.NoteQueries.FileStats, db.Stores.Maintenance, db.Source.SourceBacklog)
	w.setNoteCut(&scan)
	scan.Walks = db.Walks()
	buffered := &indexnote.BufferedNoteRepository{NoteRepository: db.Stores.Notes}
	return indexing.ConfigureVaultOpener(watcher, scan, buffered, w.makeRefresh(db, buffered),
		indexing.NewSweepVersions(w.GetVaultReaders(), db.Source.SourceRecords, retainedVersions{}, ".trash"), vaultwriter.VaultWriters{})
}

// retainedVersions deletes no text versions.
type retainedVersions struct{}

func (retainedVersions) DeleteUnder(context.Context, domain.Vault, string, []string) error {
	return nil
}

// ReadWholeVault reads the notes, cuts the file texts and makes the vectors of a vault.
func (w readingParts) ReadWholeVault(
	ctx context.Context, db *testIndex, embedder searchsourceport.Source, v domain.Vault, rebuild bool,
) (indexing.ReadWholeVault, error) {
	fit := indexing.NewFitIndex(db.VectorIndex(), nil, rebuild)
	if err := fit.Execute(ctx, embedder); err != nil {
		return indexing.ReadWholeVault{}, err
	}
	if _, err := w.GetVaultReaders().Open(v); err != nil {
		return indexing.ReadWholeVault{}, err
	}
	refresh := w.GetRefresh(db)
	refresh.Force = true
	readNote := func(ctx context.Context, v domain.Vault, path string) error {
		res, err := refresh.Execute(ctx, v, []string{path})
		if err != nil {
			return err
		}
		if slices.Contains(res.Unreadable, path) {
			return fmt.Errorf("%s: the note could not be read", path)
		}
		return nil
	}
	cutter := w.cutNotes()
	base := indexing.NewIndex(indexing.IndexDeps{
		Readers: w.GetVaultReaders(), Sources: db.Source.Sources, Records: db.Source.SourceRecords, Backlog: db.Source.SourceBacklog, Lookup: db.Source.RemovalLookup,
		Texts: w.texts, Sizes: cutter.Sizes, Legibility: cutter.Legibility, ShouldRebuildIndex: rebuild,
	})
	texts := indexing.NewHandlingIndex(base, nil, readNote)
	store, err := derivedfile.OpenDerived(v.Path, vaultconfig.Options{}, derivedCoreFolder)
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	if embedder == nil {
		embedder = none.SearchSource{}
	}
	embed := embedchunks.NewEmbed(w.GetVaultReaders(), db.Chunks.VectorQueries, db.Chunks.Vectors, store.NewIndexClaim(derivedCoreFolder+"/indexing"), w.texts, embedder)
	return indexing.NewReadWholeVault(w.scan(db, rebuild), texts, embed.EmbedWithProgress), nil
}

func openThemes(registryPath string, interfaceScale, textScale float64, say func(string)) (*theme.Service, error) {
	folder := filepath.Dir(registryPath)
	hub := vaultwatch.NewHub()
	files, err := themefiles.OpenAt(filepath.Join(folder, "themes"), hub.GetShared())
	sources := themeusecase.Sources{Presets: files, Own: files, Plugins: nil}
	getPath := func() (string, error) { return filepath.Join(folder, "numen.json"), nil }

	declarations := func(owner string) ([]manifest.Setting, bool) {
		if owner == settingsdomain.AppOwner {
			return settingsadapter.GetAppDeclaration(), true
		}
		return nil, false
	}
	registries := func(name string) ([]string, bool) {
		if name != settingsdomain.RegistryThemes {
			return nil, false
		}
		var names []string
		for _, one := range themedomain.ListThemes(files.ListPresets(), nil, files.ListOwnThemes()) {
			names = append(names, one.Name)
		}
		return names, true
	}
	store := assemblySettingsStore{settingsadapter.NewStore(settingsadapter.NewFiles(), getPath, declarations, registries)}
	list := settingsusecase.NewListSettingValues(
		settingsadapter.JSONCodec{}, store, assemblySettingsDefaults{}, settingsadapter.AppDeclaration{}, none.PluginInfos{},
	)
	feed := settingsusecase.NewPublishSettingChanges(list, settingsusecase.PublishDeps{
		Broker: settingevents.New(), Watcher: settingevents.FileWatcher{Hub: hub.GetShared()}, GetPath: getPath,
		AddDetected: func(settingsdomain.Values) {}, Report: func(error) {},
	})
	check := settingsusecase.NewCheckSettings(
		settingsadapter.JSONCodec{}, declarations, registries, none.PluginSettings{},
	)
	write := settingsusecase.NewWriteSettings(check, store, feed)

	readAppearance := appearanceReaderFunc(settingsusecase.NewReadAppearance(store).Execute)
	writeAppearance := appearanceWriterFunc(settingsusecase.NewWriteAppearance(settingsadapter.JSONCodec{}, write).Execute)
	warnings := themeWarningsFunc(say)
	scales := themeusecase.NewScales(interfaceScale, textScale)
	interfaceBounds, textBounds := settingsadapter.GetInterfaceScaleBounds(), settingsadapter.GetTextScaleBounds()
	return theme.NewService(
		themeusecase.NewGetThemes(sources, readAppearance, warnings, scales,
			themeusecase.Bounds{Min: interfaceBounds.Min, Max: interfaceBounds.Max},
			themeusecase.Bounds{Min: textBounds.Min, Max: textBounds.Max}),
		themeusecase.NewReadTheme(sources),
		themeusecase.NewWriteAppearance(sources, writeAppearance, warnings, scales),
		themeusecase.NewWatchThemes(sources, files, 0, nil),
	), err
}

type appearanceReaderFunc func() (themedomain.Appearance, error)

func (r appearanceReaderFunc) ReadAppearance() (themedomain.Appearance, error) { return r() }

type appearanceWriterFunc func(themedomain.Appearance) error

func (w appearanceWriterFunc) WriteAppearance(selected themedomain.Appearance) error {
	return w(selected)
}

type themeWarningsFunc func(string)

func (w themeWarningsFunc) WarnTheme(text string) {
	if w != nil {
		w(text)
	}
}

type assemblySettingsStore struct{ store *settingsadapter.Store }

func (s assemblySettingsStore) ReadChecked() (settingsusecase.StoredSettings, error) {
	file, err := s.store.ReadChecked()
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (s assemblySettingsStore) ReadUnchecked() (settingsusecase.StoredSettings, error) {
	file, err := s.store.ReadUnchecked()
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (s assemblySettingsStore) WriteJSON(entries []settingsdomain.Setting) (string, uint64, error) {
	return s.store.WriteJSON(entries)
}

type assemblySettingsDefaults struct{}

func (assemblySettingsDefaults) GetDefaults() settingsusecase.StoredSettings {
	return settingsadapter.Defaults{}.GetDefaults()
}
