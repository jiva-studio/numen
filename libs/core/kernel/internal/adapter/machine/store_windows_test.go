package machine

import "testing"

func TestGetPackagePathIsEmptyForAProcessWithoutAPackage(t *testing.T) {
	got, err := getPackagePath()
	if err != nil || got != "" {
		t.Errorf("getPackagePath = %q, %v; want no package", got, err)
	}
}
