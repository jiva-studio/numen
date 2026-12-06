// Package operationresult names the stored results of connection operations, so that a run that asks the
// same of the same service again reuses the answer.
package operationresult

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"maps"
	"math"
	"slices"
)

// RerankRecipe is what makes two rerank scores of one text comparable: the operation, the connection by its
// type and address, the version of the plugin that provides the type, the options of the row and the cut of
// a text.
type RerankRecipe struct {
	Operation        string
	Fingerprint      string
	ProviderVersion  string
	Options          map[string]string
	MaxRerankedBytes int
}

// GetRerankRecipeHash returns the hex SHA-256 of the operation and the recipe, each text with its length
// in front, the options sorted by key.
func GetRerankRecipeHash(r RerankRecipe) string {
	var layout hashLayout
	layout.addText(r.Operation)
	layout.addText(r.Fingerprint)
	layout.addText(r.ProviderVersion)
	layout.addNumber(uint64(len(r.Options)))
	for _, key := range slices.Sorted(maps.Keys(r.Options)) {
		layout.addText(key)
		layout.addText(r.Options[key])
	}
	layout.addSize(r.MaxRerankedBytes)
	return layout.getHash()
}

// GetRerankInputHash returns the hex SHA-256 of the query, the instruction and the text sent, each with its
// length in front.
func GetRerankInputHash(query, instruction, text string) string {
	var layout hashLayout
	layout.addText(query)
	layout.addText(instruction)
	layout.addText(text)
	return layout.getHash()
}

// hashLayout is the bytes a hash is taken of: every text follows its length, so two different lists of
// texts never share a layout.
type hashLayout struct {
	bytes []byte
}

func (l *hashLayout) addNumber(value uint64) {
	l.bytes = binary.BigEndian.AppendUint64(l.bytes, value)
}

func (l *hashLayout) addSize(size int) {
	if size < 0 {
		l.addNumber(0)
		return
	}
	l.addNumber(uint64(size))
}

func (l *hashLayout) addText(text string) {
	l.addNumber(uint64(len(text)))
	l.bytes = append(l.bytes, text...)
}

func (l *hashLayout) getHash() string {
	sum := sha256.Sum256(l.bytes)
	return hex.EncodeToString(sum[:])
}

// ErrInvalidScore is a stored output that is not a score.
var ErrInvalidScore = errors.New("the stored output is not a score")

// EncodeScore returns the stored output of a rerank score: IEEE 754 binary64, big-endian.
func EncodeScore(score float64) []byte {
	return binary.BigEndian.AppendUint64(nil, math.Float64bits(score))
}

// DecodeScore reads a score EncodeScore wrote.
func DecodeScore(output []byte) (float64, error) {
	if len(output) != 8 {
		return 0, ErrInvalidScore
	}
	score := math.Float64frombits(binary.BigEndian.Uint64(output))
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return 0, ErrInvalidScore
	}
	return score, nil
}
