//go:build !linux

package desktophost

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestWebkitOtherStub(t *testing.T) {
	ApplyWebviewEnvironment(container.Config{}, "numen")
}
