//go:build !android

package tinyasr

func bindToFastCores() {}

func countFastCores() int { return 0 }
