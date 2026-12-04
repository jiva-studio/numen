// Package lifecyclewire answers Suspend and Resume, which the application calls when it leaves the screen and when it
// returns to the screen.
package lifecyclewire

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
)

var errNoLifecycle = errors.New("the sync does not follow the screen")

// Lifecycle answers Suspend and Resume, which fail until Use gives them the lifecycle of the sync.
type Lifecycle struct{ life *lifecycle.Lifecycle }

// New returns the methods with no lifecycle.
func New() *Lifecycle { return &Lifecycle{life: nil} }

// Use sets what Suspend and Resume start and stop.
func (l *Lifecycle) Use(life *lifecycle.Lifecycle) { l.life = life }

// Suspend stops the sync as the application leaves the screen, after one last pass.
func (l *Lifecycle) Suspend(ctx context.Context, _ api.SuspendRequest) (api.SuspendResponse, error) {
	if l.life == nil {
		return api.SuspendResponse{}, errNoLifecycle
	}
	return api.SuspendResponse{}, l.life.Suspend(ctx)
}

// Resume starts the sync as the application comes to the screen.
func (l *Lifecycle) Resume(ctx context.Context, _ api.ResumeRequest) (api.ResumeResponse, error) {
	if l.life == nil {
		return api.ResumeResponse{}, errNoLifecycle
	}
	return api.ResumeResponse{}, l.life.Resume(ctx)
}
