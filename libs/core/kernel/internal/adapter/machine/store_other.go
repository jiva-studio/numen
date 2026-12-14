//go:build !windows

package machine

func getPackagePath() (string, error) { return "", nil }
