package desktophost

import (
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/core/platform"
)

// NewServices returns the plugin services of the window target. Errors of work the core does not stop for are written to
// out under appName.
func NewServices(target, appName, indexPath string, out io.Writer) platform.Installation {
	services := platform.NewPluginServices(target, indexPath)
	services.Resources.ErrorHandler = func(err error) {
		// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
		if _, writeErr := fmt.Fprintln(out, appName+":", err); writeErr != nil {
			return
		}
	}
	return services
}
