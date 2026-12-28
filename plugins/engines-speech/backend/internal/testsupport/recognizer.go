package testsupport

import (
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// Recognizer stands for the native library. It hears one piece in each whole second of a recording, "second 3" for the
// third counted from where the recognition started, and one phrase in each push of a dictation.
type Recognizer struct {
	mu       sync.Mutex
	opened   []string
	isClosed bool
	open     int
	// OnPiece, when set, is called before each piece of a recording with its number, from 1.
	OnPiece func(number int) error
	// Phrases are what a dictation returns push by push, the last for its end.
	Phrases [][]speech.Phrase
	// Err fails every push of a dictation.
	Err error
}

// ListOpened returns the kind and the code of each recognition opened, as in "file ru".
func (r *Recognizer) ListOpened() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.opened...)
}

// CountOpen returns the recognitions not closed.
func (r *Recognizer) CountOpen() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.open
}

// IsClosed reports whether the model was closed.
func (r *Recognizer) IsClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isClosed
}

func (r *Recognizer) begin(what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, what)
	r.open++
}

func (r *Recognizer) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.open--
}

func (r *Recognizer) OpenLive(code string) (ports.Live, error) {
	r.begin("live " + code)
	return &live{recognizer: r, pushes: 0}, nil
}

func (r *Recognizer) OpenFile(code string) (ports.File, error) {
	r.begin("file " + code)
	return &file{recognizer: r, heard: 0, read: 0}, nil
}

func (r *Recognizer) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.open > 0 {
		return fmt.Errorf("the model is closed with %d recognitions open", r.open)
	}
	r.isClosed = true
	return nil
}

type live struct {
	recognizer *Recognizer
	pushes     int
}

func (l *live) Push([]float32) ([]speech.Phrase, error) {
	if l.recognizer.Err != nil {
		return nil, l.recognizer.Err
	}
	l.pushes++
	if l.pushes >= len(l.recognizer.Phrases) {
		return nil, nil
	}
	return l.recognizer.Phrases[l.pushes-1], nil
}

func (l *live) Finish() ([]speech.Phrase, error) {
	if len(l.recognizer.Phrases) == 0 {
		return nil, nil
	}
	return l.recognizer.Phrases[len(l.recognizer.Phrases)-1], nil
}

func (l *live) Close() error {
	l.recognizer.end()
	return nil
}

type file struct {
	recognizer *Recognizer
	heard      int
	read       int
}

func (f *file) Push(sound []float32) error {
	f.heard += len(sound)
	return nil
}

func (f *file) Finish() error { return nil }

func (f *file) ReadPiece() (speech.Piece, bool, error) {
	if (f.read+1)*speech.SampleRate > f.heard {
		return speech.Piece{}, false, nil
	}
	f.read++
	if f.recognizer.OnPiece != nil {
		if err := f.recognizer.OnPiece(f.read); err != nil {
			return speech.Piece{}, false, err
		}
	}
	end := f.read * 1000
	return speech.Piece{Text: fmt.Sprintf("second %d", f.read), From: end - 900, To: end - 100, End: end}, true, nil
}

func (f *file) Close() error {
	f.recognizer.end()
	return nil
}
