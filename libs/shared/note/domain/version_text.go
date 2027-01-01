package domain

import (
	"sort"
	"unicode/utf8"
)

// Selector locates a segment in the file its text was made from, as JSON text
// (W3C Web Annotation selector). The core stores and returns it as is; the
// plugin SDK documents its keys.
type Selector string

// TextSegment is one segment of a version's text. Heading is the heading the
// segment opens, and empty for a segment inside one.
type TextSegment struct {
	Text           string
	Heading        string
	Selector       Selector
	LineConfidence *LineConfidence
}

// LineConfidence describes the recognized prefix of a segment in UTF-8 bytes.
// A nil confidence means the source gave no score.
type LineConfidence struct {
	Length int     `json:"length"`
	Score  float32 `json:"score"`
}

// IsValidFor reports whether the score covers a nonempty run of whole characters.
func (c *LineConfidence) IsValidFor(text string) bool {
	if c == nil {
		return true
	}
	return c.Score >= 0 && c.Score <= 1 && c.Length > 0 && c.Length <= len(text) &&
		(c.Length == len(text) || utf8.RuneStart(text[c.Length]))
}

func (c *LineConfidence) getRange(start, end int) *LineConfidence {
	if c == nil || start >= c.Length {
		return nil
	}
	return &LineConfidence{Length: min(end, c.Length) - start, Score: c.Score}
}

// VersionText is a version's text as one string, and the segments it was given
// in, each at the byte offset it begins at.
type VersionText struct {
	version  TextVersion
	Text     string
	segments []TextSegment
	offsets  []int
}

// NewVersionText joins the segments of a version's text in the order given.
func NewVersionText(version TextVersion, segments []TextSegment) VersionText {
	var b []byte
	offsets := make([]int, len(segments))
	for i, s := range segments {
		offsets[i] = len(b)
		b = append(b, s.Text...)
	}
	return VersionText{version: version, Text: string(b), segments: segments, offsets: offsets}
}

// Version returns the metadata of the text version.
func (t VersionText) Version() TextVersion { return t.version }

func (t VersionText) GetSegments() []TextSegment { return t.segments }

// GetHeadings is where each heading begins.
func (t VersionText) GetHeadings() []PartStart {
	var out []PartStart
	for i, s := range t.segments {
		if s.Heading != "" {
			out = append(out, PartStart{Title: s.Heading, Offset: t.offsets[i]})
		}
	}
	return out
}

// GetHeadingsAt is the headings that begin exactly at an offset, in the order
// their segments were given.
func (t VersionText) GetHeadingsAt(offset int) []string {
	var names []string
	for i, s := range t.segments {
		if t.offsets[i] == offset && s.Heading != "" {
			names = append(names, s.Heading)
		}
	}
	return names
}

// Locate is the heading an offset falls under, and empty where none precedes it.
func (t VersionText) Locate(offset int) string {
	for j := t.findSegment(offset); j >= 0; j-- {
		if t.segments[j].Heading != "" {
			return t.segments[j].Heading
		}
	}
	return ""
}

// GetSelector is the selector of the segment an offset falls in, and empty
// where the offset is before the first segment or the segment has none.
func (t VersionText) GetSelector(offset int) Selector {
	i := t.findSegment(offset)
	if i < 0 {
		return ""
	}
	return t.segments[i].Selector
}

func (t VersionText) findSegment(offset int) int {
	return sort.Search(len(t.offsets), func(i int) bool { return t.offsets[i] > offset }) - 1
}

// GetSegmentsIn returns the segments that cover the bytes [rangeStart, rangeEnd) of the text, each
// truncated to that range and keeping its heading and selector. A segment that has none of those
// bytes is left out.
func (t VersionText) GetSegmentsIn(rangeStart, rangeEnd int) []TextSegment {
	var out []TextSegment
	for i, s := range t.segments {
		start, end := max(t.offsets[i], rangeStart), min(t.offsets[i]+len(s.Text), rangeEnd)
		if start >= end {
			continue
		}
		from, to := start-t.offsets[i], end-t.offsets[i]
		s.Text = s.Text[from:to]
		s.LineConfidence = s.LineConfidence.getRange(from, to)
		out = append(out, s)
	}
	return out
}
