//go:build linux && cgo && !gtk3 && !android && !server && !purego

package desktophost

import "testing"

func TestPageIsDrawnWithoutCompositingWhenTheDmabufRendererIsDisabled(t *testing.T) {
	cases := []struct {
		name  string
		value string
		isSet bool
		want  bool
	}{
		{name: "disabled", value: "1", isSet: true, want: true},
		{name: "set empty", value: "", isSet: true, want: true},
		{name: "set to 0", value: "0", isSet: true, want: false},
		{name: "unset", isSet: false, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(key string) (string, bool) {
				if key != dmabufEnv {
					return "", false
				}
				return tc.value, tc.isSet
			}
			if got := isRenderingWithoutCompositing(lookup); got != tc.want {
				t.Errorf("isRenderingWithoutCompositing with %s=%q (set: %v) = %v, want %v", dmabufEnv, tc.value, tc.isSet, got, tc.want)
			}
		})
	}
}

func TestOverlayScrollbarsAreLeftOnWhenThePageIsComposited(t *testing.T) {
	t.Setenv(dmabufEnv, "0")
	DisableOverlayScrollbars(nil)
}
