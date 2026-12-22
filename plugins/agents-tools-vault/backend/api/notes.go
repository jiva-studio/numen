package api

type NoteReadInput struct {
	Path   string `json:"path" jsonschema:"relative path to the note file (e.g. Notes/Topic.md)"`
	Offset int    `json:"offset,omitempty" jsonschema:"byte offset in the prose to read from; the nextOffset of the previous part continues the note; 0 when left out"`
	Length int    `json:"length,omitempty" jsonschema:"how many bytes of the prose to read, at most 16000; 16000 when left out"`
}

type NoteReadOutput struct {
	Path        string `json:"path" jsonschema:"path of the note"`
	Title       string `json:"title" jsonschema:"title of the note"`
	Text        string `json:"text" jsonschema:"the part of the prose of the note below its frontmatter that was read"`
	Offset      int    `json:"offset" jsonschema:"byte offset of the text in the prose"`
	Total       int    `json:"total" jsonschema:"length of the whole prose in bytes"`
	NextOffset  int    `json:"nextOffset,omitempty" jsonschema:"the offset of the next part; absent after the last part"`
	Fingerprint string `json:"fingerprint" jsonschema:"concurrency fingerprint of the note for its next write"`
}

type NoteCreateInput struct {
	Title   string `json:"title" jsonschema:"title of the new note; it names the file"`
	Folder  string `json:"folder,omitempty" jsonschema:"folder of the new note relative to the vault folder, \"/\" for the vault root; the folder of the related note, or the vault root without one, when left out"`
	Text    string `json:"text,omitempty" jsonschema:"the prose of the new note, without a frontmatter block"`
	Related string `json:"related,omitempty" jsonschema:"path of an existing note the new note is connected to"`
	Role    string `json:"role,omitempty" jsonschema:"role of the new note relative to the related note: parent, child or jump; required with related"`
}

type NoteWriteInput struct {
	Path        string  `json:"path" jsonschema:"relative path to the note file"`
	Text        *string `json:"text,omitempty" jsonschema:"the prose of the note below its frontmatter, without a frontmatter block"`
	Fingerprint string  `json:"fingerprint,omitempty" jsonschema:"optional baseline fingerprint from note_read for optimistic concurrency"`
}

type NoteEditInput struct {
	Path        string `json:"path" jsonschema:"relative path to the note file"`
	OldText     string `json:"oldText" jsonschema:"the text to replace; it must occur exactly once in the prose"`
	NewText     string `json:"newText" jsonschema:"the text to put in its place; empty removes oldText"`
	Fingerprint string `json:"fingerprint" jsonschema:"the fingerprint note_read returned for the note"`
}

// NoteWriteOutput is the output of the note_write, note_edit and note_create tools.
type NoteWriteOutput struct {
	Path        string `json:"path" jsonschema:"path written"`
	Fingerprint string `json:"fingerprint" jsonschema:"new concurrency fingerprint after write"`
	Bytes       int    `json:"bytes" jsonschema:"number of bytes written"`
}

// HeadingItem is a heading of a note.
type HeadingItem struct {
	Level int    `json:"level" jsonschema:"heading level (1 to 6)"`
	Text  string `json:"text" jsonschema:"heading text"`
	Line  int    `json:"line" jsonschema:"line of the heading in the body, counted from 1 at the first line of the body"`
	Start int    `json:"start" jsonschema:"byte offset of the heading in the body"`
}

type NoteHeadingListInput struct {
	Path string `json:"path" jsonschema:"relative path to the note file"`
}

type NoteHeadingListOutput struct {
	Path     string        `json:"path"`
	Headings []HeadingItem `json:"headings"`
}
