// Package resample converts a sound that comes in parts to another sampling rate.
package resample

import "math"

// sincWidth is how many of its own zeroes the windowed sinc reaches on each side.
const sincWidth = 16

// Stream converts one sound. Each output sample is the value of the input at its moment, limited to the band of the
// lower of the two rates. The output sample n is at the input sample n*step/phases, and input starts at the input
// sample first.
type Stream struct {
	phases, step int
	weights      [][]float32
	reach        int
	input        []float32
	first, next  int
	added        int
}

// NewStream returns the conversion from one rate to the other. Both are above zero.
func NewStream(from, to int) *Stream {
	common := getCommonDivisor(from, to)
	s := &Stream{phases: to / common, step: from / common, weights: nil, reach: 0, input: nil, first: 0, next: 0, added: 0}
	if from == to {
		return s
	}
	cutoff := math.Min(float64(to)/float64(from), 1)
	s.reach = int(math.Ceil(sincWidth / cutoff))
	s.first, s.input = -s.reach, make([]float32, s.reach)
	s.weights = make([][]float32, s.phases)
	for phase := range s.weights {
		s.weights[phase] = createWeights(float64(phase)/float64(s.phases), cutoff, s.reach)
	}
	return s
}

// Write adds input and returns the output samples it completes. The returned slice is the caller's.
func (s *Stream) Write(sound []float32) []float32 {
	if s.weights == nil {
		return append([]float32(nil), sound...)
	}
	s.added += len(sound)
	s.input = append(s.input, sound...)
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="the window needs at least sixteen future input samples so conversion stops before the unpadded output count"
	return s.convert(s.added*s.phases/s.step + 1)
}

// Finish returns the last output samples.
func (s *Stream) Finish() []float32 {
	if s.weights == nil {
		return nil
	}
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="the integer part of the last output position is at most added minus one so reach zeros cover the full window"
	s.input = append(s.input, make([]float32, s.reach+1)...)
	return s.convert(s.added * s.phases / s.step)
}

func (s *Stream) convert(end int) []float32 {
	var out []float32
	for ; s.next < end; s.next++ {
		moment := s.next * s.step
		start := moment/s.phases - s.reach - s.first
		weights := s.weights[moment%s.phases]
		if start+len(weights) > len(s.input) {
			break
		}
		var sum float32
		for i, value := range s.input[start : start+len(weights)] {
			sum += value * weights[i]
		}
		out = append(out, sum)
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="at zero the append copies the slice onto itself and first advances by zero"
	if unread := min(s.next*s.step/s.phases-s.reach-s.first, len(s.input)); unread > 0 {
		s.input = append(s.input[:0], s.input[unread:]...)
		s.first += unread
	}
	return out
}

func createWeights(offset, cutoff float64, reach int) []float32 {
	values := make([]float64, 2*reach+1)
	var total float64
	for i := range values {
		distance := float64(i-reach) - offset
		values[i] = getSinc(cutoff*distance) * getBlackmanWindow(distance/float64(reach))
		total += values[i]
	}
	weights := make([]float32, len(values))
	for i, value := range values {
		weights[i] = float32(value / total)
	}
	return weights
}

func getSinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

func getBlackmanWindow(t float64) float64 {
	if t < -1 || t > 1 {
		return 0
	}
	return 0.42 + 0.5*math.Cos(math.Pi*t) + 0.08*math.Cos(2*math.Pi*t)
}

func getCommonDivisor(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
