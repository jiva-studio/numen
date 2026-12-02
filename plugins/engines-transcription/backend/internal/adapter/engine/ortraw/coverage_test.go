package ortraw

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"unsafe"

	ort "github.com/getcharzp/onnxruntime_purego"
)

func TestMakeCNames(t *testing.T) {
	got := MakeCNames("alpha", "beta")
	if len(got) != 2 {
		t.Fatalf("len(MakeCNames) = %d, want 2", len(got))
	}
	if !bytes.Equal(got[0], []byte("alpha\x00")) || !bytes.Equal(got[1], []byte("beta\x00")) {
		t.Errorf("MakeCNames = %q, want NUL-terminated names", got)
	}
}

func TestSessionAndValueHandlesAndNames(t *testing.T) {
	if got := GetSessionHandle(nil); got != 0 {
		t.Errorf("GetSessionHandle(nil) = %d, want 0", got)
	}

	var sess ort.Session
	*(*uintptr)(unsafe.Pointer(&sess)) = 0x1234
	if got := GetSessionHandle(&sess); got != 0x1234 {
		t.Errorf("GetSessionHandle(&sess) = %#x, want 0x1234", got)
	}

	var val ort.Value
	*(*uintptr)(unsafe.Pointer(&val)) = 0x5678
	if got := GetValueHandle(&val); got != 0x5678 {
		t.Errorf("GetValueHandle(&val) = %#x, want 0x5678", got)
	}

	names := GetNames(map[string]*ort.Value{"b": nil, "a": nil})
	slices.Sort(names)
	if !slices.Equal(names, []string{"a", "b"}) {
		t.Errorf("GetNames = %v, want [a b]", names)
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

func TestRunnerGetCallsBindCheckStatusAndObserveRelease(t *testing.T) {
	r := NewRunner()
	if _, ok := r.GetCalls(); ok {
		t.Fatal("unbound Runner.GetCalls() = true, want false")
	}
	if err := r.Bind(""); err == nil {
		t.Fatal("Bind(\"\") succeeded, want error")
	}
	if err := r.Bind("/nonexistent/libonnxruntime.so"); err == nil {
		t.Fatal("Bind(nonexistent) succeeded, want error")
	}

	// ObserveRelease on unbound runner returns no-op restore.
	restoreNoop := r.ObserveRelease(func(uintptr) {})
	restoreNoop()

	// Bind checkStatus, releaseValue, and GetCalls on a populated runner.
	var releasedStatus uintptr
	var releasedValues []uintptr
	var observedValues []uintptr
	msgBytes := []byte("bad tensor\x00")

	r.run = func(_, _, _, _, _, _, _, _ uintptr) uintptr { return 0 }
	r.getTensorMutableData = func(_, _ uintptr) uintptr { return 0 }
	r.releaseValue = func(v uintptr) { releasedValues = append(releasedValues, v) }
	r.releaseStatus = func(s uintptr) { releasedStatus = s }
	r.getErrorCode = func(uintptr) int32 { return 7 }
	r.getErrorMessage = func(uintptr) unsafe.Pointer { return unsafe.Pointer(&msgBytes[0]) }

	// Already-bound runner returns nil immediately from Bind.
	if err := r.Bind(""); err != nil {
		t.Errorf("Bind on already-bound runner = %v, want nil", err)
	}

	calls, ok := r.GetCalls()
	if !ok {
		t.Fatal("bound Runner.GetCalls() = false, want true")
	}
	if err := calls.Check(0); err != nil {
		t.Errorf("Check(0) = %v, want nil", err)
	}
	err := calls.Check(55)
	if err == nil || !strings.Contains(err.Error(), "code 7") || !strings.Contains(err.Error(), "bad tensor") {
		t.Errorf("Check(55) = %v, want code 7 and bad tensor", err)
	}
	if releasedStatus != 55 {
		t.Errorf("releasedStatus = %d, want 55", releasedStatus)
	}

	// Nil message pointer still formats error cleanly.
	r.getErrorMessage = func(uintptr) unsafe.Pointer { return nil }
	errNilMsg := r.checkStatus(56)
	if errNilMsg == nil || !strings.Contains(errNilMsg.Error(), "code 7") {
		t.Errorf("checkStatus(56) with nil msg = %v, want code 7", errNilMsg)
	}
	if releasedStatus != 56 {
		t.Errorf("releasedStatus = %d, want 56", releasedStatus)
	}

	// ObserveRelease intercepts and restore removes it.
	restore := r.ObserveRelease(func(v uintptr) { observedValues = append(observedValues, v) })
	c1, _ := r.GetCalls()
	c1.Release(101)
	restore()
	c2, _ := r.GetCalls()
	c2.Release(102)

	if !slices.Equal(observedValues, []uintptr{101}) {
		t.Errorf("observedValues = %v, want [101]", observedValues)
	}
	if !slices.Equal(releasedValues, []uintptr{101, 102}) {
		t.Errorf("releasedValues = %v, want [101 102]", releasedValues)
	}
}
