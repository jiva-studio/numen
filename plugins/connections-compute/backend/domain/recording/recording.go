// Package recording is a recording Numen Compute transcribes, the transcript it answers, and what the
// plugin reads of a WAV file before it sends one.
package recording

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNotWAV means the recording is not a WAV file the server reads.
	ErrNotWAV = errors.New("the recording is not a WAV file")
	// ErrTooLong means the recording lasts longer than the caller allows.
	ErrTooLong = errors.New("the recording is longer than the call allows")
)

// Recording is one recording to transcribe.
type Recording struct {
	RequestID string
	// Audio is the WAV file.
	Audio []byte
	// Language is a BCP 47 tag, empty for the server to detect it.
	Language string
}

// Segment is one phrase and where it is in the recording.
type Segment struct {
	Start time.Duration
	End   time.Duration
	Text  string
}

// Transcript is the answer to a recording: its segments in order and the duration counted against the limit.
type Transcript struct {
	Segments []Segment
	Used     time.Duration
}

const (
	riffHeaderSize  = 12
	chunkHeaderSize = 8
	fmtByteRateAt   = 8
	fmtMinSize      = 12
)

// GetDuration returns how long the WAV file audio lasts, from the byte rate of its fmt chunk and the size of its
// data chunk. It returns ErrNotWAV for anything else.
func GetDuration(audio []byte) (time.Duration, error) {
	if len(audio) < riffHeaderSize || string(audio[0:4]) != "RIFF" || string(audio[8:12]) != "WAVE" {
		return 0, ErrNotWAV
	}
	var byteRate uint32
	for at := riffHeaderSize; at+chunkHeaderSize <= len(audio); {
		id, size := string(audio[at:at+4]), int(binary.LittleEndian.Uint32(audio[at+4:at+8]))
		body := audio[at+chunkHeaderSize:]
		switch {
		case id == "fmt " && size >= fmtMinSize && len(body) >= fmtMinSize:
			byteRate = binary.LittleEndian.Uint32(body[fmtByteRateAt : fmtByteRateAt+4])
		case id == "data" && byteRate > 0:
			size = min(size, len(body))
			return time.Duration(int64(size) * int64(time.Second) / int64(byteRate)), nil
		}
		at += chunkHeaderSize + size + size%2
	}
	return 0, fmt.Errorf("%w: no fmt chunk before the data chunk", ErrNotWAV)
}

// CheckLength returns ErrTooLong when the WAV file audio lasts longer than limit, and ErrNotWAV when it is no
// WAV file. A limit of zero allows any length of a WAV file.
func CheckLength(audio []byte, limit time.Duration) error {
	duration, err := GetDuration(audio)
	if err != nil {
		return err
	}
	if limit > 0 && duration > limit {
		return fmt.Errorf("%w: %s, not more than %s", ErrTooLong, duration, limit)
	}
	return nil
}
