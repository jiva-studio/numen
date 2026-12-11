package plugin_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestAPluginStartedForAQuestionStopsWhenTheQuestionEnds(t *testing.T) {
	host := newAtlasHost(t, testsupport.NewClock(), 0)
	if _, err := host.Management.Activation.EnsureActiveForQuestion(t.Context(), atlasPlugin, getTestHolder()); err != nil {
		t.Fatal(err)
	}
	if state := supervisorOf(host.Management, atlasPlugin).GetState(); state != lifecycle.StateActive {
		t.Fatalf("state while the question is open = %v, want active", state)
	}

	host.Management.Activation.ReleaseQuestion(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())

	wiretest.WaitUntil(t, "the plugin asked only a question to stop", func() bool {
		return supervisorOf(host.Management, atlasPlugin).GetState() == lifecycle.StateDormant
	})
}
