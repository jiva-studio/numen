package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"

	ort "github.com/getcharzp/onnxruntime_purego"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/ortraw"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/segmenter"
)

func makeWavBytes(rate, channels int, samples []int16) []byte {
	var body []byte
	for _, s := range samples {
		body = binary.LittleEndian.AppendUint16(body, checkedint.ConvertToUint16Bits(s))
	}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(36+len(body)))
	out = append(out, "WAVEfmt "...)
	out = binary.LittleEndian.AppendUint32(out, 16)
	out = binary.LittleEndian.AppendUint16(out, 1)
	out = binary.LittleEndian.AppendUint16(out, checkedint.ClampUint16(channels))
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(rate))
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(rate*channels*2))
	out = binary.LittleEndian.AppendUint16(out, checkedint.ClampUint16(channels*2))
	out = binary.LittleEndian.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = binary.LittleEndian.AppendUint32(out, checkedint.ClampUint32(len(body)))
	return append(out, body...)
}

func TestMockTranscriberLifecycle(t *testing.T) {
	m := NewMockTranscriber()
	rec, err := m.Open(t.Context(), []byte("raw"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := rec.GetDuration(); got != 2000 {
		t.Errorf("GetDuration() = %d, want 2000", got)
	}
	segs, err := rec.GetSegments(t.Context(), 0, 10)
	if err != nil || len(segs) != 1 || segs[0].From != 0 || segs[0].To != 1000 {
		t.Fatalf("first GetSegments = %+v, %v", segs, err)
	}
	segs2, err := rec.GetSegments(t.Context(), 0, 10)
	if err != nil || segs2 != nil {
		t.Fatalf("second GetSegments = %+v, %v; want nil, nil", segs2, err)
	}
	words, err := m.Transcribe(t.Context(), segs[0])
	if err != nil || words == "" {
		t.Errorf("Transcribe = %q, %v", words, err)
	}
	if err := rec.Close(); err != nil {
		t.Errorf("rec.Close = %v", err)
	}
	if err := m.Close(); err != nil {
		t.Errorf("m.Close = %v", err)
	}
}

func TestTranscriberOpenAndGetSegments(t *testing.T) {
	tr := &Transcriber{runner: ortraw.NewRunner()}
	tr.cutter = segmenter.New(nil, settings.SegmenterModel{}, &tr.mu, tr.runner)

	// Invalid bytes fail Open.
	if _, err := tr.Open(t.Context(), []byte("not wav")); err == nil {
		t.Fatal("Open(invalid) succeeded, want error")
	}

	// Valid WAV opens with duration.
	wav := makeWavBytes(16000, 1, make([]int16, 1600))
	recIface, err := tr.Open(t.Context(), wav)
	if err != nil {
		t.Fatalf("Open(wav): %v", err)
	}
	if got := recIface.GetDuration(); got != 100 {
		t.Errorf("GetDuration() = %d, want 100", got)
	}

	// Pre-populated segments exercise GetSegments filtering and count limit.
	rec, ok := recIface.(*recording)
	if !ok {
		t.Fatal("expected *recording")
	}
	rec.segments = []Audio{
		{From: 0, To: 500},
		{From: 1000, To: 2000},
		{From: 3000, To: 4000},
	}
	rec.isCut = true

	gotAll, err := rec.GetSegments(t.Context(), 1000, 0)
	if err != nil || len(gotAll) != 2 || gotAll[0].From != 1000 || gotAll[1].From != 3000 {
		t.Errorf("GetSegments(1000, 0) = %+v, %v", gotAll, err)
	}
	gotOne, err := rec.GetSegments(t.Context(), 0, 1)
	if err != nil || len(gotOne) != 1 || gotOne[0].From != 0 {
		t.Errorf("GetSegments(0, 1) = %+v, %v", gotOne, err)
	}
	if err := rec.Close(); err != nil {
		t.Errorf("Close = %v", err)
	}

	// Uncut recording error paths: bad audio in sound.Read, canceled context in resample, cutter error.
	badRec := &recording{cutter: tr.cutter, workers: tr.workers, raw: []byte("corrupt")}
	if _, err := badRec.GetSegments(t.Context(), 0, 0); err == nil {
		t.Error("cut(corrupt) succeeded, want error")
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	wav8k := makeWavBytes(8000, 1, make([]int16, 800))
	cancelRec := &recording{cutter: tr.cutter, workers: tr.workers, raw: wav8k}
	if _, err := cancelRec.GetSegments(canceled, 0, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("cut(canceled) = %v, want context.Canceled", err)
	}

	cutFailRec := &recording{cutter: tr.cutter, workers: tr.workers, raw: wav}
	if _, err := cutFailRec.GetSegments(t.Context(), 0, 0); err == nil {
		t.Error("cut without ORT succeeded, want error")
	}
}

func TestLocateResolveAllErrorStagesAndCacheRoot(t *testing.T) {
	// getCacheRoot returns without error.
	_ = getCacheRoot()

	dir := t.TempDir()
	cfg := settings.NewDefaultConfig()
	allFiles := []string{encoderFile, decoderFile, joinerFile, tokensFile, "silero.onnx"}
	for stopAt := range allFiles {
		sub := filepath.Join(dir, allFiles[stopAt])
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		for i := range stopAt {
			writeFile(t, filepath.Join(sub, allFiles[i]), []byte("x"), 0o644)
		}
		files := modelFiles{dir: sub, shouldDownload: false}
		if _, err := files.resolveAll(t.Context(), cfg); err == nil {
			t.Errorf("resolveAll missing %s succeeded, want error", allFiles[stopAt])
		}
	}
}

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

func TestPredictAndJointRawWithFakeGraph(t *testing.T) {
	tr := &Transcriber{runner: ortraw.NewRunner()}
	if d, j := tr.makeRawRuns(&decodeBuffers{}, true); d != nil || j != nil {
		t.Errorf("makeRawRuns(unbound) = %v, %v; want nil, nil", d, j)
	}
	if d, j := tr.makeRawRuns(&decodeBuffers{}, false); d != nil || j != nil {
		t.Errorf("makeRawRuns(useRaw=false) = %v, %v; want nil, nil", d, j)
	}

	if err := copyPrediction(map[string]*ort.Value{}, outputFrames, make([]float32, 2)); err == nil {
		t.Error("copyPrediction(missing) succeeded, want error")
	}

	// Build a real ortraw.Graph backed by fake Calls for predictRaw and computeJointRaw.
	out0 := []float32{1, 2}
	out1 := []float32{3, 4}
	out2 := []float32{5, 6}
	outData := [][]float32{out0, out1, out2}

	makeGraph := func(nOut int, runStatus, dataFailHandle uintptr) *ortraw.Graph {
		var sess ort.Session
		*(*uintptr)(unsafe.Pointer(&sess)) = 0x7777
		var inVal ort.Value
		*(*uintptr)(unsafe.Pointer(&inVal)) = 1
		outNames := make([][]byte, nOut)
		for i := range nOut {
			outNames[i] = []byte("o\x00")
		}
		calls := ortraw.Calls{
			Run: func(_, _, _, _, _, _, outCount, outValues uintptr) uintptr {
				outs := *(*unsafe.Pointer)(unsafe.Pointer(&outValues))
				slice := unsafe.Slice((*uintptr)(outs), int(outCount))
				for i := range slice {
					slice[i] = uintptr(10 + i)
				}
				return runStatus
			},
			GetData: func(value, dstPtr uintptr) uintptr {
				if value == dataFailHandle {
					return 1
				}
				idx := int(value - 10)
				dst := *(**unsafe.Pointer)(unsafe.Pointer(&dstPtr))
				*dst = unsafe.Pointer(&outData[idx][0])
				return 0
			},
			Release: func(uintptr) {},
			Check: func(status uintptr) error {
				if status != 0 {
					return errors.New("fake ort error")
				}
				return nil
			},
		}
		g, ok := ortraw.NewGraph(calls, &sess, ortraw.MakeCNames("in"), outNames, []*ort.Value{&inVal})
		if !ok {
			t.Fatal("NewGraph returned false")
		}
		return g
	}

	// predictRaw success.
	gPred := makeGraph(3, 0, 0)
	defer gPred.Close()
	pred, state, cell := make([]float32, 2), make([]float32, 2), make([]float32, 2)
	gotPred, err := tr.predictRaw(gPred, pred, state, cell)
	if err != nil || gotPred[0] != 1 || state[0] != 3 || cell[0] != 5 {
		t.Fatalf("predictRaw = %v, %v, %v, err=%v", gotPred, state, cell, err)
	}
	// predictRaw Run error and CopyOutput error.
	if _, err := tr.predictRaw(makeGraph(3, 1, 0), pred, state, cell); err == nil {
		t.Error("predictRaw(run err) succeeded, want error")
	}
	if _, err := tr.predictRaw(makeGraph(3, 0, 11), pred, state, cell); err == nil {
		t.Error("predictRaw(copy err) succeeded, want error")
	}

	// computeJointRaw success, Run error, CopyOutput error.
	gJoint := makeGraph(1, 0, 0)
	defer gJoint.Close()
	frameDst := make([]float32, 2)
	scoresDst := make([]float32, 2)
	gotScores, err := tr.computeJointRaw(gJoint, frameDst, []float32{9, 8}, scoresDst)
	if err != nil || gotScores[0] != 1 || frameDst[0] != 9 {
		t.Fatalf("computeJointRaw = %v, frameDst=%v, err=%v", gotScores, frameDst, err)
	}
	if _, err := tr.computeJointRaw(makeGraph(1, 1, 0), frameDst, []float32{9, 8}, scoresDst); err == nil {
		t.Error("computeJointRaw(run err) succeeded, want error")
	}
	if _, err := tr.computeJointRaw(makeGraph(1, 0, 10), frameDst, []float32{9, 8}, scoresDst); err == nil {
		t.Error("computeJointRaw(copy err) succeeded, want error")
	}
}
