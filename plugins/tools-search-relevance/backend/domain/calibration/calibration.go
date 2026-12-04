// Package calibration holds what a measurement of a vault found and how it ended.
package calibration

import "time"

// Outcome is how a calibration ended when it did not fail.
type Outcome int

const (
	// Calibrated: the floor was measured.
	Calibrated Outcome = iota + 1
	// TooFew: the vault holds too few embedded notes to measure, and nothing was measured.
	TooFew
)

// Calibration is what one measurement of a vault under one recipe found.
type Calibration struct {
	Floor          float64
	Median         float64
	Spread         float64
	Histogram      []int
	QueryCount     int
	ChunkCount     int
	CalibratedTime time.Time
}
