package version

import (
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

const debugTag = "numen_debug"

// GetBuild returns what this binary is: the version the linker wrote, the commit and the build tags the Go
// toolchain recorded, and the system it runs on.
func GetBuild() logs.Build {
	info, _ := debug.ReadBuildInfo()
	return getBuild(info)
}

func getBuild(info *debug.BuildInfo) logs.Build {
	build := logs.Build{Version: version, Commit: "unknown", OS: runtime.GOOS, Arch: runtime.GOARCH, Go: runtime.Version()}
	if info == nil {
		return build
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			build.Commit = setting.Value
		case "vcs.time":
			if committed, err := time.Parse(time.RFC3339, setting.Value); err == nil {
				build.CommittedAt = committed
			}
		case "vcs.modified":
			build.IsModified = setting.Value == "true"
		case "-tags":
			build.IsDebug = slices.Contains(strings.Split(setting.Value, ","), debugTag)
		}
	}
	return build
}
