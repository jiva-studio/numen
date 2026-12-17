// Package speechcall is the model of a transcription over the connections of speech.transcribe: a recording
// opened is one call through the rows of the plugin, and its segments and their words are the frames of the
// call as they arrive.
package speechcall

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	domainspeech "github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
)

// ErrNoLength is a call that ended before it named the length of the recording.
var ErrNoLength = errors.New("speechcall: the call ended before the length of the recording")

// span is the milliseconds a segment spans.
type span struct{ from, to int }

// Recognizer asks the connections of speech.transcribe for the segments of each recording it opens, and
// answers the words of a segment from the frame that carried it. The segments carry no samples.
type Recognizer struct {
	caller connection.Caller
	mu     sync.Mutex
	words  map[span]string
}

// New returns a Recognizer that calls speech.transcribe through caller.
func New(caller connection.Caller) *Recognizer {
	return &Recognizer{caller: caller, mu: sync.Mutex{}, words: map[span]string{}}
}

// Open starts the call for raw and returns once its first frame names the length of the recording. A
// failure of every row, or a stop, is the error of the call.
func (r *Recognizer) Open(ctx context.Context, raw []byte) (ports.Recording, error) {
	stream, err := speech.Transcribe(ctx, r.caller, &speech.TranscribeRequest{Source: raw, Language: "auto"}, connection.PriorityBackground)
	if err != nil {
		return nil, err
	}
	if !stream.Next() {
		err := stream.Err()
		if err == nil {
			err = ErrNoLength
		}
		return nil, errors.Join(err, stream.Close())
	}
	opened := &recording{recognizer: r, stream: stream, duration: int(stream.Frame().GetDurationMs()), pending: nil, isEnded: false, err: nil}
	opened.keep(stream.Frame())
	return opened, nil
}

// Transcribe returns the words of a segment of a recording this Recognizer opened, once.
func (r *Recognizer) Transcribe(_ context.Context, audio domainspeech.Audio) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := span{from: audio.From, to: audio.To}
	words, isHeard := r.words[key]
	if !isHeard {
		return "", fmt.Errorf("speechcall: no segment was heard from %d ms to %d ms", audio.From, audio.To)
	}
	delete(r.words, key)
	return words, nil
}

// recording is one call: the segments of its frames that were not handed out yet.
type recording struct {
	recognizer *Recognizer
	stream     *speech.TranscribeStream
	duration   int
	pending    []domainspeech.Audio
	isEnded    bool
	err        error
}

func (r *recording) GetDuration() int { return r.duration }

// GetSegments returns the next count segments that start at from or later, all of them for a count of
// zero, and waits for the frames that carry them. It returns fewer at the end of the call. A call that
// failed hands out the segments that arrived before, then its error.
func (r *recording) GetSegments(ctx context.Context, from, count int) ([]domainspeech.Audio, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r.dropBefore(from)
		if r.isEnded || (count > 0 && len(r.pending) >= count) {
			break
		}
		if !r.stream.Next() {
			r.isEnded, r.err = true, r.stream.Err()
			break
		}
		r.keep(r.stream.Frame())
	}
	if r.err != nil && len(r.pending) == 0 {
		return nil, r.err
	}
	taken := len(r.pending)
	if count > 0 {
		taken = min(taken, count)
	}
	out := r.pending[:taken:taken]
	r.pending = r.pending[taken:]
	return out, nil
}

func (r *recording) Close() error { return r.stream.Close() }

func (r *recording) keep(frame *speech.TranscribeFrame) {
	r.recognizer.mu.Lock()
	defer r.recognizer.mu.Unlock()
	for _, segment := range frame.GetSegments() {
		audio := domainspeech.Audio{Samples: nil, From: int(segment.GetStartMs()), To: int(segment.GetEndMs())}
		r.recognizer.words[span{from: audio.From, to: audio.To}] = segment.GetText()
		r.pending = append(r.pending, audio)
	}
}

func (r *recording) dropBefore(from int) {
	r.recognizer.mu.Lock()
	defer r.recognizer.mu.Unlock()
	skipped := 0
	for skipped < len(r.pending) && r.pending[skipped].From < from {
		delete(r.recognizer.words, span{from: r.pending[skipped].From, to: r.pending[skipped].To})
		skipped++
	}
	r.pending = r.pending[skipped:]
}
