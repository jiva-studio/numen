package hostsettings_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/hostsettings"
)

func TestApplyReplacesBothAddresses(t *testing.T) {
	var store hostsettings.Store
	store.Apply(map[string]string{hostsettings.SettingServer: "https://compute.example.org", hostsettings.SettingSignInServer: "https://sync.example.org"})

	store.Apply(map[string]string{hostsettings.SettingServer: "http://127.0.0.1:8443"})

	if store.GetServer() != "http://127.0.0.1:8443" || store.GetSignInServer() != "" {
		t.Errorf("addresses %q and %q, want only the server the host sent last", store.GetServer(), store.GetSignInServer())
	}
}
