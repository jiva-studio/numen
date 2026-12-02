//go:build !linux

package app

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestWebkitOtherStubs(t *testing.T) {
	applyWebviewEnvironment(container.Config{})
	enableMediaCapture(nil)
}
