// Package requestid names the calls of the Compute server with random ids.
package requestid

import "crypto/rand"

// Random makes ids of 122 random bits.
type Random struct{}

// NewRequestID returns a new random id.
func (Random) NewRequestID() string { return rand.Text() }
