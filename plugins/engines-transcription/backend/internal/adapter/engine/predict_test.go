package engine

import (
	"errors"
	"testing"
	"unsafe"

	ort "github.com/getcharzp/onnxruntime_purego"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine/ortraw"
)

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
