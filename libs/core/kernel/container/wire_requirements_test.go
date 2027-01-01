package container

import (
	"context"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// The presence of the identity reaches the plugin host with the first publication, so a discovery that follows it
// finds the requirement met, and a change of the key store reaches it once the progress tells it.
func TestOpenPluginAccount_PublishesThePresenceToThePluginRequirements(t *testing.T) {
	t.Parallel()
	res := NewResources()
	SetKeys(res, memoryKeys{"identity": "record"})
	res.Stores.Chains = &memoryChain{}
	management, supervision := newPluginRoles(GetClock(res), "md.numen.test", "")
	requiring := manifest.Backend{Requires: []manifest.BackendRequirement{{Name: manifest.RequirementIdentity}}}

	presence := openPluginAccount(res, management, supervision)
	t.Cleanup(presence.Close)
	presence.Follow(t.Context())

	if unmet := management.Requirements.GetUnmet(requiring, "call"); unmet != "" {
		t.Fatalf("after the first publication %q is unmet, want the identity present", unmet)
	}
	if supervision.account == nil {
		t.Fatal("the plugin processes were given no account")
	}
	SetKeys(res, memoryKeys{})
	GetIdentityProgress(res).NotifyChange()
	testsupport.WaitFor(t, func() bool {
		return management.Requirements.GetUnmet(requiring, "call") == manifest.RequirementIdentity
	})
}

type blockingKeyStore struct {
	started  chan struct{}
	canceled chan struct{}
	release  chan struct{}
}

func (b *blockingKeyStore) GetKey(ctx context.Context, _ string) (string, error) {
	close(b.started)
	<-ctx.Done()
	close(b.canceled)
	<-b.release
	return "", plugindomain.ErrNoKey
}

func (b *blockingKeyStore) SetKey(context.Context, string, string) error { return nil }
func (b *blockingKeyStore) DeleteKey(context.Context, string) error      { return plugindomain.ErrNoKey }

func TestStopPlugins_StopsPresencePublications(t *testing.T) {
	t.Parallel()
	res := NewResources()
	SetKeys(res, memoryKeys{"identity": "record"})
	res.Stores.Chains = &memoryChain{}
	management, supervision := newPluginRoles(GetClock(res), "md.numen.test", "")

	openPluginAccount(res, management, supervision).Follow(t.Context())
	exec, _, _ := CreatePluginHost(management, supervision)

	blocking := &blockingKeyStore{
		started:  make(chan struct{}),
		canceled: make(chan struct{}),
		release:  make(chan struct{}),
	}
	SetKeys(res, blocking)
	GetIdentityProgress(res).NotifyChange()

	select {
	case <-blocking.started:
	case <-time.After(5 * time.Second):
		t.Fatal("async presence publication did not start")
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- StopPlugins(exec.Watch, t.Context())
	}()

	select {
	case <-blocking.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("StopPlugins() did not cancel in-flight presence publication")
	}

	select {
	case err := <-stopDone:
		t.Fatalf("StopPlugins() returned (%v) before presence publication exited", err)
	default:
	}

	close(blocking.release)
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("StopPlugins() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("StopPlugins() did not return after presence publication exited")
	}
}
