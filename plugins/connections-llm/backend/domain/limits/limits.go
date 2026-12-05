// Package limits decides how long a request to a service may take. The limit is the setting of the
// plugin, else a default of the operation. The first request to a model of an OpenAI-compatible
// server has a long limit, because a local server loads the model while it answers.
package limits

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	settingRequestTimeout = "requestTimeout"

	// typeCompatible is the connection type of a server the person runs, which loads a model on its first
	// request; operationComplete is the operation with the longest default limit.
	typeCompatible    = "openai-compatible"
	operationComplete = "complete"

	// DefaultCompleteLimit is how long a completion waits where the setting holds no value.
	DefaultCompleteLimit = 120 * time.Second
	// DefaultOtherLimit is how long any other operation waits where the setting holds no value.
	DefaultOtherLimit = 60 * time.Second
	// FirstRequestLimit bounds the first request to an OpenAI-compatible model.
	FirstRequestLimit = 10 * time.Minute
)

// ParseTimeout reads the request timeout of the settings of the plugin. A request timeout that is not a
// positive number in seconds is zero, which leaves the default of the operation.
func ParseTimeout(values map[string]string) time.Duration {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(values[settingRequestTimeout]), 64)
	if err == nil && seconds > 0 && !math.IsInf(seconds, 0) && seconds < float64(math.MaxInt64/int64(time.Second)) {
		return time.Duration(seconds * float64(time.Second))
	}
	return 0
}

// GetLimit returns how long a request of the operation to a model of the connection type may take,
// given the request timeout of the settings and whether the model has answered before.
func GetLimit(timeout time.Duration, typeID, op string, isServed bool) time.Duration {
	if typeID == typeCompatible && !isServed {
		return FirstRequestLimit
	}
	if timeout > 0 {
		return timeout
	}
	if op == operationComplete {
		return DefaultCompleteLimit
	}
	return DefaultOtherLimit
}

// GetServedKey names the model at the address among the models that have answered.
func GetServedKey(address, model string) string {
	return address + "\x00" + model
}
