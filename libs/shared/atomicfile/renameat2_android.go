//go:build cgo

package atomicfile

// #include <android/api-level.h>
import "C"

func isRenameat2Allowed() bool {
	// The seccomp filter of Android before API level 30 kills an app that calls renameat2.
	return C.android_get_device_api_level() >= 30
}
