// Package embedding is the model Numen Compute makes vectors with, as a connection of Numen Compute describes it.
package embedding

import (
	"errors"
	"fmt"
)

// ErrModelChanged means the server made vectors with another model than the one this version of Numen names.
var ErrModelChanged = errors.New("the Compute server embeds with another model than this version of Numen")

// Model is the embedding model of the Compute server and how a text is handed to it: the e5 models expect a query
// to start with QueryPrefix and the text of a document with DocumentPrefix.
type Model struct {
	Name           string
	Dimensions     int
	MaxTokens      int
	Pooling        string
	QueryPrefix    string
	DocumentPrefix string
}

// GetComputeModel returns the e5 model the Compute server is set to use: a change on the server needs a new
// version of Numen.
func GetComputeModel() Model {
	return Model{
		Name: "intfloat/multilingual-e5-large", Dimensions: 1024, MaxTokens: 512, Pooling: "mean",
		QueryPrefix: "query: ", DocumentPrefix: "passage: ",
	}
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

// Batch is one call of the server: the model asked for and the texts as they are sent.
type Batch struct {
	Model string
	Texts []string
}

// Vectors is the answer to a batch: the model that made them and one vector for each text.
type Vectors struct {
	Model   string
	Vectors [][]float32
}
