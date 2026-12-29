package recognize

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// batchSize is how many pieces are recognized before the transcript is stored and published.
const batchSize = 4

// recordingRun is the recognition of one recording: the pieces recognized since the transcript was stored last, and the
// millisecond they reach. The recognizer counts its time from start.
type recordingRun struct {
	path    string
	file    ports.File
	start   int
	cues    []transcript.Cue
	reached int
	count   int

	waitForDictations func(ctx context.Context) error
	storeBatch        func(ctx context.Context, cues []transcript.Cue, reached int) error
	yieldTurn         func(ctx context.Context) error
}

func (r *recordingRun) recognize(ctx context.Context, recording Recording) error {
	unread := r.start * (speech.SampleRate / 1000)
	for {
		sound, err := recording.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("decode %s: %w", r.path, err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		skipped := min(unread, len(sound))
		unread -= skipped
		if err := r.file.Push(sound[skipped:]); err != nil {
			return r.locate(err)
		}
		if err := r.readPieces(ctx); err != nil {
			return err
		}
	}
	if err := r.file.Finish(); err != nil {
		return r.locate(err)
	}
	if err := r.readPieces(ctx); err != nil {
		return err
	}
	return r.store(ctx)
}

func (r *recordingRun) readPieces(ctx context.Context) error {
	for {
		if err := r.waitForDictations(ctx); err != nil {
			return err
		}
		piece, isRead, err := r.file.ReadPiece()
		if err != nil {
			return r.locate(err)
		}
		if !isRead {
			return nil
		}
		r.cues = append(r.cues, transcript.Cue{Text: piece.Text, From: r.start + piece.From, To: r.start + piece.To})
		r.reached = r.start + piece.End
		r.count++
		if r.count < batchSize {
			continue
		}
		if err := r.store(ctx); err != nil {
			return err
		}
		if err := r.yieldTurn(ctx); err != nil {
			return err
		}
	}
}

func (r *recordingRun) store(ctx context.Context) error {
	if r.count == 0 {
		return nil
	}
	if err := r.storeBatch(ctx, r.cues, r.reached); err != nil {
		return fmt.Errorf("%w: %w", errNotStored, err)
	}
	r.cues, r.count = nil, 0
	return nil
}

func (r *recordingRun) locate(err error) error {
	return fmt.Errorf("transcribe %s at %s: %w", r.path, transcript.FormatTimestamp(r.reached), err)
}
