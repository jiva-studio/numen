// Package searchsource holds what the core knows of a search source: the recipe and the width of the
// vectors it keeps in the index, the size of the chunks it reads, and what it is handed and answers.
package searchsource

import (
	"fmt"
	"strconv"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Description is what a search source tells the core about the data it keeps. SourceRecipe is opaque to the
// core: two vectors made under different recipes cannot be compared. ChunkTokens and MinTextLength are not
// part of the identity: a vector made for a text is the same whatever the chunk size, and the shortest text
// handed decides only which chunks are handed. Concurrency is how many calls of indexing the source answers at
// once, and zero or one for a source that answers them one at a time.
type Description struct {
	Name          string
	SourceRecipe  string
	Width         int
	ChunkTokens   int
	MinTextLength int
	Concurrency   int
}

// IsDescribed reports whether the source described itself. A source that could not, as while its settings
// name no connection, has the zero description: it keeps no vectors, so it indexes and answers nothing.
func (d Description) IsDescribed() bool {
	return d.Width > 0
}

// String is the name and the width as one value, for a column that holds it.
func (d Description) String() string {
	return d.Name + "@" + strconv.Itoa(d.Width)
}

// Recipe is the key every vector of the source is kept under, and every floor of a vault: the recipe of
// the source and the way the index stores a vector. A changed scale gives every stored byte a new meaning.
func (d Description) Recipe() string {
	return fmt.Sprintf("%s|%s@%g", d.SourceRecipe, vector.QuantizedInt8, vector.Int8Scale)
}

// Place is where the vectors of a source are kept: the vault and the recipe they were made under.
type Place struct {
	VaultID domain.VaultID
	Recipe  string
}

// Text is one text the core hands a source to index: the chunk it was cut as, the path of its source and the
// text version it was cut from, empty for a note.
type Text struct {
	ChunkID   domain.ChunkID
	Path      string
	VersionID string
	Text      string
}

// Query is what a search asks a source. A Floor of zero applies the floor of the vault.
type Query struct {
	Text          string
	Kinds         []domain.SourceKind
	PathPrefix    string
	PluginPrefix  string
	ExcludePrefix string
	Limit         int
	Floor         float64
}

// Match is a chunk that answers a query and how well, the higher the better.
type Match struct {
	ChunkID domain.ChunkID
	Score   float64
}

// SilentError is a read of the description of a source that its plugin did not answer in time.
type SilentError struct {
	PluginID string
}

func (e *SilentError) Error() string {
	return "the search source " + e.PluginID + " did not answer"
}

// PauseError is a refusal of a source to index until a time, as when a limit of the source is used up. The
// source is not asked to index again before Until.
type PauseError struct {
	Until time.Time
}

func (e *PauseError) Error() string {
	return "the search source indexes again from " + e.Until.Format(time.RFC3339)
}
