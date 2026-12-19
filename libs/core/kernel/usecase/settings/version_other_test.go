//go:build !windows

package settings_test

import "os"

func readFileSharingDelete(path string) ([]byte, error) { return os.ReadFile(path) }
