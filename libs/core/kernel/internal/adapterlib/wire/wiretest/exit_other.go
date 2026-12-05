//go:build !windows

package wiretest

func isReleased(error) bool {
	return false
}

func isTerminated(error) bool {
	return false
}
