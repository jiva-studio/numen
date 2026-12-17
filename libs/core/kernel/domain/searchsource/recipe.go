package searchsource

import "errors"

// ErrCurrentRecipe is a deletion of the vectors that search answers by now.
var ErrCurrentRecipe = errors.New("the vectors of the current recipe cannot be deleted")

// RecipeUsage is one recipe the index keeps vectors of: the name and the width of the source that made
// them, the bytes they take, and whether search answers by them now. A recipe whose vectors were made
// before the index recorded names has an empty name.
type RecipeUsage struct {
	Recipe    string
	Name      string
	Width     int
	Bytes     int64
	IsCurrent bool
}
