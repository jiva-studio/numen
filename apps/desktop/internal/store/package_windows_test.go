package store

import "testing"

func TestGetPackagePathIsEmptyForAProcessWithoutAPackage(t *testing.T) {
	if got := getPackagePath(); got != "" {
		t.Errorf("getPackagePath = %q, want empty outside a package", got)
	}
}
