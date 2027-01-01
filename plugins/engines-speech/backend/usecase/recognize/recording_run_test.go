package recognize

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

type soundBlocks struct {
	blocks    [][]float32
	readError error
}

func (s *soundBlocks) GetDuration() int { return 1000 }

func (s *soundBlocks) Read() ([]float32, error) {
	if len(s.blocks) == 0 {
		if s.readError != nil {
			return nil, s.readError
		}
		return nil, io.EOF
	}
	block := s.blocks[0]
	s.blocks = s.blocks[1:]
	return block, nil
}

type pieceReader struct {
	samples     []float32
	pieces      []speech.Piece
	hasFinished bool
	pushError   error
	readError   error
	finishError error
}

func (f *pieceReader) Push(sound []float32) error {
	f.samples = append(f.samples, sound...)
	return f.pushError
}

func (f *pieceReader) Finish() error {
	f.hasFinished = true
	return f.finishError
}

func (f *pieceReader) ReadPiece() (speech.Piece, bool, error) {
	if len(f.pieces) == 0 {
		return speech.Piece{}, false, f.readError
	}
	piece := f.pieces[0]
	f.pieces = f.pieces[1:]
	return piece, true, nil
}

func (f *pieceReader) Close() error { return nil }

func newRecordingRun(file *pieceReader) *recordingRun {
	return &recordingRun{
		path: "lesson.wav", file: file,
		waitForDictations: func(context.Context) error { return nil },
		storeBatch:        func(context.Context, []transcript.Cue, int) error { return nil },
		yieldTurn:         func(context.Context) error { return nil },
	}
}

func TestResumeSkipsTheExactNumberOfSamplesAcrossBlocks(t *testing.T) {
	file := &pieceReader{}
	run := newRecordingRun(file)
	run.start, run.reached = 2, 2
	sound := &soundBlocks{blocks: [][]float32{make([]float32, 20), append(make([]float32, 12), 1, 2)}}
	if err := run.recognize(t.Context(), sound); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(file.samples, []float32{1, 2}) {
		t.Errorf("the model received %v", file.samples)
	}
}

func TestCancellationStopsBeforePushingTheNextBlock(t *testing.T) {
	file := &pieceReader{}
	run := newRecordingRun(file)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	sound := &soundBlocks{blocks: [][]float32{{1}}}
	if err := run.recognize(ctx, sound); !errors.Is(err, context.Canceled) {
		t.Errorf("recognition returned %v, want cancellation", err)
	}
	if len(file.samples) != 0 || file.hasFinished {
		t.Error("the canceled run sent sound or finished the model")
	}
}

func TestRecordingRunPreservesTheErrorAndLastPosition(t *testing.T) {
	for name, file := range map[string]*pieceReader{
		"push":                {pushError: errRecognition},
		"read the next piece": {readError: errRecognition},
		"finish":              {finishError: errRecognition},
	} {
		t.Run(name, func(t *testing.T) {
			run := newRecordingRun(file)
			run.start, run.reached = 1500, 1500
			err := run.recognize(t.Context(), &soundBlocks{blocks: [][]float32{{1}}})
			if !errors.Is(err, errRecognition) || !strings.Contains(err.Error(), "lesson.wav at 00:00:01.500") {
				t.Errorf("recognition returned %v, want the error at 1500 ms", err)
			}
		})
	}
}

func TestRecordingRunReportsTheDecoderError(t *testing.T) {
	run := newRecordingRun(&pieceReader{})
	if err := run.recognize(t.Context(), &soundBlocks{readError: errRecognition}); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the decoder error", err)
	}
}

func TestRecordingRunStopsWhenWaitingForDictationFails(t *testing.T) {
	file := &pieceReader{pieces: []speech.Piece{{Text: "first", End: 1000}}}
	run := newRecordingRun(file)
	run.waitForDictations = func(context.Context) error { return errRecognition }
	if err := run.recognize(t.Context(), &soundBlocks{}); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the dictation error", err)
	}
	if len(file.pieces) != 1 {
		t.Error("read a piece before the dictation finished")
	}
}

func TestRecordingRunStopsAtTheFirstFailedBatch(t *testing.T) {
	file := &pieceReader{pieces: make([]speech.Piece, 5)}
	run := newRecordingRun(file)
	run.storeBatch = func(context.Context, []transcript.Cue, int) error { return errRecognition }
	err := run.recognize(t.Context(), &soundBlocks{blocks: [][]float32{{1}}})
	if !errors.Is(err, errNotStored) || !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the storage error", err)
	}
	if len(file.pieces) != 1 || file.hasFinished {
		t.Error("the run continued after a failed batch")
	}
}

func TestRecordingRunStopsWhenItCannotYieldTheTurn(t *testing.T) {
	file := &pieceReader{pieces: make([]speech.Piece, 5)}
	run := newRecordingRun(file)
	run.yieldTurn = func(context.Context) error { return errRecognition }
	if err := run.recognize(t.Context(), &soundBlocks{}); !errors.Is(err, errRecognition) {
		t.Errorf("recognition returned %v, want the queue error", err)
	}
	if len(file.pieces) != 1 {
		t.Error("the model read the next piece without a turn")
	}
}

func TestRecordingRunStoresNoEmptyBatchAtTheEnd(t *testing.T) {
	for _, count := range []int{0, 4} {
		run := newRecordingRun(&pieceReader{pieces: make([]speech.Piece, count)})
		var sizes []int
		run.storeBatch = func(_ context.Context, cues []transcript.Cue, _ int) error {
			sizes = append(sizes, len(cues))
			return nil
		}
		if err := run.recognize(t.Context(), &soundBlocks{}); err != nil {
			t.Fatal(err)
		}
		if len(sizes) != count/4 || count == 4 && sizes[0] != 4 {
			t.Errorf("stored batches %v for %d pieces", sizes, count)
		}
	}
}
