package api

type NoteReadInput struct {
	Path string `json:"path" jsonschema:"relative path to the note file (e.g. Notes/Topic.md)"`
}

type NoteReadOutput struct {
	Path        string         `json:"path" jsonschema:"path of the note"`
	Title       string         `json:"title" jsonschema:"title of the note"`
	Text        string         `json:"text" jsonschema:"the prose of the note below its frontmatter; note_write writes it back"`
	Fingerprint string         `json:"fingerprint" jsonschema:"concurrency fingerprint for atomic writes"`
	Frontmatter map[string]any `json:"frontmatter,omitempty" jsonschema:"the frontmatter of the note as data, if present; note_write does not change it, and the link tools change its links"`
}

type RelatedNoteInput struct {
	From  string `json:"from" jsonschema:"exact relative path of the existing note"`
	Role  string `json:"role" jsonschema:"role of the new note relative to from,enum=parent,enum=child,enum=jump"`
	Title string `json:"title" jsonschema:"title of the new note; empty creates an untitled note"`
}

type RelatedNoteOutput struct {
	Path string `json:"path" jsonschema:"relative path of the created note"`
}

type NoteWriteInput struct {
	Path        string  `json:"path" jsonschema:"relative path to the note file"`
	Text        *string `json:"text,omitempty" jsonschema:"the prose of the note below its frontmatter, without a frontmatter block"`
	Fingerprint string  `json:"fingerprint,omitempty" jsonschema:"optional baseline fingerprint from note_read for optimistic concurrency"`
}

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
