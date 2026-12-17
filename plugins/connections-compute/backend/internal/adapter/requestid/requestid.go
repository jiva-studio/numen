// Package requestid names the calls of the Compute server with random ids.
package requestid

import "crypto/rand"

// Random makes ids with rand.Text, of at least 128 random bits.
type Random struct{}

// NewRequestID returns the 26 base32 characters of rand.Text.
func (Random) NewRequestID() string { return rand.Text() }
