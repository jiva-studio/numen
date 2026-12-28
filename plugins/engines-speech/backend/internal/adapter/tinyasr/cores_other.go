//go:build !linux

package tinyasr

func bindToFastCores() {}

func countFastCores() int { return 0 }
