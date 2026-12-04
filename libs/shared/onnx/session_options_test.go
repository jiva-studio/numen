package onnx

import "testing"

func TestAFailedGraphOptimizationLevelReleasesItsStatus(t *testing.T) {
	const failed uintptr = 0xbad
	var released []uintptr
	setLevel := func(uintptr, uint32) uintptr { return failed }

	err := applyGraphOptimizationLevel(setLevel, func(status uintptr) { released = append(released, status) }, 1, 99)

	if err == nil || len(released) != 1 || released[0] != failed {
		t.Fatalf("err = %v, released statuses = %v, want an error and status %#x released once", err, released, failed)
	}
}
