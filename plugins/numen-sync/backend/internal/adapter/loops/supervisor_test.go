package loops_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/loops"
)

func TestSupervisor_GetAnswersWhileConfigureWaitsForTheOldLoopsToStop(t *testing.T) {
	stopping := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	supervisor := loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (string, map[string]func(context.Context) error) {
		return addresses.Sync, map[string]func(context.Context) error{"slow": func(ctx context.Context) error {
			<-ctx.Done()
			once.Do(func() { close(stopping) })
			<-release
			return nil
		}}
	})
	supervisor.Configure(getAddresses("first"), "")
	configured := make(chan struct{})
	go func() {
		supervisor.Configure(getAddresses("second"), "")
		close(configured)
	}()
	<-stopping

	got := make(chan string, 1)
	go func() {
		value, _ := supervisor.Get()
		got <- value
	}()

	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Error("Get was blocked by a Configure that waits for loops to stop")
	}
	close(release)
	<-configured
	supervisor.Stop()
}

func TestSupervisor_GetAnswersWhileTheSessionIsBeingBuilt(t *testing.T) {
	building := make(chan struct{})
	release := make(chan struct{})
	supervisor := loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (string, map[string]func(context.Context) error) {
		close(building)
		<-release
		return addresses.Sync, nil
	})
	configured := make(chan struct{})
	go func() {
		supervisor.Configure(getAddresses("first"), "")
		close(configured)
	}()
	<-building

	got := make(chan bool, 1)
	go func() {
		_, isStarted := supervisor.Get()
		got <- isStarted
	}()

	select {
	case isStarted := <-got:
		if isStarted {
			t.Error("a session that is still built was reported as started")
		}
	case <-time.After(2 * time.Second):
		t.Error("Get was blocked by a Configure that builds the session")
	}
	close(release)
	<-configured
	supervisor.Stop()
}

func TestSupervisor_GetReportsNoSessionWhileTheLoopsStop(t *testing.T) {
	stopping := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	supervisor := loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (string, map[string]func(context.Context) error) {
		return addresses.Sync, map[string]func(context.Context) error{"slow": func(ctx context.Context) error {
			<-ctx.Done()
			once.Do(func() { close(stopping) })
			<-release
			return nil
		}}
	})
	supervisor.Configure(getAddresses("first"), "")
	stopped := make(chan struct{})
	go func() {
		supervisor.Stop()
		close(stopped)
	}()
	<-stopping

	_, isStarted := supervisor.Get()

	if isStarted {
		t.Error("Get returned the session whose loops are being stopped")
	}
	close(release)
	<-stopped
}

func TestSupervisor_ConfigureStartsTheSessionAgainWhenOnlyTheOptionsChange(t *testing.T) {
	var starts atomic.Int64
	supervisor := loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (string, map[string]func(context.Context) error) {
		starts.Add(1)
		return addresses.Sync, nil
	})
	t.Cleanup(supervisor.Stop)

	supervisor.Configure(getAddresses("first"), "a")
	supervisor.Configure(getAddresses("first"), "a")
	supervisor.Configure(getAddresses("first"), "b")

	if got := starts.Load(); got != 2 {
		t.Errorf("the session was built %d times, want 2: once for each options value", got)
	}
}

func getAddresses(sync string) loops.Addresses {
	return loops.Addresses{Sync: sync, SignIn: "https://account.example.test"}
}

func TestSupervisor_ConfigureStartsTheSessionAgainWhenOnlyTheSignInAddressChanges(t *testing.T) {
	var signIns []string
	var mu sync.Mutex
	supervisor := loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (string, map[string]func(context.Context) error) {
		mu.Lock()
		defer mu.Unlock()
		signIns = append(signIns, addresses.SignIn)
		return addresses.Sync, nil
	})
	t.Cleanup(supervisor.Stop)

	supervisor.Configure(loops.Addresses{Sync: "https://sync.example.test", SignIn: "https://account.example.test"}, "")
	supervisor.Configure(loops.Addresses{Sync: "https://sync.example.test", SignIn: "https://account.example.test"}, "")
	supervisor.Configure(loops.Addresses{Sync: "https://sync.example.test", SignIn: "https://sign-in.example.test"}, "")

	mu.Lock()
	defer mu.Unlock()
	if len(signIns) != 2 || signIns[1] != "https://sign-in.example.test" {
		t.Errorf("the session was built for the sign-in addresses %v, want once more for the new one", signIns)
	}
}

func TestSupervisor_ConfigureRunsNoSessionWithoutTheSignInAddress(t *testing.T) {
	var starts atomic.Int64
	supervisor := loops.NewSupervisor(func(_ context.Context, addresses loops.Addresses) (string, map[string]func(context.Context) error) {
		starts.Add(1)
		return addresses.Sync, nil
	})
	t.Cleanup(supervisor.Stop)

	supervisor.Configure(loops.Addresses{Sync: "https://sync.example.test", SignIn: ""}, "")

	if _, isStarted := supervisor.Get(); isStarted || starts.Load() != 0 {
		t.Errorf("a session ran without a sign-in address (%d builds)", starts.Load())
	}
}
