//go:build !linux

package launchenv

func canMakeUserNamespaces() bool { return false }
