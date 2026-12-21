// Package chatmodel is the chat models of Numen Compute: the one a row that names none is answered with, and the
// order they are offered in.
package chatmodel

import "slices"

// DefaultID is the model a row that names no model is answered with, and the first one offered: the free chat model
// of the Compute server, which an account without a plan may use too.
const DefaultID = "google/gemini-3.1-flash-lite"

// Model is a chat model the Compute server offers: its id, the name a person reads and whether an account without a
// plan may use it.
type Model struct {
	ID     string
	Title  string
	IsFree bool
}

// GetID returns the model the row names, or DefaultID where it names none.
func GetID(chosen string) string {
	if chosen == "" {
		return DefaultID
	}
	return chosen
}

// SortModels returns the models with DefaultID first, then the other free ones, then the rest, each in its order: the
// first model offered is one every account may use.
func SortModels(models []Model) []Model {
	ordered := slices.Clone(models)
	slices.SortStableFunc(ordered, func(a, b Model) int { return getRank(a) - getRank(b) })
	return ordered
}

func getRank(model Model) int {
	switch {
	case model.ID == DefaultID:
		return 0
	case model.IsFree:
		return 1
	}
	return 2
}
