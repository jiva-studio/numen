// Package tagfile is the tags of each note that has any, by the number the index keeps the note under.
package tagfile

// Note is the tags of one note and where it is now.
type Note struct {
	Path string
	Tags []string
}
