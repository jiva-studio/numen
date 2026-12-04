package manifest

import (
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ErrInvalidFrame is a frame origin that is not an https origin.
var ErrInvalidFrame = errors.New("invalid frame origin")

// FrameOrigins are the origins a plugin shows in frames.
type FrameOrigins []string

// ListIssues returns an error for each origin that is not an https origin.
func (f FrameOrigins) ListIssues() []error {
	var issues []error
	for _, origin := range f {
		if !domain.IsHTTPSOrigin(origin) {
			issues = append(issues, fmt.Errorf("%w: %q is not https://host", ErrInvalidFrame, origin))
		}
	}
	return issues
}
