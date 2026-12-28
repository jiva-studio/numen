package tinyasr

import (
	"math"
	"unsafe"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
)

// File is the recognition of a recording. It keeps the sound of the piece it is in, and no more of the recording.
type File struct {
	*recognition
	push      func(handle unsafe.Pointer, sound *float32, count uintptr, text *unsafe.Pointer) int32
	finish    func(handle unsafe.Pointer, text *unsafe.Pointer) int32
	readPiece func(handle unsafe.Pointer, text *unsafe.Pointer) int32
}

// Push adds sound of the recording. The pieces that are ready are read before the next sound is added.
func (f File) Push(sound []float32) error {
	_, err := f.call(func(text *unsafe.Pointer) int32 {
		return f.push(f.handle, unsafe.SliceData(sound), uintptr(len(sound)), text)
	})
	return err
}

// Finish ends the recording, so its last pieces can be read.
func (f File) Finish() error {
	_, err := f.call(func(text *unsafe.Pointer) int32 { return f.finish(f.handle, text) })
	return err
}

// ReadPiece recognizes the next piece. It returns false where the recognizer needs more sound, and at the end of a
// finished recording.
func (f File) ReadPiece() (speech.Piece, bool, error) {
	text, err := f.call(func(text *unsafe.Pointer) int32 { return f.readPiece(f.handle, text) })
	if err != nil || text == "" {
		return speech.Piece{}, false, err
	}
	var read piece
	if err := parseResult(text, &read); err != nil {
		return speech.Piece{}, false, err
	}
	out := speech.Piece{Text: joinWords(read.Words), From: 0, To: 0, End: getMillis(read.End)}
	if len(read.Words) > 0 {
		out.From, out.To = getMillis(read.Words[0].Start), getMillis(read.Words[len(read.Words)-1].End)
	}
	return out, true, nil
}

func getMillis(seconds float64) int { return int(math.Round(seconds * 1000)) }
