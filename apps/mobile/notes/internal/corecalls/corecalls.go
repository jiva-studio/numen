// Package corecalls lists the calls of the core the window of the phone may make. calls.json holds a decision for every
// call of the core: allowed, refused, or refused with its whole service. The window
// has its calls in ui/src/shared/api/coreCalls.json, which the types of its clients are made from; a test holds the two
// files the same.
package corecalls

import (
	_ "embed"
	"encoding/json"
)

//go:embed calls.json
var callsJSON []byte

// CallSet holds calls of the core: the full name of a service, and the names of its calls.
type CallSet map[string]map[string]bool

// ReadAllowed returns the calls the window may make.
func ReadAllowed() (CallSet, error) {
	var decisions struct {
		Allowed CallSet `json:"allowed"`
	}
	err := json.Unmarshal(callsJSON, &decisions)
	return decisions.Allowed, err
}
