package settingswire_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
)

var errInsecure = errors.New("the address is not https")

func newSettings(t *testing.T) (*settingswire.Settings, *healthtest.Host) {
	t.Helper()
	host := healthtest.NewHost(t)
	endpoint, err := hostcall.ReadVars(host.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	checkAddress := func(address string) error {
		if strings.HasPrefix(address, "https://") {
			return nil
		}
		return errInsecure
	}
	return settingswire.New(health.NewClient(endpoint), func(string, error) {}, checkAddress), host
}

func TestReadServerAddressReturnsOnlyAnAddressThatPassesTheCheck(t *testing.T) {
	for _, setting := range []string{settingswire.SettingServer, settingswire.SettingSignInServer} {
		settings, host := newSettings(t)
		if got := settings.ReadServerAddress(setting, "https://sync.example.test"); got != "https://sync.example.test" {
			t.Errorf("ReadServerAddress(%s, https) = %q, want the address", setting, got)
		}
		if got := settings.ReadServerAddress(setting, ""); got != "" || len(host.List()) != 0 {
			t.Errorf("ReadServerAddress(%s, no address) = %q with the items %v, want neither", setting, got, host.List())
		}
		if got := settings.ReadServerAddress(setting, "http://sync.example.test"); got != "" {
			t.Errorf("ReadServerAddress(%s, http) = %q, want none", setting, got)
		}
	}
}

func TestReadServerAddressReportsAnInsecureSignInServerWithItsOwnSetting(t *testing.T) {
	settings, host := newSettings(t)

	got := settings.ReadServerAddress(settingswire.SettingSignInServer, "http://account.example.test")

	if got != "" {
		t.Errorf("address = %q, want none", got)
	}
	items := host.List()
	if len(items) != 1 {
		t.Fatalf("health items = %v, want one", items)
	}
	if items[0].Text != "health.insecureSignInServer" {
		t.Errorf("text = %q, want the sign-in server named", items[0].Text)
	}
	if got := items[0].Params["address"]; got != "http://account.example.test" {
		t.Errorf("address = %q, want the insecure one", got)
	}
	if items[0].Action == nil || items[0].Action.Values["setting"] != settingswire.SettingSignInServer {
		t.Errorf("action = %+v, want the setting of the sign-in server opened", items[0].Action)
	}
}

func TestReadServerAddressClearsOnlyTheItemOfItsOwnSetting(t *testing.T) {
	settings, host := newSettings(t)
	settings.ReadServerAddress(settingswire.SettingServer, "http://sync.example.test")
	settings.ReadServerAddress(settingswire.SettingSignInServer, "http://account.example.test")

	got := settings.ReadServerAddress(settingswire.SettingSignInServer, "https://account.example.test")

	if got != "https://account.example.test" {
		t.Errorf("address = %q, want the https address", got)
	}
	items := host.List()
	if len(items) != 1 || items[0].Text != "health.insecureServer" {
		t.Errorf("health items = %v, want the item of the sync server only", items)
	}
}
