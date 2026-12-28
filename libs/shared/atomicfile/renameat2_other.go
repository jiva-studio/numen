//go:build linux && !(android && cgo)

package atomicfile

import "runtime"

func isRenameat2Allowed() bool { return runtime.GOOS != "android" }
