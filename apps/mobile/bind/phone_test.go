package bind_test

import (
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/bind"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func TestAPhoneIsListedUnderTheNameThePlatformGaveIt(t *testing.T) {
	core := bind.NewCore()
	core.SetKeyVault(newMemoryKeyVault())
	core.SetDeviceName("Google Pixel 8")
	dir := t.TempDir()
	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	p := &phone{core: core, dir: dir, port: port}
	t.Cleanup(func() {
		http.DefaultClient.CloseIdleConnections()
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})

	created := p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": p.generateWords(t)})

	if got := asMap(t, created["identity"])["deviceName"]; got != "Google Pixel 8" {
		t.Errorf("the identity of the phone names the device %v, want %q", got, "Google Pixel 8")
	}
}

// Before the phone has an identity the sync plugin does not start, and a phone that leaves the screen or comes back has
// nothing to tell it.
func TestAPhoneWithNoIdentityFollowsTheScreenWithoutAFailure(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	if err := p.core.Suspend(); err != nil {
		t.Errorf("Suspend() with no identity = %v, want nil", err)
	}
	if err := p.core.Resume(); err != nil {
		t.Errorf("Resume() with no identity = %v, want nil", err)
	}
}
