package modelcalls_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	modelcalldomain "github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
)

func TestACanceledWaitingCallKeepsTheOrderOfTheOtherWaitingCalls(t *testing.T) {
	s := newQueueSetup(t, 1)
	s.world.Provider.Block(addressLimited)
	running := s.complete(t.Context(), consumerID, "running", modelcalldomain.PriorityBackground)
	s.awaitEntered(t)
	ctx, cancel := context.WithCancel(t.Context())
	canceled := s.complete(ctx, consumerID, "canceled", modelcalldomain.PriorityInteractive)
	s.world.Waits.AwaitCount(t, 1)
	interactive := s.complete(t.Context(), consumerID, "interactive", modelcalldomain.PriorityInteractive)
	s.world.Waits.AwaitCount(t, 2)
	background := s.complete(t.Context(), consumerID, "background", modelcalldomain.PriorityBackground)
	s.world.Waits.AwaitCount(t, 3)

	cancel()

	if err := awaitDone(t, canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	s.world.Waits.AwaitCount(t, 2)
	s.world.Provider.Release(addressLimited)
	s.awaitEntered(t)
	s.world.Provider.Release(addressLimited)
	s.awaitEntered(t)
	s.world.Provider.ReleaseCalls(addressLimited)
	for _, one := range []<-chan error{running, interactive, background} {
		if err := awaitDone(t, one); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := s.texts(), []string{"running", "interactive", "background"}; !slices.Equal(got, want) {
		t.Errorf("provider received %v, want %v", got, want)
	}
}
