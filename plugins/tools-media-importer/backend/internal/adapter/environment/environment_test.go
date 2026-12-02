package environment

import "testing"

func TestIsMockModel(t *testing.T) {
	t.Setenv(MockModelVariable, "")
	if IsMockModel() {
		t.Error("IsMockModel() = true for empty env, want false")
	}
	t.Setenv(MockModelVariable, "false")
	if IsMockModel() {
		t.Error("IsMockModel() = true for false, want false")
	}
	t.Setenv(MockModelVariable, "true")
	if !IsMockModel() {
		t.Error("IsMockModel() = false for true, want true")
	}
}
