// Package machine reads what the machine gives the process.
package machine

import "runtime"

// GetCores returns how many processors the process may use at once.
func GetCores() int {
	return runtime.GOMAXPROCS(0)
}
