package vaultwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
)

func GetPluginLookups(db *Index) hostvault.Lookups {
	queries, frontmatter, feed := db.Notes().Queries(), db.Notes().QueryReads(), db.Feed().Files()
	return hostvault.Lookups{
		Notes: hostvault.Notes{
			Notes:      query.NewGetNotes(queries),
			Types:      query.NewGetTypes(queries),
			NamedPaths: query.NewListNamedPaths(queries),
			TypedPaths: query.NewListPathsOfType(queries),
		},
		Changes: hostvault.Changes{
			Frontmatter: query.NewReadFrontmatter(frontmatter, feed, query.GetFrontmatterLimits()),
			FileChanges: query.NewListFileChanges(feed),
		},
		Links: hostvault.Links{
			Links:     query.NewListLinks(queries),
			Backlinks: query.NewListBacklinks(queries),
			Targets:   query.NewResolveLinks(queries),
		},
	}
}

func GetNoteChanges(notes NoteUseCases, report note.WriteReporter) hostvault.NoteChanges {
	return hostvault.NoteChanges{
		Rename: note.NewReportedRename(notes.Place.Rename, report), Move: note.NewReportedMove(notes.Place.Move, report),
		Remove: note.NewReportedRemoveNote(notes.Place.RemoveNote, report), Links: notes.Edit.Linking,
		AddLinks: note.NewAddLinks(notes.Edit.Linking), CreateRelated: notes.Connect.CreateInRelation,
	}
}
