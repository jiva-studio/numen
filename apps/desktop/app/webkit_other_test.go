//go:build !linux

package app

import "testing"

func TestWebkitOtherStubs(t *testing.T) {
	enableMediaCapture(nil)
}
