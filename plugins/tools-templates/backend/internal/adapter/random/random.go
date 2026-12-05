// Package random makes the identifiers of notes and the random source of templates from the randomness of the machine.
package random

import (
	"crypto/rand"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/ulid"
)

// NewIDs makes the identifiers of notes.
func NewIDs() ulid.Generator { return ulid.NewGenerator(rand.Reader) }

// NewEntropy reads the random source of the machine.
func NewEntropy() io.Reader { return rand.Reader }
