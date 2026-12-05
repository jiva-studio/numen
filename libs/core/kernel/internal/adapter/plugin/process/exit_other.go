//go:build unix && !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd

package process

import "errors"

var errExitWaitUnsupported = errors.New("the platform cannot wait for an exit without reaping")

func waitExit(_ int) error {
	return errExitWaitUnsupported
}
