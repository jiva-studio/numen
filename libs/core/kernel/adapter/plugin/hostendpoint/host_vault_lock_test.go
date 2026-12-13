package hostendpoint_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
)

type multiPluginIdentity struct {
	tokens map[string]string
}

func (m multiPluginIdentity) GetPluginIDByToken(token string) (string, bool) {
	id, ok := m.tokens[token]
	return id, ok
}

func (multiPluginIdentity) CheckPluginPermission(string, string) error { return nil }

func (multiPluginIdentity) AcquireOwn(string, string, plugin.Holder) bool { return true }

func (multiPluginIdentity) ReleaseOwn(string, string, plugin.Holder) {}

type twoPluginServer struct {
	disk             *diskVaults
	server           *hostendpoint.Server
	clientA, clientB hostendpoint.HostVaultClient
}

func openTwoPluginVaultServer(t *testing.T) twoPluginServer {
	t.Helper()
	physics := vaulttest.NewVault(t, nil)
	physics.ID, physics.Name = "v1", "Physics"
	chemistry := vaulttest.NewVault(t, nil)
	chemistry.ID, chemistry.Name = "v2", "Chemistry"
	disk := &diskVaults{
		current: &physics,
		vaults:  map[domain.VaultID]domain.Vault{physics.ID: physics, chemistry.ID: chemistry},
		state:   plugin.IndexState{Status: plugin.Indexed},
		moves:   make(chan struct{}, 4),
	}
	access := disk.access(t)
	lent := hostendpoint.NewServices(func() hostendpoint.Lent { return hostendpoint.Lent{Vault: access} })
	identity := multiPluginIdentity{tokens: map[string]string{
		"token-a": "md.numen.a",
		"token-b": "md.numen.b",
	}}
	server := hostendpoint.NewServer(hostendpoint.Address, hostendpoint.Callers{
		Activation: identity,
		Lent:       lent,
	}, hostendpoint.AccountCalls{})
	port, err := server.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	clientA := hostendpoint.NewHostVaultClient(http.DefaultClient, url, connect.WithInterceptors(transport.CreateAuthInterceptor("token-a")))
	clientB := hostendpoint.NewHostVaultClient(http.DefaultClient, url, connect.WithInterceptors(transport.CreateAuthInterceptor("token-b")))
	return twoPluginServer{disk: disk, server: server, clientA: clientA, clientB: clientB}
}

func assertLockHeld(t *testing.T, disk *diskVaults, client hostendpoint.HostVaultClient, vaultID string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	req := connect.NewRequest(&v1.LockVaultRequest{})
	if vaultID != "" {
		req.Header().Set("Numen-Vault", vaultID)
	}
	res, err := client.LockVault(ctx, req)
	if err == nil {
		t.Fatalf("acquired lock %q on vault %q while another plugin holds it", res.Msg.GetLock(), vaultID)
	}
	// The host may still wait for the lock after the call gave up; a wait still running when the holder releases the
	// lock would take it for the caller.
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	deadline := time.After(5 * time.Second)
	for disk.waiting.Load() > 0 {
		select {
		case <-poll.C:
		case <-deadline:
			t.Fatal("the host still waits for the lock the call gave up")
		}
	}
}

func TestUnlockVaultIgnoresAnotherPluginsLock(t *testing.T) {
	opened := openTwoPluginVaultServer(t)
	disk, clientA, clientB := opened.disk, opened.clientA, opened.clientB

	locked, err := clientA.LockVault(t.Context(), connect.NewRequest(&v1.LockVaultRequest{}))
	if err != nil || locked.Msg.GetLock() == "" {
		t.Fatalf("plugin a lock failed: %v (%v)", locked, err)
	}

	if _, err := clientB.UnlockVault(t.Context(), connect.NewRequest(&v1.UnlockVaultRequest{Lock: locked.Msg.GetLock()})); err != nil {
		t.Fatalf("plugin b unlock returned error: %v", err)
	}
	assertLockHeld(t, disk, clientB, "")

	if _, err := clientA.UnlockVault(t.Context(), connect.NewRequest(&v1.UnlockVaultRequest{Lock: locked.Msg.GetLock()})); err != nil {
		t.Fatalf("plugin a unlock failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	reacquired, err := clientB.LockVault(ctx, connect.NewRequest(&v1.LockVaultRequest{}))
	if err != nil || reacquired.Msg.GetLock() == "" || reacquired.Msg.GetLock() == locked.Msg.GetLock() {
		t.Fatalf("plugin b lock after owner release = %v (%v)", reacquired, err)
	}
	if _, err := clientB.UnlockVault(t.Context(), connect.NewRequest(&v1.UnlockVaultRequest{Lock: reacquired.Msg.GetLock()})); err != nil {
		t.Fatalf("plugin b cleanup unlock failed: %v", err)
	}
}

func TestClearPluginReleasesVaultLocksOfStoppedPlugin(t *testing.T) {
	opened := openTwoPluginVaultServer(t)
	disk, server, clientA, clientB := opened.disk, opened.server, opened.clientA, opened.clientB

	lockA, err := clientA.LockVault(t.Context(), connect.NewRequest(&v1.LockVaultRequest{}))
	if err != nil || lockA.Msg.GetLock() == "" {
		t.Fatalf("plugin a lock on v1 failed: %v (%v)", lockA, err)
	}

	reqV2 := connect.NewRequest(&v1.LockVaultRequest{})
	reqV2.Header().Set("Numen-Vault", "v2")
	lockB, err := clientB.LockVault(t.Context(), reqV2)
	if err != nil || lockB.Msg.GetLock() == "" {
		t.Fatalf("plugin b lock on v2 failed: %v (%v)", lockB, err)
	}
	assertLockHeld(t, disk, clientB, "")

	server.ClearPlugin("md.numen.a")

	ctxV1, cancelV1 := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancelV1()
	reacquiredV1, err := clientB.LockVault(ctxV1, connect.NewRequest(&v1.LockVaultRequest{}))
	if err != nil || reacquiredV1.Msg.GetLock() == "" {
		t.Fatalf("plugin b lock on v1 after ClearPlugin = %v (%v)", reacquiredV1, err)
	}
	if _, err := clientB.UnlockVault(t.Context(), connect.NewRequest(&v1.UnlockVaultRequest{Lock: reacquiredV1.Msg.GetLock()})); err != nil {
		t.Fatalf("plugin b unlock on v1 failed: %v", err)
	}

	assertLockHeld(t, disk, clientA, "v2")

	unlockV2 := connect.NewRequest(&v1.UnlockVaultRequest{Lock: lockB.Msg.GetLock()})
	unlockV2.Header().Set("Numen-Vault", "v2")
	if _, err := clientB.UnlockVault(t.Context(), unlockV2); err != nil {
		t.Fatalf("plugin b unlock on v2 failed: %v", err)
	}
	ctxV2, cancelV2 := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancelV2()
	reacquireV2Req := connect.NewRequest(&v1.LockVaultRequest{})
	reacquireV2Req.Header().Set("Numen-Vault", "v2")
	reacquiredV2, err := clientA.LockVault(ctxV2, reacquireV2Req)
	if err != nil || reacquiredV2.Msg.GetLock() == "" {
		t.Fatalf("plugin a lock on v2 after plugin b unlock = %v (%v)", reacquiredV2, err)
	}
}
