package machineport

import "io"

// Entropy is the source of random bytes. The domain has no source of
// randomness of its own, so a scenario that mints an identifier or a key
// receives an Entropy, and the composition root binds it to the machine's
// random source.
type Entropy interface {
	io.Reader
}
