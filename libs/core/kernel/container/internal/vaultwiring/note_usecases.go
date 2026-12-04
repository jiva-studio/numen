package vaultwiring

import "github.com/jiva-studio/numen/libs/core/kernel/usecase/note"

// NoteUseCases is everything that changes the notes of a vault, grouped; the container builds each
// use case on its own. The window and the agent tools use the same set, so both enforce the same
// rules and a dependency is configured once for both.
type NoteUseCases struct {
	Edit       NoteTextUseCases
	Properties NoteProperties
	Place      NotePlacementUseCases
	Connect    NoteRelationUseCases
}

// NoteTextUseCases reads and changes the text of a note.
type NoteTextUseCases struct {
	Read    note.Read
	Write   note.Write
	Create  note.Create
	Linking note.EditLinks
}

// NotePlacementUseCases moves, renames and removes notes.
type NotePlacementUseCases struct {
	Move       note.Move
	Rename     note.Rename
	Remove     note.Remove
	RemoveNote note.RemoveNote
	EmptyTrash note.EmptyTrash
}

// NoteRelationUseCases changes the relationships between notes.
type NoteRelationUseCases struct {
	SaveConnection       note.SaveConnection
	DeleteConnectionSide note.DeleteConnectionSide
	DeleteConnection     note.DeleteConnection
	Join                 note.Join
	CreateInRelation     note.CreateInRelation
}

// NoteProperties changes the frontmatter keys of notes.
type NoteProperties struct {
	Frontmatter note.WriteFrontmatter
}
