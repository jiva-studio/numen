package engine

import (
	"sync"
	"testing"

	ort "github.com/getcharzp/onnxruntime_purego"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/ortraw"
)

func TestDecodeBuffersAndParakeetHelpers(t *testing.T) {
	if len(getDecoderInputNames()) != 4 {
		t.Errorf("getDecoderInputNames len = %d, want 4", len(getDecoderInputNames()))
	}
	if len(getDecoderOutputs()) != 3 {
		t.Errorf("getDecoderOutputs len = %d, want 3", len(getDecoderOutputs()))
	}
	if len(getJoinerInputNames()) != 2 {
		t.Errorf("getJoinerInputNames len = %d, want 2", len(getJoinerInputNames()))
	}
	if len(getJoinerOutputs()) != 1 {
		t.Errorf("getJoinerOutputs len = %d, want 1", len(getJoinerOutputs()))
	}

	// encodedFrames.copyFrame and readFrames missing key.
	ef := encodedFrames{
		data:   []float32{1, 2, 3, 10, 20, 30},
		stride: 3,
		width:  3,
	}
	dst := make([]float32, 2)
	ef.copyFrame(1, dst)
	if dst[0] != 2 || dst[1] != 20 {
		t.Errorf("copyFrame(1) = %v, want [2 20]", dst)
	}
	if _, err := readFrames(map[string]*ort.Value{}); err == nil {
		t.Error("readFrames(empty) succeeded, want error")
	}

	// decodeBuffers helpers without ORT.
	buf := &decodeBuffers{
		target:     []int32{0},
		count:      []int32{1},
		state:      make([]float32, 2),
		cell:       make([]float32, 2),
		prediction: make([]float32, 2),
		frame:      make([]float32, 2),
	}
	buf.keepAlive()
	buf.destroy()
	if len(buf.getDecoderInputs()) != 4 {
		t.Error("getDecoderInputs len != 4")
	}
	if len(buf.getJoinerInputs()) != 2 {
		t.Error("getJoinerInputs len != 2")
	}
	if _, err := newDecodeBuffers(); err == nil {
		t.Error("newDecodeBuffers without ORT succeeded, want error")
	}

	// Transcriber.Close with nil sessions, short audio Transcribe, uninitialized tensor error, decode missing key.
	tr := &Transcriber{runner: ortraw.NewRunner(), mu: sync.Mutex{}}
	if err := tr.Close(); err != nil {
		t.Errorf("Close = %v", err)
	}
	if words, err := tr.Transcribe(t.Context(), Audio{Samples: nil}); err != nil || words != "" {
		t.Errorf("Transcribe(empty) = %q, %v; want empty, nil", words, err)
	}
	if _, err := tr.Transcribe(t.Context(), Audio{Samples: make([]float32, 1600)}); err == nil {
		t.Error("Transcribe without ORT succeeded, want error")
	}
	if _, err := tr.decode(t.Context(), map[string]*ort.Value{}); err == nil {
		t.Error("decode(empty) succeeded, want error")
	}
}
