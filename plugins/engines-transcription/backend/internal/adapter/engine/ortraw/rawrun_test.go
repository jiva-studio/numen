package ortraw

import (
	"errors"
	"slices"
	"testing"
	"unsafe"

	ort "github.com/getcharzp/onnxruntime_purego"
)

// fakeRuntime records every call a Graph makes and answers with the outputs it
// is given.
type fakeRuntime struct {
	calls    []string
	released []uintptr
	status   uintptr
	output   []float32
	run      *Graph
}

func readFirstPointer(address uintptr) unsafe.Pointer {
	array := *(*unsafe.Pointer)(unsafe.Pointer(&address))
	return *(*unsafe.Pointer)(array)
}

func (f *fakeRuntime) get() Calls {
	return Calls{
		Run: func(_, options, inNames, _, _, outNames, _, _ uintptr) uintptr {
			if options != 0 {
				return 1
			}
			inPtr := readFirstPointer(inNames)
			outPtr := readFirstPointer(outNames)
			if inPtr == nil || *(*byte)(inPtr) != 'i' || outPtr == nil || *(*byte)(outPtr) != 'o' {
				return 1
			}
			f.calls = append(f.calls, "run")
			for i := range f.run.outputs {
				if f.run.outputs[i] == 0 {
					f.run.outputs[i] = uintptr(100 + i)
				}
			}
			return f.status
		},
		GetData: func(_, _ uintptr) uintptr {
			f.calls = append(f.calls, "data")
			f.run.data = unsafe.Pointer(&f.output[0])
			return 0
		},
		Release: func(value uintptr) {
			f.calls = append(f.calls, "release")
			f.released = append(f.released, value)
		},
		Check: func(status uintptr) error {
			if status != 0 {
				return errors.New("the run failed")
			}
			return nil
		},
	}
}

func newFakeRun(f *fakeRuntime, outputs int) *Graph {
	names := make([][]byte, outputs)
	for i := range names {
		names[i] = []byte("out\x00")
	}
	f.run = newGraphOf(f.get(), 7, [][]byte{[]byte("in\x00")}, names, []uintptr{1})
	return f.run
}

func TestARawRunKeepsItsOutputsAcrossRunsAndReleasesEachOnce(t *testing.T) {
	f := &fakeRuntime{output: []float32{1, 2, 3}}
	run := newFakeRun(f, 2)

	for range 3 {
		if err := run.Run(); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.released) != 0 {
		t.Fatalf("outputs were released while the run was in use: %v", f.released)
	}
	run.Close()
	run.Close()

	if want := []uintptr{100, 101}; !slices.Equal(f.released, want) {
		t.Errorf("released %v, want %v once each", f.released, want)
	}
}

func TestARawRunCopiesAnOutputOutBeforeTheNextRun(t *testing.T) {
	f := &fakeRuntime{output: []float32{1, 2, 3}}
	run := newFakeRun(f, 1)
	if err := run.Run(); err != nil {
		t.Fatal(err)
	}

	got := make([]float32, 2)
	if err := run.CopyOutput(0, got); err != nil {
		t.Fatal(err)
	}
	f.output[0] = 9
	if got[0] != 1 || got[1] != 2 {
		t.Errorf("the copy followed the output: %v", got)
	}
	if want := []string{"run", "data"}; !slices.Equal(f.calls, want) {
		t.Errorf("calls %v, want %v", f.calls, want)
	}
}

func TestAFailedRawRunStillReleasesWhatItCreated(t *testing.T) {
	f := &fakeRuntime{status: 1, output: []float32{1}}
	run := newFakeRun(f, 3)

	if err := run.Run(); err == nil {
		t.Fatal("a failed run was taken for a good one")
	}
	run.Close()

	if len(f.released) != 3 {
		t.Errorf("released %v after a failed run, want the 3 outputs", f.released)
	}
}

func TestNewRunnerAndCopyOutputError(t *testing.T) {
	if NewRunner() == nil {
		t.Fatal("NewRunner() = nil")
	}
	f := &fakeRuntime{output: []float32{1, 2, 3}}
	run := newFakeRun(f, 1)
	if err := run.Run(); err != nil {
		t.Fatal(err)
	}
	got := make([]float32, 2)
	if err := run.CopyOutput(0, got); err != nil {
		t.Fatal(err)
	}
	run.calls.GetData = func(_, _ uintptr) uintptr { return 1 }
	if err := run.CopyOutput(0, got); err == nil {
		t.Fatal("CopyOutput succeeded when GetData failed")
	}
}

func TestNewGraphValidationAndConstruction(t *testing.T) {
	inNames := MakeCNames("in")
	outNames := MakeCNames("out")
	var val ort.Value
	*(*uintptr)(unsafe.Pointer(&val)) = 42

	if g, ok := NewGraph(Calls{}, nil, inNames, outNames, []*ort.Value{&val}); ok || g != nil {
		t.Errorf("NewGraph(nil session) = %v, %v; want nil, false", g, ok)
	}

	var zeroSess ort.Session
	if g, ok := NewGraph(Calls{}, &zeroSess, inNames, outNames, []*ort.Value{&val}); ok || g != nil {
		t.Errorf("NewGraph(zero handle) = %v, %v; want nil, false", g, ok)
	}

	var sess ort.Session
	*(*uintptr)(unsafe.Pointer(&sess)) = 99
	if g, ok := NewGraph(Calls{}, &sess, inNames, outNames, nil); ok || g != nil {
		t.Errorf("NewGraph(mismatched inputs) = %v, %v; want nil, false", g, ok)
	}

	g, ok := NewGraph(Calls{}, &sess, inNames, outNames, []*ort.Value{&val})
	if !ok || g == nil {
		t.Fatalf("NewGraph valid = %v, %v; want non-nil, true", g, ok)
	}
	if g.session != 99 || len(g.inputs) != 1 || g.inputs[0] != 42 {
		t.Errorf("graph session=%d inputs=%v, want 99 and [42]", g.session, g.inputs)
	}
}

func TestCopyOutputNilDataReturnsError(t *testing.T) {
	f := &fakeRuntime{output: []float32{1}}
	run := newFakeRun(f, 1)
	run.calls.GetData = func(_, _ uintptr) uintptr {
		run.data = nil
		return 0
	}
	if err := run.CopyOutput(0, make([]float32, 1)); err == nil {
		t.Fatal("CopyOutput with nil data succeeded, want error")
	}
}
