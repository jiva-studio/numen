// Package selector holds the selectors that locate a segment of a text version.
package selector

// Time locates a segment in a recording: T is [start, end] in seconds from the start of the
// recording (W3C Media Fragments).
type Time struct {
	T []float64
}
