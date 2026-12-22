package service

import (
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/fileswire"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/linkswire"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/noteswire"
)

func createNoteTools() []registration {
	return []registration{
		bind(createReadSpec("note_read", "Read Note",
			"Read the prose, title and frontmatter of a note in the vault. The prose is the text below the frontmatter; the frontmatter is given as data."),
			(*call).createNotes, noteswire.ReadNote),
		bind(createWriteSpec("note_create_related", "Create Related Note",
			"Create a note with a parent, child or jump connection to an existing note in one operation. "+
				"Use the given or focused note path directly. The result gives the created path and confirms the connection."),
			(*call).getRelatedNotes, noteswire.CreateRelatedNote),
		bind(createWriteSpec("note_write", "Write Note",
			"Replace the prose of a note below its frontmatter, or create the note. The frontmatter is kept as it is; "+
				"a text that begins with a frontmatter block is rejected. If fingerprint is provided, verifies optimistic concurrency."),
			(*call).createNotes, noteswire.WriteNote),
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

func createFileTools() []registration {
	return []registration{
		bind(createReadSpec("file_read", "Read File",
			"Read the content or a byte range of a text file of the vault, as text. A file that is "+
				"not text — a PDF, a book, a recording — returns an error; library_read reads its text. A note returns an error; note_read reads it.",
			fileReadSentence),
			(*call).createFiles, fileswire.ReadFile),
		bind(createWriteSpec("file_create", "Create File",
			"Create a new raw file in the vault with the specified content. A note is not a raw file: note_write creates notes."),
			(*call).createFiles, fileswire.CreateFile),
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
