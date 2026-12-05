package identity

import "fmt"

// CheckChainLength refuses a chain of the account that is shorter than the longest chain of it this device has held
// (ErrChainOutdated), so a server cannot take the device back to a chain from before a revoke.
func CheckChainLength(length, highest int) error {
	if length < highest {
		return fmt.Errorf("%w: the chain has %d entries and this device has held one with %d", ErrChainOutdated, length, highest)
	}
	return nil
}
