// Package progressjson is the JSON of the record of a recognition that has not ended and of the
// selector that locates a segment of the recognized text on its page.
package progressjson

import (
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
)

type record struct {
	Path      string   `json:"path"`
	InputHash string   `json:"inputHash"`
	Recipe    string   `json:"recipe"`
	PageCount int      `json:"pageCount"`
	Pages     [][]part `json:"pages"`
	Failure   string   `json:"failure,omitempty"`
}

type part struct {
	Text           string          `json:"text"`
	Rects          [][4]float32    `json:"rects,omitempty"`
	Section        string          `json:"section,omitempty"`
	LineConfidence *lineConfidence `json:"lineConfidence,omitempty"`
}

type lineConfidence struct {
	Length int     `json:"length"`
	Score  float32 `json:"score"`
}

// pageSelector locates a segment on a page of the recognized file (W3C Web Annotation selector).
// Page counts from 1 (RFC 8118); Boxes are rectangles on the page, each [minX, minY, maxX, maxY]
// in fractions of the page.
type pageSelector struct {
	Page  int          `json:"page,omitempty"`
	Boxes [][4]float32 `json:"boxes,omitempty"`
}

// Codec reads and writes the record file and the page selector.
type Codec struct{}

// ParseRecord reads a record from the bytes EncodeRecord wrote.
func (Codec) ParseRecord(raw []byte) (*progress.Record, error) {
	var stored record
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, err
	}
	rec := &progress.Record{
		Path: stored.Path, InputHash: stored.InputHash, Recipe: stored.Recipe, PageCount: stored.PageCount,
		Pages: make([][]progress.Part, len(stored.Pages)), Failure: stored.Failure,
	}
	if stored.Pages == nil {
		rec.Pages = nil
	}
	for i, page := range stored.Pages {
		rec.Pages[i] = fromParts(page)
	}
	return rec, nil
}

func fromParts(page []part) []progress.Part {
	if page == nil {
		return nil
	}
	out := make([]progress.Part, len(page))
	for i, one := range page {
		out[i] = progress.Part{
			Text: one.Text, Rects: one.Rects, Section: one.Section,
			LineConfidence: (*domain.LineConfidence)(one.LineConfidence),
		}
	}
	return out
}

// EncodeRecord returns the bytes ParseRecord reads.
func (Codec) EncodeRecord(rec *progress.Record) ([]byte, error) {
	stored := record{
		Path: rec.Path, InputHash: rec.InputHash, Recipe: rec.Recipe, PageCount: rec.PageCount,
		Pages: make([][]part, len(rec.Pages)), Failure: rec.Failure,
	}
	if rec.Pages == nil {
		stored.Pages = nil
	}
	for i, page := range rec.Pages {
		stored.Pages[i] = toParts(page)
	}
	return json.Marshal(stored)
}

func toParts(page []progress.Part) []part {
	if page == nil {
		return nil
	}
	out := make([]part, len(page))
	for i, one := range page {
		out[i] = part{
			Text: one.Text, Rects: one.Rects, Section: one.Section,
			LineConfidence: (*lineConfidence)(one.LineConfidence),
		}
	}
	return out
}

// EncodeSelector returns the selector of the rectangles of the page at index, counted from zero.
func (Codec) EncodeSelector(index int, boxes [][4]float32) (domain.Selector, error) {
	raw, err := json.Marshal(pageSelector{Page: index + 1, Boxes: boxes})
	if err != nil {
		return "", fmt.Errorf("encode page selector: %w", err)
	}
	return domain.Selector(raw), nil
}
