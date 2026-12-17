// Package vectorrecipe lists the recipes the index keeps vectors of and deletes the vectors of one.
//
// The core keeps the vectors of every recipe it was fitted to, so that switching back to a search source
// finds them, and cannot know whether a recipe will be used again: a person deletes the ones they do not
// need.
package vectorrecipe
