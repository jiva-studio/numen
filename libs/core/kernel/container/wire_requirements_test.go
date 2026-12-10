package container

import (
	"testing"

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
	management, supervision := NewPluginRoles(GetClock(res), "md.numen.test")
	requiring := manifest.Backend{Requires: []string{manifest.RequirementIdentity}}

	presence := OpenPluginAccount(res, management, supervision)
	t.Cleanup(presence.Close)
	presence.Follow(t.Context())

	if unmet := management.Requirements.GetUnmet(requiring); unmet != "" {
		t.Fatalf("after the first publication %q is unmet, want the identity present", unmet)
	}
	if supervision.Account == nil {
		t.Fatal("the plugin processes were given no account")
	}
	SetKeys(res, memoryKeys{})
	GetIdentityProgress(res).NotifyChange()
	testsupport.WaitFor(t, func() bool { return management.Requirements.GetUnmet(requiring) == manifest.RequirementIdentity })
}

func TestStopPlugins_StopsPresencePublications(t *testing.T) {
	t.Parallel()
	res := NewResources()
	SetKeys(res, memoryKeys{"identity": "record"})
	res.Stores.Chains = &memoryChain{}
	management, supervision := NewPluginRoles(GetClock(res), "md.numen.test")
	requiring := manifest.Backend{Requires: []string{manifest.RequirementIdentity}}

	OpenPluginAccount(res, management, supervision).Follow(t.Context())
	exec, _, _ := CreatePluginHost(management, supervision)

	if err := StopPlugins(exec.Watch, t.Context()); err != nil {
		t.Fatalf("StopPlugins() error = %v", err)
	}

	SetKeys(res, memoryKeys{})
	GetIdentityProgress(res).NotifyChange()
	if unmet := management.Requirements.GetUnmet(requiring); unmet != "" {
		t.Fatalf("presence changed after StopPlugins: unmet = %q, want empty", unmet)
	}
}
