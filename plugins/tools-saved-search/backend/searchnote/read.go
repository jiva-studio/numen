// Package searchnote reads and writes saved search notes: notes of type search whose body holds the query
// in a fenced block numen-query.
package searchnote

import (
	"errors"
	"path"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
)

// NoteType is the frontmatter type that makes a note a saved search.
const NoteType domain.NoteType = "search"

const (
	problemNoBlock     = "problem.noBlock"
	problemSecondBlock = "problem.secondBlock"
	problemEmptyBlock  = "problem.emptyBlock"
	problemNotASearch  = "problem.notASearch"
	problemFrontmatter = "problem.invalidFrontmatter"
	firstColumn        = 1
	firstLine          = 1
)

// ErrNotASearch is what a note gets that is not of type search.
var ErrNotASearch = errors.New("not a saved search")

// Definition is what a saved search note asks for: the frontmatter id, empty when the note has none; the
// frontmatter title, else the file name without .md; the text inside the numen-query block without the
// fences, as written.
type Definition struct {
	ID    string
	Title string
	Query string
}

// Problem is a reason the note cannot run. Line and Column count from 1 over the query; a problem of the
// note outside its query is at line 1, column 1. Message is a key of the locale files of the plugin with the values
// of Params.
type Problem struct {
	Line, Column int
	Message      string
	Params       map[string]string
}

// Read reads a saved search from the bytes of its note.
func Read(stat domain.FileStat, raw []byte) (Definition, []Problem) {
	note := markdown.Parse(stat, raw)
	definition := Definition{ID: note.ID, Title: getTitle(note, stat.Path), Query: ""}
	if note.Type != NoteType {
		return definition, []Problem{newProblem(problemNotASearch, map[string]string{"type": string(note.Type)})}
	}
	doc, err := markdown.Open(raw)
	// gomutants:disable-next-line BRANCH_IF reason="a parsed search type requires a valid YAML mapping with unique keys"
	if err != nil {
		return definition, []Problem{newProblem(problemFrontmatter, nil)}
	}
	blocks := findQueryBlocks(doc.Body())
	switch {
	case len(blocks) == 0:
		return definition, []Problem{newProblem(problemNoBlock, nil)}
	case len(blocks) > 1:
		return definition, []Problem{newProblem(problemSecondBlock, nil)}
	}
	definition.Query = blocks[0].getText()
	if strings.TrimSpace(definition.Query) == "" {
		return definition, []Problem{newProblem(problemEmptyBlock, nil)}
	}
	return definition, nil
}

// IsSearch reports whether the note is of type search.
func IsSearch(stat domain.FileStat, raw []byte) bool {
	return markdown.Parse(stat, raw).Type == NoteType
}

func newProblem(message string, params map[string]string) Problem {
	return Problem{Line: firstLine, Column: firstColumn, Message: message, Params: params}
}

func getTitle(note domain.Note, notePath string) string {
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="a failed string assertion gives an empty title"
	if title, isText := note.Frontmatter["title"].(string); isText && strings.TrimSpace(title) != "" {
		return title
	}
	base := path.Base(notePath)
	return strings.TrimSuffix(base, path.Ext(base))
}
