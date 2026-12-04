//go:build !unix && !windows

package vaultwriter

import "os"

func isHardLinked(*os.Root, string) (bool, error) { return false, nil }
