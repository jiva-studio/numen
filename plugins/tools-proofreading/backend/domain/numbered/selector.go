package numbered

import "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

// Selector is the keys of a segment's selector that proofreading carries from the text it
// reads to the text it writes (W3C Web Annotation selector): T is [start, end] in seconds from the
// start of a recording, Page counts from 1, CFI is an EPUB Canonical Fragment Identifier, and Boxes
// are rectangles on the page in fractions of it.
type Selector struct {
	T     []float64
	Page  int
	CFI   string
	Boxes [][4]float32
}

// SelectorCodec turns the selector of a segment into its keys and back.
type SelectorCodec interface {
	Read(raw domain.Selector) (Selector, error)
	Write(selector Selector) (domain.Selector, error)
}
