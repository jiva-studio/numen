// Package desktophost provides the host lifecycle helpers shared by desktop window binaries.
package desktophost

import (
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/crashfile"
)

// RecordCrashes routes process crashes to a file beside indexPath.
func RecordCrashes(indexPath, appName string, out io.Writer) {
	if err := crashfile.NewBesideIndex(indexPath).SetAsCrashOutput(); err != nil {
		// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
		if _, writeErr := fmt.Fprintln(out, appName+":", err); writeErr != nil {
			return
		}
	}
}
