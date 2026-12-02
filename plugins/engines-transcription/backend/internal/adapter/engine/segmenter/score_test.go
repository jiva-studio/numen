package segmenter

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"unsafe"

	ort "github.com/getcharzp/onnxruntime_purego"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/ortraw"
)

func TestNewKeepAliveAndSplitErrorWithoutEngine(t *testing.T) {
	var mu sync.Mutex
	seg := New(nil, settings.SegmenterModel{}, &mu, ortraw.NewRunner())
	if seg == nil {
		t.Fatal("New returned nil")
	}
	pass := &speechPass{
		window: make([]float32, speechWindow),
		state:  make([]float32, speechMemory),
		rate:   []int64{16000},
	}
	pass.keepAlive()

	// Without an initialized ORT runtime, Split returns the tensor allocation error.
	if _, err := seg.Split(t.Context(), make([]float32, speechWindow)); err == nil {
		t.Fatal("Split without initialized ORT succeeded, want error")
	}
}

func TestSpeechRunScoreAndScoreNative(t *testing.T) {
	scoreVal := float32(0.85)
	stateVals := make([]float32, speechMemory)
	stateVals[0] = 0.25
	stateVals[speechMemory-1] = 0.75

	var released []uintptr
	makeCalls := func(runStatus, getData0Status, getData1Status uintptr) ortraw.Calls {
		return ortraw.Calls{
			Run: func(_, _, _, _, _, _, _, outValues uintptr) uintptr {
				// Write two output handles into r.outputs[0..1].
				outs := *(*unsafe.Pointer)(unsafe.Pointer(&outValues))
				slice := unsafe.Slice((*uintptr)(outs), 2)
				slice[0] = 201
				slice[1] = 202
				return runStatus
			},
			GetData: func(value, outPtr uintptr) uintptr {
				dst := *(**unsafe.Pointer)(unsafe.Pointer(&outPtr))
				if value == 201 {
					*dst = unsafe.Pointer(&scoreVal)
					return getData0Status
				}
				*dst = unsafe.Pointer(&stateVals[0])
				return getData1Status
			},
			Release: func(value uintptr) {
				released = append(released, value)
			},
			Check: func(status uintptr) error {
				if status != 0 {
					return errors.New("ort status failure")
				}
				return nil
			},
		}
	}

	var sess ort.Session
	*(*uintptr)(unsafe.Pointer(&sess)) = 0x1111
	var inVal, memVal, rateVal ort.Value
	*(*uintptr)(unsafe.Pointer(&inVal)) = 1
	*(*uintptr)(unsafe.Pointer(&memVal)) = 2
	*(*uintptr)(unsafe.Pointer(&rateVal)) = 3

	pass := &speechPass{
		sound:    make([]float32, speechWindow*2),
		window:   make([]float32, speechWindow),
		state:    make([]float32, speechMemory),
		rate:     []int64{16000},
		count:    2,
		input:    &inVal,
		memory:   &memVal,
		sampling: &rateVal,
	}

	var mu sync.Mutex
	seg := New(&sess, settings.SegmenterModel{}, &mu, ortraw.NewRunner())

	// Success across two windows.
	scores, err := seg.scoreNative(t.Context(), pass, makeCalls(0, 0, 0))
	if err != nil {
		t.Fatalf("scoreNative: %v", err)
	}
	if !slices.Equal(scores, []float32{0.85, 0.85}) {
		t.Errorf("scores = %v, want [0.85 0.85]", scores)
	}
	if pass.state[0] != 0.25 || pass.state[speechMemory-1] != 0.75 {
		t.Errorf("state not copied: first=%v last=%v", pass.state[0], pass.state[speechMemory-1])
	}
	if len(released) != 4 {
		t.Errorf("released = %v, want 4 releases", released)
	}

	// Canceled context stops scoreNative before running.
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := seg.scoreNative(canceled, pass, makeCalls(0, 0, 0)); !errors.Is(err, context.Canceled) {
		t.Errorf("scoreNative canceled = %v, want context.Canceled", err)
	}

	// Run error propagates.
	if _, err := seg.scoreNative(t.Context(), pass, makeCalls(1, 0, 0)); err == nil {
		t.Error("scoreNative with Run error succeeded, want error")
	}
	// First GetData error propagates.
	if _, err := seg.scoreNative(t.Context(), pass, makeCalls(0, 1, 0)); err == nil {
		t.Error("scoreNative with GetData(0) error succeeded, want error")
	}
	// Second GetData error propagates.
	if _, err := seg.scoreNative(t.Context(), pass, makeCalls(0, 0, 1)); err == nil {
		t.Error("scoreNative with GetData(1) error succeeded, want error")
	}

	// scoreManaged: zero windows succeeds; canceled context returns context.Canceled.
	emptyPass := &speechPass{count: 0}
	if got, err := seg.scoreManaged(t.Context(), emptyPass); err != nil || len(got) != 0 {
		t.Errorf("scoreManaged(0) = %v, %v; want empty, nil", got, err)
	}
	if _, err := seg.scoreManaged(canceled, pass); !errors.Is(err, context.Canceled) {
		t.Errorf("scoreManaged canceled = %v, want context.Canceled", err)
	}
}
