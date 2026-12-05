// Package settings reads the settings of the plugin the host hands to its backend.
package settings

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// readsHooksSetting is the setting of the plugin that lets the program read the hooks, skills and
// standing instructions of the person.
const readsHooksSetting = "readsHooksAndSkills"

// requestTimeoutSetting is the setting of the plugin that limits a request of a connection, in seconds.
const requestTimeoutSetting = "requestTimeout"

// Values are the settings in force.
type Values struct {
	ExecutablePath string
	MayReadHooks   bool
	RequestTimeout time.Duration
}

// Apply returns current with the settings the host sends laid over it. A setting the host does not send keeps its value.
func Apply(current Values, sent map[string]string) Values {
	if execPath, ok := sent["executablePath"]; ok {
		current.ExecutablePath = strings.TrimSpace(execPath)
	}
	if reads, ok := sent[readsHooksSetting]; ok {
		current.MayReadHooks = reads == "true"
	}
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
