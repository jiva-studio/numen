// Package sound decodes WAV, FLAC, MP3 and M4A recordings part by part, as one channel.
package sound

import (
	"bytes"
	"errors"
	"io"
)

// ErrUnknownFormat is a file in no container this package reads.
var ErrUnknownFormat = errors.New("the recording is in no format this plugin reads: WAV, MP3, FLAC and M4A are")

// ErrDamaged is a file whose container cannot be read.
var ErrDamaged = errors.New("the recording cannot be read")

// maxRate is above the rates recordings are made at. The memory a second of sound takes grows with the rate.
const maxRate = 192_000

// decoder returns the next samples of a recording, and io.EOF after the last. The samples are valid until the next
// call.
type decoder interface {
	decode() ([]float32, error)
}

// Stream is an open recording. It keeps one block of samples in memory.
type Stream struct {
	decoder  decoder
	rate     int
	duration int
	block    []float32
}

// Open reads the header of the recording. raw is read until the stream is dropped.
func Open(raw []byte) (*Stream, error) {
	switch {
	case isWAV(raw):
		return openWAV(raw)
	case bytes.HasPrefix(raw, []byte("fLaC")):
		return openFLAC(raw)
	case isM4A(raw):
		return openM4A(raw)
	case isMP3(raw):
		return openMP3(raw)
	}
	return nil, ErrUnknownFormat
}

func newStream(decoder decoder, rate, duration int) (*Stream, error) {
	if rate <= 0 || rate > maxRate {
		return nil, ErrDamaged
	}
	return &Stream{decoder: decoder, rate: rate, duration: duration, block: nil}, nil
}

// GetRate returns the samples of a second.
func (s *Stream) GetRate() int { return s.rate }

// GetDuration returns the length the header gives, in milliseconds, or zero where it gives none.
func (s *Stream) GetDuration() int { return s.duration }

// Read fills out with the next samples and returns how many it wrote, with io.EOF after the last.
func (s *Stream) Read(out []float32) (int, error) {
	count := 0
	for count < len(out) {
		if err := s.fillBlock(); err != nil {
			if count > 0 && errors.Is(err, io.EOF) {
				return count, nil
			}
			return count, err
		}
		copied := copy(out[count:], s.block)
		s.block = s.block[copied:]
		count += copied
	}
	return count, nil
}

func (s *Stream) fillBlock() error {
	for len(s.block) == 0 {
		block, err := s.decoder.decode()
		if err != nil {
			return err
		}
		s.block = block
	}
	return nil
}

func getMillis(samples, rate int) int {
	if rate <= 0 {
		return 0
	}
	return int(int64(samples) * 1000 / int64(rate))
}

func readSignedSample(raw []byte) int64 {
	var value int64
	for i, one := range raw {
		value |= int64(one) << (8 * i)
	}
	if raw[len(raw)-1] >= 0x80 {
		value -= 1 << (8 * len(raw))
	}
	return value
}

func readInt16(raw []byte) float32 {
	return float32(readSignedSample(raw[:2])) / (1 << 15)
}

// MixInt16 returns the mean of the channels of the first moments of raw, interleaved samples of 16 bits.
func MixInt16(raw []byte, moments, channels int) []float32 {
	out := make([]float32, moments)
	mixInt16(out, raw, channels)
	return out
}

func mixInt16(out []float32, raw []byte, channels int) {
	for i := range out {
		var sum float32
		for channel := range channels {
			sum += readInt16(raw[2*(i*channels+channel):])
		}
		out[i] = sum / float32(channels)
	}
}
