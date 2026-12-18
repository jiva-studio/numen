//go:build !linux

package launchenv

func isDriverLoaded(string) bool { return false }
