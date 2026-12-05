// Package settings reads the settings of the plugin the host hands to its backend.
package settings

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// Values are the settings in force; the zero value holds none.
type Values struct {
	// ExecutablePath is the program the person set, or empty.
	ExecutablePath string
	// RequestTimeout is how long a request of a connection may take, or zero when the setting holds no valid value.
	RequestTimeout time.Duration
}

// Apply returns current with the settings the host sends laid over it. A setting the host does not send keeps its value.
func Apply(current Values, sent map[string]string) Values {
	if execPath, ok := sent["executablePath"]; ok {
		current.ExecutablePath = strings.TrimSpace(execPath)
	}
	if timeout, ok := sent["requestTimeout"]; ok {
		current.RequestTimeout = parseSeconds(timeout)
	}
	return current
}

func parseSeconds(value string) time.Duration {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(seconds) || seconds <= 0 || math.IsInf(seconds, 0) || seconds >= float64(math.MaxInt64/int64(time.Second)) {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}
