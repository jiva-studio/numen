package vaulttest

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// Note is the text of a note and what the index of the stub returns for it. The stub parses no text: a link in the
// text that is not in Links or in the Names of its target does not exist for it. Names are the link targets that resolve
// to the note, as a card writes them between its brackets.
type Note struct {
	Text     string
	Type     domain.NoteType
	Title    string
	Names    []string
	Links    []domain.ResolvedLink
	Problems []string
}

// Notes are the notes of a vault by their paths.
type Notes map[string]Note

// NewCardModel returns a card model. Links reach it by its title and by the other names.
func NewCardModel(title, text string, names ...string) Note {
	return Note{
		Text: text, Type: format.TypeCardModel, Title: title, Names: append([]string{title}, names...), Links: nil, Problems: nil,
	}
}

func NewDeck(text string, resolved ...domain.ResolvedLink) Note {
	return Note{Text: text, Type: format.TypeDeck, Title: "", Names: nil, Links: resolved, Problems: nil}
}

func NewPreset(title, text string) Note {
	return Note{Text: text, Type: format.TypePreset, Title: title, Names: nil, Links: nil, Problems: nil}
}

// NewPage returns a note of no type of the plugin.
func NewPage(title, text string, resolved ...domain.ResolvedLink) Note {
	return Note{Text: text, Type: domain.TypeNote, Title: title, Names: []string{title}, Links: resolved, Problems: nil}
}

// NewPresetLink returns the link of a deck to its preset: the target as the deck writes it, and the path it resolves to,
// which is empty for a link to no note.
func NewPresetLink(target, path string) domain.ResolvedLink {
	one := NewLink(target, path)
	one.Role, one.Type = domain.RoleRef, review.PresetLinkType
	return one
}

// NewLink returns a link in the text of a note: the target as the note writes it, and the path it resolves to, which is
// empty for a link to no note.
func NewLink(target, path string) domain.ResolvedLink {
	return domain.ResolvedLink{
		Link: domain.Link{
			Target: domain.ParseAddress(target), Role: "", Type: "", Note: "", Label: "", Marker: domain.MarkerNone,
		},
		From: "", To: path, ToVault: "", IsAmbiguous: false,
	}
}
