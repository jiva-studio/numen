// Package settings reads the settings of the plugin that the connection requests read.
package settings

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const requestTimeoutSetting = "requestTimeout"

// Values are the settings in force; the zero value holds none.
type Values struct {
	// RequestTimeout is how long a request of a connection may take, or zero when the setting holds no valid value.
	RequestTimeout time.Duration
}

// Apply returns current with the settings the host sends laid over it. A setting the host does not send keeps its value.
func Apply(current Values, sent map[string]string) Values {
	if timeout, ok := sent[requestTimeoutSetting]; ok {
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
