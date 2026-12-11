package vaultwiring

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"

	indexnote "github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/version"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hosttext"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/indexfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func OpenIndex(c Parts, ctx context.Context) (*Index, error) {
	return OpenIndexAt(ctx, c.IndexPath, index.WithQueryLog(c.Clock, c.RecordLog))
}

func OpenIndexAt(ctx context.Context, indexPath string, queryLog index.Option) (*Index, error) {
	path, err := indexfolder.Prepare(indexPath)
	if err != nil {
		return nil, err
	}
	db, err := index.Open(ctx, path, queryLog)
	if err != nil {
		return nil, err
	}
	return &Index{DB: db, File: path, Ledger: indexing.NewLedger(), Versions: version.NewIndexVersions(db.Vaults().TextVersions())}, nil
}

func WatchMoves(ctx context.Context, indexPath string, watcher vaultwatch.Watcher) (<-chan struct{}, error) {
	path, err := indexfolder.Prepare(indexPath)
	if err != nil {
		return nil, err
	}
	return watcher.WatchFile(ctx, path)
}

// NoteViews configures move notifications and write admission for note operations.
type NoteViews struct {
	Moves     note.TellMove
	Admission vaultport.WriteAdmission
}

func CreateNoteUseCases(c Parts, db *Index, index edit.IndexUpdater, views NoteViews) NoteUseCases {
	names, links := db.Notes().Queries(), db.Notes().Queries()
	indexed := db.Chunks().Sources()

	// One note.Move settles every note that traveled, whether a rename sent it
	// or a move did.
	moveDeps := note.MoveDeps{
		Readers: c.Readers, Writers: c.Writers, Links: links, Names: names,
		Sources: db.Chunks().Sources(), Index: index, Now: c.Clock, Entropy: GetEntropy(),
		Drawing: views.Moves, Sync: c.FollowSetting,
	}
	mover := note.NewMove(moveDeps)

	linking := note.NewEditLinks(c.Readers, c.Writers, index, c.Clock, GetEntropy())
	remove := note.NewRemove(c.Writers, links, indexed, indexed, index, views.Admission).WithAbsent(c.AbsentFiles)
	create := note.NewCreate(c.Writers, names, index, c.Clock, GetEntropy(), views.Admission)
	connecting := note.ConnectionDeps{
		Readers: c.Readers, Writers: c.Writers, Index: index, Now: c.Clock, Entropy: GetEntropy(), Links: links, Names: names,
		Admission: views.Admission,
	}

	return NoteUseCases{
		Edit: NoteTextUseCases{
			Read:    note.NewRead(c.Readers),
			Write:   note.NewWrite(c.Readers, c.Writers, index, c.Clock, GetEntropy(), views.Admission),
			Create:  create,
			Linking: linking,
		},
		Properties: NoteProperties{Frontmatter: note.NewWriteFrontmatter(c.Readers, c.Writers, index, c.Clock, GetEntropy())},
		Place: NotePlacementUseCases{
			Move:       mover,
			Rename:     note.NewRename(moveDeps, mover, views.Admission),
			Remove:     remove,
			RemoveNote: note.NewRemoveNote(remove, c.Readers),
			EmptyTrash: note.NewEmptyTrash(c.Writers, newOrphanVersions(c.Readers, c.Writers, db), views.Admission),
		},
		Connect: NoteRelationUseCases{
			SaveConnection:       note.NewSaveConnection(connecting),
			DeleteConnectionSide: note.NewDeleteConnectionSide(connecting),
			DeleteConnection:     note.NewDeleteConnection(connecting),
			Join:                 note.NewJoin(connecting),
			CreateInRelation:     note.NewCreateInRelation(create, names),
		},
	}
}

func CreateQueryUseCases(db *Index) query.UseCases {
	links := db.Notes().Queries()
	return query.UseCases{
		Refer: query.LinkQueries{
			Links:        query.NewShowLinks(links),
			Backlinks:    query.NewListBacklinks(links),
			ResolveLinks: query.NewResolveLinks(links),
		},
		Browse: query.BrowseQueries{
			Connection: query.NewGetConnection(links),
		},
	}
}

func CreateVaultOpener(c Parts, db *Index) *indexing.VaultOpener {
	return CreateVaultOpenerWith(c, db, c.Readers, c.Watcher)
}

func CreateVaultOpenerWith(c Parts,
	db *Index, walking vaultport.VaultReaders, watcher indexing.VaultWatcher,
) *indexing.VaultOpener {
	orphans := newOrphanVersions(c.Readers, c.Writers, db)
	buffered := &indexnote.BufferedNoteRepository{NoteRepository: db.Notes().Repository()}
	scan := createScan(vaultreader.IdentifiedReaders{Readers: walking, Options: c.Options}, db, c.ChunkPolicy, orphans)
	return indexing.ConfigureVaultOpener(watcher, scan, buffered, CreateRefresh(c, db, buffered),
		indexing.NewSweepVersions(c.Readers, db.Chunks().Sources(), orphans, note.TrashDir), c.Writers)
}

func CreateRefresh(c Parts, db *Index, notes noteport.NoteRepository) indexing.Refresh {
	return indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: c.Readers, Vaults: db.Vaults().Repository(), Notes: notes, Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(),
		Versions: newOrphanVersions(c.Readers, c.Writers, db), Now: c.Clock, Cut: CutNotes(c.ChunkPolicy), Ledger: db.Ledger,
	})
}

func newOrphanVersions(readers vaultport.VaultReaders, writers vaultwriter.VaultWriters, db *Index) textversion.TrashVersions {
	return textversion.NewTrashVersions(db.Versions, derivedfile.TextStores{Options: writers.Options}, readers, writers)
}

func NewTextVersions(options vaultconfig.Options, plugins textversion.TextPlugins, clock machineport.Clock, db *Index) *TextVersions {
	files := derivedfile.TextStores{Options: options, Decoded: derivedfile.NewDecodedTexts(derivedfile.DefaultDecodedBudget)}
	stores, readers := db.Versions, vaultreader.Readers{Options: options}
	texts := textversion.NewTexts(stores, files, readers, clock)
	changes := textversion.NewChanges(texts)
	versions := textversion.NewVersions(stores, files, plugins, clock, changes)
	return &TextVersions{Versions: versions, Texts: texts, Changes: changes}
}

func GetTextReaders(readers textport.Readers, versions *TextVersions) textport.Readers {
	if readers != nil {
		return readers
	}
	if versions == nil {
		return nil
	}
	return versions.Texts
}

func SetPluginTexts(lender *hostendpoint.Lender, versions *TextVersions) {
	if versions == nil {
		lender.Update(func(l *hostendpoint.Lent) { l.Texts = nil })
		return
	}
	texts := hosttext.NewTexts(versions.Versions, versions.Texts)
	lender.Update(func(l *hostendpoint.Lent) { l.Texts = texts })
}

func OpenPluginData(options vaultconfig.Options, versions *TextVersions) *textversion.PluginData {
	if versions == nil {
		return nil
	}
	return textversion.NewPluginData(versions.Versions, derivedfile.PluginStores{Options: options})
}

func OpenPluginFile(options vaultconfig.Options) *file.OpenPluginFile {
	return file.NewOpenPluginFile(derivedfile.PluginStores{Options: options})
}

func GetMediaType() *file.GetMediaType {
	return file.NewGetMediaType(contenttype.Open())
}

func OpenVaults(c Parts, db *Index, out io.Writer, label string, record func(domain.Vault)) *indexing.OpenVaults[*Index] {
	return &indexing.OpenVaults[*Index]{
		CreateOpener: func(i *Index) *indexing.VaultOpener { return CreateVaultOpener(c, i) }, Index: db, Out: out, Label: label,
		RecordVault: record,
	}
}
