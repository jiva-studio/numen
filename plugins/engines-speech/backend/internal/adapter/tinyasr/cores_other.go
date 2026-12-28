//go:build !linux

package tinyasr

func bindToFastCores() (unbind func()) { return func() {} }

func countFastCores() int { return 0 }
