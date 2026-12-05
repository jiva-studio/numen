//go:build numen_debug

package process

import "strings"

// testEnvPrefix starts the variables tests set for the hooks of a plugin process.
const testEnvPrefix = "NUMEN_TEST_"

func isTestEnv(upper string) bool { return strings.HasPrefix(upper, testEnvPrefix) }
