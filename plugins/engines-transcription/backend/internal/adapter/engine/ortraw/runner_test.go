package ortraw

import (
	"slices"
	"strings"
	"testing"
	"unsafe"
)

// A status of zero reports no error.
func TestCheckStatusZeroIsNil(t *testing.T) {
	if err := NewRunner().checkStatus(0); err != nil {
		t.Errorf("checkStatus(0) = %v, want nil", err)
	}
}

func TestOrtAPITableLayout(t *testing.T) {
	var table ortAPITable
	if got := unsafe.Offsetof(table.Run); got != 72 {
		t.Errorf("Offsetof(Run) = %d, want 72", got)
	}
	if got := unsafe.Offsetof(table.GetTensorMutableData); got != 408 {
		t.Errorf("Offsetof(GetTensorMutableData) = %d, want 408", got)
	}
	if got := unsafe.Offsetof(table.ReleaseStatus); got != 744 {
		t.Errorf("Offsetof(ReleaseStatus) = %d, want 744", got)
	}
	if got := unsafe.Offsetof(table.ReleaseValue); got != 768 {
		t.Errorf("Offsetof(ReleaseValue) = %d, want 768", got)
	}
	if got := unsafe.Sizeof(table); got != 776 {
		t.Errorf("Sizeof(table) = %d, want 776", got)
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
