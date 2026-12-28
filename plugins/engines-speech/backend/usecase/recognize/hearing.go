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

// hearing is the recognition of one recording: the pieces recognized since the transcript was stored last, and the
// millisecond they reach. The recognizer counts its time from start.
type hearing struct {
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

// hear recognizes the recording from the millisecond start to its end.
func (h *hearing) hear(ctx context.Context, recording Recording) error {
	unread := h.start * (speech.SampleRate / 1000)
	for {
		sound, err := recording.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("decode %s: %w", h.path, err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		skipped := min(unread, len(sound))
		unread -= skipped
		if err := h.file.Push(sound[skipped:]); err != nil {
			return h.locate(err)
		}
		if err := h.readPieces(ctx); err != nil {
			return err
		}
	}
	if err := h.file.Finish(); err != nil {
		return h.locate(err)
	}
	if err := h.readPieces(ctx); err != nil {
		return err
	}
	return h.store(ctx)
}

func (h *hearing) readPieces(ctx context.Context) error {
	for {
		if err := h.waitForDictations(ctx); err != nil {
			return err
		}
		piece, isRead, err := h.file.ReadPiece()
		if err != nil {
			return h.locate(err)
		}
		if !isRead {
			return nil
		}
		h.cues = append(h.cues, transcript.Cue{Text: piece.Text, From: h.start + piece.From, To: h.start + piece.To})
		h.reached = h.start + piece.End
		h.count++
		if h.count < batchSize {
			continue
		}
		if err := h.store(ctx); err != nil {
			return err
		}
		if err := h.yieldTurn(ctx); err != nil {
			return err
		}
	}
}

func (h *hearing) store(ctx context.Context) error {
	if h.count == 0 {
		return nil
	}
	if err := h.storeBatch(ctx, h.cues, h.reached); err != nil {
		return err
	}
	h.cues, h.count = nil, 0
	return nil
}

func (h *hearing) locate(err error) error {
	return fmt.Errorf("transcribe %s at %s: %w", h.path, transcript.FormatTimestamp(h.reached), err)
}
