// Package stderr writes the failures of the background work of the plugin to its standard error, which the host
// collects as the log of the plugin.
package stderr

import (
	"fmt"
	"os"
)

// ReportError writes the failure of the work named by what.
func ReportError(what string, err error) {
	if _, writeErr := fmt.Fprintf(os.Stderr, "connections-compute: %s: %v\n", what, err); writeErr != nil {
		return
	}
}
