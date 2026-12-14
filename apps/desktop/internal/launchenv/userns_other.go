//go:build !linux

package launchenv

// canMakeUserNamespaces reports false: user namespaces are a Linux kernel feature.
func canMakeUserNamespaces() bool { return false }
