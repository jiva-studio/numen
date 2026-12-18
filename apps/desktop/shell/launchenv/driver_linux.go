//go:build linux

package launchenv

import "os"

func isDriverLoaded(name string) bool {
	info, err := os.Stat("/sys/module/" + name)
	return err == nil && info.IsDir()
}
