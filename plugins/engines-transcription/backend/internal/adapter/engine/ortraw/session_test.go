package ortraw

import (
	"bytes"
	"slices"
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
