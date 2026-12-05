// Package selector reads and writes the selector of a text segment, which the host keeps as JSON.
package selector

import (
	"encoding/json"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/numbered"
)

type record struct {
	T     []float64    `json:"t,omitempty"`
	Page  int          `json:"page,omitempty"`
	CFI   string       `json:"cfi,omitempty"`
	Boxes [][4]float32 `json:"boxes,omitempty"`
}

// Codec is the JSON form of the selector.
type Codec struct{}

// Read returns the keys of the selector; an empty selector has none.
func (Codec) Read(raw domain.Selector) (numbered.Selector, error) {
	var out record
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			return numbered.Selector{}, err
		}
	}
	return numbered.Selector{T: out.T, Page: out.Page, CFI: out.CFI, Boxes: out.Boxes}, nil
}

// Write returns the selector that holds the keys.
func (Codec) Write(selector numbered.Selector) (domain.Selector, error) {
	raw, err := json.Marshal(record{T: selector.T, Page: selector.Page, CFI: selector.CFI, Boxes: selector.Boxes})
	if err != nil {
		return "", err
	}
	return domain.Selector(raw), nil
}
