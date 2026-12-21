// Package chatmodel is the chat models of Numen Compute: the one a row that names none is answered with, and the
// order they are offered in.
package chatmodel

import "slices"

// DefaultID is the model a row that names no model is answered with, and the first one offered.
const DefaultID = "google/gemini-3.8-flash"

// Model is a chat model the Compute server offers: its id and the name a person reads.
type Model struct {
	ID    string
	Title string
}

// List is the chat models offered. IsBundled marks the list of ListBundled, which misses the models of the server.
type List struct {
	Models    []Model
	IsBundled bool
}

// ListBundled returns the models offered before the person chose Numen Compute, when the server is not asked: the
// default model alone, named by its id.
func ListBundled() []Model {
	return []Model{{ID: DefaultID, Title: DefaultID}}
}

// GetID returns the model the row names, or DefaultID where it names none.
func GetID(chosen string) string {
	if chosen == "" {
		return DefaultID
	}
	return chosen
}

// PutDefaultFirst returns the models with DefaultID first and the others in their order.
func PutDefaultFirst(models []Model) []Model {
	ordered := slices.Clone(models)
	index := slices.IndexFunc(ordered, func(one Model) bool { return one.ID == DefaultID })
	if index <= 0 {
		return ordered
	}
	first := ordered[index]
	return append([]Model{first}, slices.Delete(ordered, index, index+1)...)
}
