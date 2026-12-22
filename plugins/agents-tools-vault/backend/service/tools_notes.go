package service

import (
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/linkswire"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/noteswire"
)

func createNoteTools() []registration {
	return []registration{
		bind(createReadSpec("note_read", "Read Note",
			"Read the prose of a note, the text below its frontmatter, with its title and fingerprint. A note is read in parts "+
				"of at most 16000 bytes: offset and length choose the part, total gives the length of the whole prose, and "+
				"nextOffset the offset of the next part. A shorter note is read whole."),
			(*call).createNotes, noteswire.ReadNote),
		bind(createWriteSpec("note_create", "Create Note",
			"Create a note with a title and its prose in a folder; the title names the file. With related and role, the new "+
				"note is connected to an existing note as its parent, child or jump, and is created in the folder of that "+
				"note when no folder is given. A note that exists is not overwritten."),
			(*call).createCreator, noteswire.CreateNote),
		bind(createWriteSpec("note_write", "Write Note",
			"Replace the whole prose of an existing note below its frontmatter. The frontmatter is kept as it is; "+
				"a text that begins with a frontmatter block is rejected. A note that does not exist is rejected: note_create "+
				"creates notes. With the fingerprint note_read returned, a write over a newer version of the note is rejected."),
			(*call).createNotes, noteswire.WriteNote),
		bind(createWriteSpec("note_edit", "Edit Note",
			"Replace one passage of the prose of a note: oldText must occur exactly once in the prose, and newText is put "+
				"in its place. The rest of the note, its frontmatter included, is kept as it is. Needs the fingerprint "+
				"note_read returned for the note; a stale one is rejected."),
			(*call).createNotes, noteswire.EditNote),
		bind(createReadSpec("note_heading_list", "Extract Note Headings",
			"Extract the outline and headings from a note in the vault."),
			(*call).createNotes, noteswire.ListHeadings),
		bind(createReadSpec("note_search", "Search Notes",
			"Search the notes of the vault by title, path and text. It does not search books, "+
				"PDFs, scans or recordings: library_search finds the text of those.",
			noteLinkSentence, resultLinkSentence, noFileLinkSentence, searchScopeSentence, userWordsSentence),
			(*call).createFinder, noteswire.SearchNotes),
		bind(createReadSpec("note_list", "List Notes",
			"List the paths and titles of the notes in the vault or in one folder, ordered by path. The result is paged with limit and offset and gives the total count.",
			noteListSentence),
			(*call).createFinder, noteswire.ListNotes),
		bind(createReadSpec("note_title_list", "Get Note Titles",
			"Get the titles and identifiers of up to 50 notes by their paths. Paths that name no note are returned in missingPaths.",
			noteTitleListSentence),
			(*call).createFinder, noteswire.ListTitles),
		bind(createReadSpec("note_resolve", "Resolve Note Name",
			"Get the paths of every note with the given file name, which is what a wikilink names. More than one path means the name is ambiguous.",
			noteResolveSentence),
			(*call).createFinder, noteswire.ResolveName),
	}
}

func createLinkEditTools() []registration {
	return []registration{
		bind(createWriteSpec("link_add", "Add Links",
			"Write up to 50 links into the frontmatter links of notes: the connections of a note, kept apart from its prose. "+
				"A link the user asks for in the text of a note is a wikilink such as [[Tidal pools]], written into the prose with note_write. "+
				"Each link needs the fingerprint "+
				"note_read returned for its note; the links for one note are written together and need the same "+
				"fingerprint. With a stale fingerprint, no link of that note is written and the note is unchanged.",
			linkEditSentence),
			(*call).createLinks, linkswire.AddLinks),
		bind(createWriteSpec("link_update", "Update Link",
			"Change the role, type, label or note of the links a note has to a target, keeping the "+
				"target. Fields left out are kept. Needs the fingerprint note_read returned "+
				"for the note; a stale one is rejected.",
			linkEditSentence),
			(*call).createLinks, linkswire.UpdateLinks),
		bind(createWriteSpec("link_remove", "Remove Links",
			"Remove the links a note has to a target from its frontmatter, or only the link of one "+
				"role. The note at the other end is unchanged. Needs the fingerprint note_read returned for the note, "+
				"and a stale one is rejected.",
			linkEditSentence),
			(*call).createLinks, linkswire.RemoveLinks),
	}
}
