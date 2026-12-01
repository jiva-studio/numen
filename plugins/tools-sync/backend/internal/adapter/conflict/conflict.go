// Package conflict settles a file both computers changed.
package conflict

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the resolver needs.
type Deps struct {
	Host ports.Host
}

// Resolver keeps the local bytes of a file in a copy next to it and writes the head over the file.
type Resolver struct{ deps Deps }

// New returns the resolver over the dependencies.
func New(deps Deps) *Resolver { return &Resolver{deps: deps} }
