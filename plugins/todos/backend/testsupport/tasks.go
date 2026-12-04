// Package testsupport holds the helpers the tests of the todos plugin share.
package testsupport

import (
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/query"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/scan"
)

// Tasks is an index of the tasks with the scanner that fills it and the queries that read it.
type Tasks struct {
	*index.Index
	*index.Revision
	*scan.Scanner
	*query.Query
}

// NewTasks returns an empty index that reads its notes with todo.ParseNote.
func NewTasks(files ports.FileReader, notes ports.NoteLister, front ports.Frontmatter) Tasks {
	store := index.New()
	revision := index.NewRevision(nil)
	return Tasks{
		Index:    store,
		Revision: revision,
		Scanner:  scan.New(scan.Sources{Files: files, Notes: notes, Front: front, Parse: todo.ParseNote}, store, revision),
		Query:    query.New(store, revision),
	}
}
