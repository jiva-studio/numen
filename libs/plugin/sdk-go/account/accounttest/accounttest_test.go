package accounttest_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

func TestTwoFakesHoldTwoIdentities(t *testing.T) {
	first := accounttest.NewFake(t, "md.numen.a")
	second := accounttest.NewFake(t, "md.numen.a")

	if first.Public().AccountFingerprint == second.Public().AccountFingerprint {
		t.Error("two fakes have the same account")
	}
}

func TestTheFakeIsAHostAPluginReachesByTheEnvironment(t *testing.T) {
	fake := accounttest.NewFake(t, "md.numen.a")

	vars := fake.BuildVars("token")

	if vars[hostcall.PluginTokenEnv] != "token" || vars[hostcall.HostPortEnv] == "" {
		t.Errorf("vars = %v", vars)
	}
}
