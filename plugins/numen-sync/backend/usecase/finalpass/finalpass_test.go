package finalpass_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/finalpass"
)

type canceledPass struct{}

func (canceledPass) Flush(context.Context, domain.VaultID) error {
	return fmt.Errorf("pass: %w", ports.ErrPassCanceled)
}

func TestFinalPass_ShowsNoFailureForAPassThatAStopOfTheVaultCanceled(t *testing.T) {
	t.Parallel()
	host := storetest.NewHost("notes")
	links := hoststore.NewLinks(hoststore.New(host))
	if err := links.WriteLink(t.Context(), "notes", vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	uc := finalpass.NewFinalPass(finalpass.Deps{
		Pass: canceledPass{}, Host: host, State: links, Clock: clock.System{}, IsUnreachable: func(error) bool { return false },
	})

	if err := uc.Execute(t.Context()); err != nil {
		t.Errorf("Execute() = %v, want no failure for a canceled pass", err)
	}
}

type hangingPass struct{ started chan struct{} }

func (p hangingPass) Flush(ctx context.Context, _ domain.VaultID) error {
	close(p.started)
	<-ctx.Done()
	return ctx.Err()
}

type graceClock struct {
	clock.System
	started chan struct{}
	waits   []time.Duration
}

func (c *graceClock) Wait(_ context.Context, d time.Duration) error {
	<-c.started
	c.waits = append(c.waits, d)
	return nil
}

func TestFinalPass_EndsWithoutAFailureWhenAPassIsStillRunningAfterTheGrace(t *testing.T) {
	t.Parallel()
	host := storetest.NewHost("notes")
	links := hoststore.NewLinks(hoststore.New(host))
	if err := links.WriteLink(t.Context(), "notes", vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	grace := &graceClock{started: started}
	uc := finalpass.NewFinalPass(finalpass.Deps{
		Pass: hangingPass{started: started}, Host: host, State: links, Clock: grace, IsUnreachable: func(error) bool { return false },
	})

	if err := uc.Execute(t.Context()); err != nil {
		t.Errorf("Execute() = %v, want no failure for a pass the grace stopped", err)
	}
	if !slices.Equal(grace.waits, []time.Duration{finalpass.Grace}) {
		t.Errorf("waits = %v, want one of %v", grace.waits, finalpass.Grace)
	}
}
