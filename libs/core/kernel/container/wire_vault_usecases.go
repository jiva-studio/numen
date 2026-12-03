package container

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

func openIndex(c vaultParts, ctx context.Context) (*vaultIndex, error) {
	return openIndexAt(ctx, c.IndexPath, index.WithQueryLog(c.Clock, c.RecordLog))
}

func openIndexAt(ctx context.Context, indexPath string, queryLog index.Option) (*vaultIndex, error) {
	path, err := indexfolder.Prepare(indexPath)
	if err != nil {
		return nil, err
	}
	db, err := index.Open(ctx, path, queryLog)
	if err != nil {
		return nil, err
	}
	return &vaultIndex{DB: db, File: path, Ledger: indexing.NewLedger(), Versions: version.NewIndexVersions(db.TextVersions())}, nil
}

func watchMoves(ctx context.Context, indexPath string, watcher vaultwatch.Watcher) (<-chan struct{}, error) {
	path, err := indexfolder.Prepare(indexPath)
	if err != nil {
		return nil, err
	}
	return watcher.WatchFile(ctx, path)
}

// noteViews configures move notifications, write admission and index status for note operations.
type noteViews struct {
	Moves     note.TellMove
	Admission vaultport.WriteAdmission
	Follow    note.IndexFollow
}

func createNoteUseCases(c vaultParts, db *vaultIndex, index edit.IndexUpdater, views noteViews) noteUseCases {
	names, links := db.NoteQueries(), db.NoteQueries()
	indexed := db.Sources()

	// One note.Move settles every note that traveled, whether a rename sent it
	// or a move did.
	moveDeps := note.MoveDeps{
		Readers: c.Readers, Writers: c.Writers, Links: links, Names: names,
		Sources: db.Sources(), Index: index, Now: c.Clock,
		Drawing: views.Moves, Sync: c.SyncSetting,
	}
	mover := note.NewMove(moveDeps)

	linking := note.NewEditLinks(c.Readers, c.Writers, index, c.Clock)
	remove := note.NewRemove(c.Writers, links, indexed, indexed, index, views.Admission).WithAbsent(c.AbsentFiles)
	create := note.NewCreate(c.Writers, names, index, c.Clock, views.Admission)
	connecting := note.ConnectionDeps{
		Readers: c.Readers, Writers: c.Writers, Index: index, Now: c.Clock, Links: links, Names: names,
		Admission: views.Admission, Follow: views.Follow,
	}

	return noteUseCases{
		Edit: noteTextUseCases{
			Read:    note.NewRead(c.Readers),
			Write:   note.NewWrite(c.Readers, c.Writers, index, c.Clock, views.Admission),
			Create:  create,
			Linking: linking,
		},
		Properties: noteProperties{Frontmatter: note.NewWriteFrontmatter(c.Readers, c.Writers, index, c.Clock)},
		Place: notePlacementUseCases{
			Move:       mover,
			Rename:     note.NewRename(moveDeps, mover, views.Admission),
			Remove:     remove,
			RemoveNote: note.NewRemoveNote(remove, c.Readers),
			EmptyTrash: note.NewEmptyTrash(c.Writers, textversion.NewTrashVersions(db.Versions, derivedfile.TextStores{Options: c.Options}), views.Admission),
		},
		Connect: noteRelationUseCases{
			SaveConnection:       note.NewSaveConnection(connecting),
			DeleteConnectionSide: note.NewDeleteConnectionSide(connecting),
			DeleteConnection:     note.NewDeleteConnection(connecting),
			Join:                 note.NewJoin(connecting),
			CreateInRelation:     note.NewCreateInRelation(create, names),
		},
	}
}

func createQueryUseCases(db *vaultIndex) query.UseCases {
	links := db.NoteQueries()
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

func createVaultOpener(c vaultParts, db *vaultIndex) *indexing.VaultOpener {
	return createVaultOpenerWith(c, db, c.Readers, c.Watcher)
}

func createVaultOpenerWith(c vaultParts,
	db *vaultIndex, walking vaultport.VaultReaders, watcher indexing.VaultWatcher,
) *indexing.VaultOpener {
	scan := indexing.NewScan(
		walking,
		db.Vaults(),
		db.Notes(),
		db.NoteQueries(),
		db.Maintenance(),
		db.Sources(),
	)
	c.SetNoteCut(&scan)
	scan.Walks = &db.Walks

	orphans := newOrphanVersions(db, c.Options)
	buffered := &indexnote.BufferedNoteRepository{NoteRepository: db.Notes()}
	sweep := indexing.NewSweepVersions(c.Readers, db.Sources(), orphans, note.TrashDir)
	return indexing.ConfigureVaultOpener(
		watcher, indexing.NewScanWithVersions(scan, orphans), buffered, createRefresh(c, db, buffered), sweep,
	)
}

func createRefresh(c vaultParts, db *vaultIndex, notes noteport.NoteRepository) indexing.Refresh {
	return indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: c.Readers, Vaults: db.Vaults(), Notes: notes, Queries: db.Sources(), Sources: db.Sources(),
		Versions: newOrphanVersions(db, c.Options), Now: c.Clock, Cut: c.CutNotes, Ledger: db.Ledger,
	})
}

// newOrphanVersions deletes the text versions of the files a pass finds removed, with their files in the plugin folders.
func newOrphanVersions(db *vaultIndex, options vaultconfig.Options) textversion.TrashVersions {
	return textversion.NewTrashVersions(db.Versions, derivedfile.TextStores{Options: options})
}

func newTextVersions(options vaultconfig.Options, plugins textversion.TextPlugins, clock machineport.Clock, db *vaultIndex) *textVersions {
	files := derivedfile.TextStores{Options: options, Decoded: derivedfile.NewDecodedTexts(derivedfile.DefaultDecodedBudget)}
	stores, readers := db.Versions, vaultreader.Readers{Options: options}
	texts := textversion.NewTexts(stores, files, readers, clock)
	changes := textversion.NewChanges(texts)
	versions := textversion.NewVersions(stores, files, plugins, clock, changes)
	return &textVersions{Versions: versions, Texts: texts, Changes: changes}
}

func getTextReaders(readers textport.Readers, versions *textVersions) textport.Readers {
	if readers != nil {
		return readers
	}
	if versions == nil {
		return nil
	}
	return versions.Texts
}

func setPluginTexts(lender *hostendpoint.Lender, versions *textVersions) {
	if versions == nil {
		lender.Update(func(l *hostendpoint.Lent) { l.Texts = nil })
		return
	}
	texts := hosttext.NewTexts(versions.Versions, versions.Texts)
	lender.Update(func(l *hostendpoint.Lent) { l.Texts = texts })
}

func openPluginData(options vaultconfig.Options, versions *textVersions) *textversion.PluginData {
	if versions == nil {
		return nil
	}
	return textversion.NewPluginData(versions.Versions, derivedfile.PluginStores{Options: options})
}

func openPluginFile(options vaultconfig.Options) *file.OpenPluginFile {
	return file.NewOpenPluginFile(derivedfile.PluginStores{Options: options})
}

func getMediaType() *file.GetMediaType {
	return file.NewGetMediaType(contenttype.Open())
}

func openVaults(c vaultParts, db *vaultIndex, out io.Writer, label string, record func(domain.Vault)) *indexing.OpenVaults[*vaultIndex] {
	return &indexing.OpenVaults[*vaultIndex]{
		CreateOpener: func(i *vaultIndex) *indexing.VaultOpener { return createVaultOpener(c, i) }, Index: db, Out: out, Label: label,
		RecordVault: record,
	}
}
