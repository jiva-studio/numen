// Package corecalls lists the calls of the core the window of the phone may make. calls.json holds a decision for every
// call of the core: allowed, refused, or refused with its whole service. The types of the clients of the window are
// made from the same file.
package corecalls

import (
	_ "embed"
	"encoding/json"
)

//go:embed calls.json
var callsJSON []byte

// Allowed holds the calls the window may make: the full name of a service, and the names of its calls.
type Allowed map[string]map[string]bool

// ReadAllowed returns the calls the window may make.
func ReadAllowed() (Allowed, error) {
	var decisions struct {
		Allowed Allowed `json:"allowed"`
	}
	err := json.Unmarshal(callsJSON, &decisions)
	return decisions.Allowed, err
}
