//go:build !numen_debug

package process

func isTestEnv(string) bool { return false }
