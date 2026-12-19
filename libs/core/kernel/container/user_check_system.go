//go:build (darwin && !ios) || windows

package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/usercheck"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

func getUserCheck() identity.UserCheck { return usercheck.New() }
