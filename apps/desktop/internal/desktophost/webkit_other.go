//go:build !linux

package desktophost

import "github.com/jiva-studio/numen/libs/core/kernel/container"

// ApplyWebviewEnvironment is a no-op outside Linux.
func ApplyWebviewEnvironment(container.Config, string) {}
