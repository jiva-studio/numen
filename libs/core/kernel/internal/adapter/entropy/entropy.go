// Package entropy provides the random source of the core, for the composition root.
package entropy

import "crypto/rand"

// System reads the random source of the operating system. The composition root passes it to the packages it
// constructs.
type System struct{}

// Read fills p with cryptographically secure random bytes.
func (System) Read(p []byte) (int, error) {
	return rand.Read(p)
}
