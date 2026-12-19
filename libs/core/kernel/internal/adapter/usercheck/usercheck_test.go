//go:build (darwin && !ios) || windows

package usercheck_test

import (
	"context"
	"errors"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/usercheck"
)

func TestCheckUserFailsForAnEndedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := usercheck.New().CheckUser(ctx, "show the recovery words of your identity")
	if !errors.Is(err, identitydomain.ErrUserCheckFailed) {
		t.Errorf("error = %v, want ErrUserCheckFailed", err)
	}
}

// TestCheckUserAnswersWhenTheContextEnds asks the system for the check and ends the request before anyone
// answers: the check closes and answers, or the machine has no check and passes.
func TestCheckUserAnswersWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	err := usercheck.New().CheckUser(ctx, "show the recovery words of your identity")
	if err != nil && !errors.Is(err, identitydomain.ErrUserCheckFailed) {
		t.Errorf("error = %v, want nil or ErrUserCheckFailed", err)
	}
}
