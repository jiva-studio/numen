package plugin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// runningPlugin is a plugin that the test host treats as running.
type runningPlugin struct {
	token string
	perms []string
}

func newRunningTestHost(t *testing.T, plugins map[string]runningPlugin) *pluginhost.Host {
	t.Helper()
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	for id, one := range plugins {
		sup := lifecycle.New(nil)
		sup.Permissions.Set(one.perms)
		putSupervisor(host.Management, id, sup)
		putEndpoint(host.Management, id, transport.Endpoint{Host: "127.0.0.1", Port: 1, Token: one.token})
	}
	return host
}

// The host names a running plugin by the token it was launched with.
func TestHost_GetPluginIDByToken(t *testing.T) {
	host := newRunningTestHost(t, map[string]runningPlugin{
		"md.numen.a": {"token-a", []string{manifest.PermissionIndexRead}},
		"md.numen.b": {"token-b", nil},
		"md.numen.c": {"", nil},
	})

	for token, want := range map[string]string{"token-a": "md.numen.a", "token-b": "md.numen.b"} {
		if got, found := host.Management.Activation.GetPluginIDByToken(token); !found || got != want {
			t.Errorf("token %q names %q, %v; want %q", token, got, found, want)
		}
	}
	for _, token := range []string{"", "token-", "token-ab", "other"} {
		if got, found := host.Management.Activation.GetPluginIDByToken(token); found {
			t.Errorf("token %q names %q", token, got)
		}
	}
	if err := host.Management.Activation.CheckPluginPermission("md.numen.b", manifest.PermissionIndexRead); !errors.Is(err, plugindomain.ErrPermissionDenied) {
		t.Errorf("a plugin without the permission was allowed: %v", err)
	}
	if err := host.Management.Activation.CheckPluginPermission("md.numen.a", manifest.PermissionIndexRead); err != nil {
		t.Errorf("a plugin with the permission failed: %v", err)
	}
}
