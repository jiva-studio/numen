//go:build !((darwin && !ios) || windows)

package container

import "github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"

func getUserCheck() identity.UserCheck {
	// Linux has no check of the system, and the phone asks its screen lock in its window.
	return nil
}
