package logs

import (
	"strconv"
	"time"
)

// startMessage is the message of the entry written once at every start of the application.
const startMessage = "Numen started"

// Build names the binary that runs: its version, the commit it was built from, and the system it was built for.
type Build struct {
	Version     string
	Commit      string
	CommittedAt time.Time
	IsModified  bool
	OS          string
	Arch        string
	Go          string
	IsDebug     bool
}

// CreateStartEntry returns the info entry that names the build at the start of the application.
func CreateStartEntry(build Build) Entry {
	properties := map[string]string{
		"version":     strconv.Quote(build.Version),
		"commit":      strconv.Quote(build.Commit),
		"modified":    strconv.FormatBool(build.IsModified),
		"os":          strconv.Quote(build.OS),
		"arch":        strconv.Quote(build.Arch),
		"go":          strconv.Quote(build.Go),
		"debug_build": strconv.FormatBool(build.IsDebug),
	}
	if !build.CommittedAt.IsZero() {
		properties["commit_time"] = strconv.Quote(build.CommittedAt.UTC().Format(time.RFC3339))
	}
	return Entry{Level: LevelInfo, Source: SourceCore, Message: startMessage, Properties: properties}
}
