// Package embedding is the model Numen Compute makes vectors with, as the search source describes it, and how a
// text is handed to it.
package embedding

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

const (
	// QueryPrefix starts a search query, as the e5 models expect.
	QueryPrefix = "query: "
	// PassagePrefix starts the text of a chunk, as the e5 models expect.
	PassagePrefix = "passage: "
	// MaxTextBytes is the most bytes of one text sent to the server; a longer one is cut at a character.
	MaxTextBytes = 8 << 10
	// MaxBatch is the most texts of one call of the server.
	MaxBatch = 32
)

// ErrModelChanged means the server made vectors with another model than the one the recipe names.
var ErrModelChanged = errors.New("the Compute server embeds with another model than this version of Numen")

// Model is what decides what a vector of the source is. FloorHint is the similarity a chunk starts out having to
// reach.
type Model struct {
	From       string
	Name       string
	Dimensions int
	MaxTokens  int
	Pooling    string
	Handling   string
	FloorHint  float64
}

// GetComputeModel returns the model of the Compute server. Its floor hint is the one measured for
// multilingual-e5-small, whose similarities the larger model of the family shares.
func GetComputeModel() Model {
	return Model{
		From: "compute", Name: "intfloat/multilingual-e5-large", Dimensions: 1024, MaxTokens: 512, Pooling: "mean",
		Handling: "e5-prefixes", FloorHint: 0.81,
	}
}

// GetRecipe returns everything about the model that decides what a vector is, as one value.
func (m Model) GetRecipe() string {
	return fmt.Sprintf("%s|%s|%d|%d|%s|%s", m.From, m.Name, m.Dimensions, m.MaxTokens, m.Pooling, m.Handling)
}

// CheckVectors returns ErrModelChanged when model is not the one of m, and an error when vectors is not one
// vector of the width of m for each of count texts.
func (m Model) CheckVectors(model string, vectors [][]float32, count int) error {
	if model != m.Name {
		return fmt.Errorf("%w: %q", ErrModelChanged, model)
	}
	if len(vectors) != count {
		return fmt.Errorf("the Compute server answered %d vectors for %d texts", len(vectors), count)
	}
	for i, vector := range vectors {
		if len(vector) != m.Dimensions {
			return fmt.Errorf("vector %d has %d values, not %d", i, len(vector), m.Dimensions)
		}
	}
	return nil
}

// Purpose is what the texts of a call are for.
type Purpose int

const (
	// PurposePassage is the text of a chunk to index.
	PurposePassage Purpose = iota + 1
	// PurposeQuery is a search query.
	PurposeQuery
)

// Batch is one call of the server: the texts as they are sent, with their prefix.
type Batch struct {
	RequestID string
	Purpose   Purpose
	Texts     []string
}

// Vectors is the answer to a batch: the model that made them and one vector for each text.
type Vectors struct {
	Model   string
	Vectors [][]float32
}

// PrepareTexts returns the texts with the prefix of the purpose, each cut to MaxTextBytes at a character.
func PrepareTexts(purpose Purpose, texts []string) []string {
	prefix := PassagePrefix
	if purpose == PurposeQuery {
		prefix = QueryPrefix
	}
	prepared := make([]string, len(texts))
	for i, text := range texts {
		prepared[i] = cutText(prefix+text, MaxTextBytes)
	}
	return prepared
}

func cutText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}
