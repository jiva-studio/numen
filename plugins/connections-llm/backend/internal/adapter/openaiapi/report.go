package openaiapi

import (
	"fmt"
	"os"
)

// ReportListError writes a failure to refresh or keep a list of models to stderr; the list kept before is
// still answered.
func ReportListError(err error) {
	fmt.Fprintf(os.Stderr, "list models: %v\n", err)
}

// ReportLogError writes a failure to record a diagnostic to stderr.
func ReportLogError() {
	fmt.Fprintln(os.Stderr, "connection request log could not be written")
}
