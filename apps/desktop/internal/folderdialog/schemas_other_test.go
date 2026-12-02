//go:build !linux

package folderdialog

import "testing"

func TestSchemasOther(t *testing.T) {
	if err := SetSchemasDir(); err != nil {
		t.Errorf("SetSchemasDir() = %v, want nil", err)
	}
	if !hasSchemas() {
		t.Error("hasSchemas() = false, want true")
	}
}
