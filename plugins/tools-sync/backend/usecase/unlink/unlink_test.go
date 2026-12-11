package unlink_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
)

func TestStopSyncing_WaitsForTheHolderOfTheVaultBeforeForgettingIt(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "first", nil)
	state := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	unlock, err := state.LockVault(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	stop := unlink.NewStopSync(unlink.Deps{Links: state, Forget: state, Vaults: nil, Cloud: nil, Locker: state, Errors: nil})
	done := make(chan error, 1)
	go func() { done <- stop.Execute(t.Context(), id, false) }()

	select {
	case err := <-done:
		t.Fatalf("stopped while another pass holds the vault: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if _, err := state.ReadLink(t.Context(), id); err != nil {
		t.Fatalf("link forgotten under a holder: %v", err)
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStopSyncing_CancelsTheRunningPassBeforeForgettingTheVault(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "first", nil)
	state := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	passCtx, unlockPass, err := state.LockPass(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	passExited := make(chan error, 1)
	go func() {
		<-passCtx.Done()
		cause := context.Cause(passCtx)
		unlockPass()
		passExited <- cause
	}()

	stop := unlink.NewStopSync(unlink.Deps{Links: state, Forget: state, Vaults: nil, Cloud: nil, Locker: state, Errors: nil})
	if err := stop.Execute(t.Context(), id, false); err != nil {
		t.Fatalf("StopSync.Execute() err = %v", err)
	}
	if cause := <-passExited; !errors.Is(cause, ports.ErrPassCanceled) {
		t.Errorf("pass cancel cause = %v, want ErrPassCanceled", cause)
	}
	if _, err := state.ReadLink(t.Context(), id); !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("ReadLink after stop = %v, want ErrNotConnected", err)
	}
}

func TestLeave_CancelsTheRunningPassBeforeLeavingTheShare(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "first", nil)
	state := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00", Kind: vaultlink.KindReceived}); err != nil {
		t.Fatal(err)
	}
	passCtx, unlockPass, err := state.LockPass(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	passExited := make(chan error, 1)
	go func() {
		<-passCtx.Done()
		cause := context.Cause(passCtx)
		unlockPass()
		passExited <- cause
	}()

	vaults := &recordingVaults{}
	leave := unlink.NewLeave(unlink.Deps{Links: state, Forget: state, Vaults: vaults, Cloud: nil, Locker: state, Errors: nil})
	if err := leave.Execute(t.Context(), id); err != nil {
		t.Fatalf("Leave.Execute() err = %v", err)
	}
	if cause := <-passExited; !errors.Is(cause, ports.ErrPassCanceled) {
		t.Errorf("pass cancel cause = %v, want ErrPassCanceled", cause)
	}
	if !vaults.called || vaults.removed != id {
		t.Errorf("RemoveVault = (%v, %q), want (true, %q)", vaults.called, vaults.removed, id)
	}
}

type refusingVaults struct{ ports.VaultList }

func (refusingVaults) RemoveVault(context.Context, domain.VaultID) (string, error) {
	return "", errors.New("the host refuses")
}

func TestLeave_RestoresTheLinkFromTheStartWhenTheHostKeepsTheVault(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "first", nil)
	state := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00", Kind: vaultlink.KindReceived, ServerSeq: 7}); err != nil {
		t.Fatal(err)
	}
	leave := unlink.NewLeave(unlink.Deps{Links: state, Forget: state, Vaults: refusingVaults{}, Cloud: nil, Locker: state, Errors: nil})

	if err := leave.Execute(t.Context(), id); err == nil {
		t.Fatal("the refusal of the host was not seen")
	}

	link, err := state.ReadLink(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if link.ServerSeq != 0 {
		t.Errorf("position on the server = %d, want 0: the records of the files were forgotten, so the pull starts over", link.ServerSeq)
	}
}

type stubLocker struct {
	ports.VaultLocker
	err error
}

func (l stubLocker) LockVault(context.Context, domain.VaultID) (func(), error) {
	if l.err != nil {
		return nil, l.err
	}
	return func() {}, nil
}

func (l stubLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return l.LockVault(ctx, id)
}

type stubLinks struct {
	ports.Links
	link vaultlink.Link
	err  error
}

func (l stubLinks) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	return l.link, l.err
}

func (stubLinks) WriteLink(context.Context, domain.VaultID, vaultlink.Link) error {
	return nil
}

type stubForgetter struct {
	err    error
	called bool
}

func (f *stubForgetter) ForgetVault(context.Context, domain.VaultID) error {
	f.called = true
	return f.err
}

type stubCloudDeleter struct {
	err      error
	remoteID string
	held     domain.VaultID
	called   bool
}

func (c *stubCloudDeleter) ExecuteHeld(_ context.Context, remoteID string, held domain.VaultID) error {
	c.called = true
	c.remoteID = remoteID
	c.held = held
	return c.err
}

type recordingVaults struct {
	ports.VaultList
	removed domain.VaultID
	called  bool
}

func (v *recordingVaults) RemoveVault(_ context.Context, id domain.VaultID) (string, error) {
	v.called = true
	v.removed = id
	return "", nil
}

func TestStopSync_ReturnsErrorOnLockReadReceivedAndForgetFailures(t *testing.T) {
	id := domain.VaultID("v1")
	lockErr := errors.New("lock failed")
	readErr := errors.New("read failed")
	forgetErr := errors.New("forget failed")
	cloudErr := errors.New("cloud delete failed")

	t.Run("lock error", func(t *testing.T) {
		stop := unlink.NewStopSync(unlink.Deps{Locker: stubLocker{err: lockErr}})
		if err := stop.Execute(t.Context(), id, false); !errors.Is(err, lockErr) {
			t.Fatalf("err = %v, want %v", err, lockErr)
		}
	})

	t.Run("not connected", func(t *testing.T) {
		stop := unlink.NewStopSync(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{err: vaultlink.ErrNotConnected},
		})
		if err := stop.Execute(t.Context(), id, false); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrNotConnected)
		}
	})

	t.Run("read link error", func(t *testing.T) {
		stop := unlink.NewStopSync(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{err: readErr},
		})
		if err := stop.Execute(t.Context(), id, false); !errors.Is(err, readErr) {
			t.Fatalf("err = %v, want %v", err, readErr)
		}
	})

	t.Run("received vault cannot stop sync", func(t *testing.T) {
		forget := &stubForgetter{}
		stop := unlink.NewStopSync(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{link: vaultlink.Link{RemoteVaultID: "r1", Kind: vaultlink.KindReceived}},
			Forget: forget,
		})
		if err := stop.Execute(t.Context(), id, false); !errors.Is(err, domainshare.ErrReceivedStop) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrReceivedStop)
		}
		if forget.called {
			t.Fatal("ForgetVault should not be called for received vault")
		}
	})

	t.Run("delete cloud copy delegates to cloud deleter", func(t *testing.T) {
		cloud := &stubCloudDeleter{err: cloudErr}
		forget := &stubForgetter{}
		stop := unlink.NewStopSync(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{link: vaultlink.Link{RemoteVaultID: "r1"}},
			Cloud:  cloud,
			Forget: forget,
		})
		if err := stop.Execute(t.Context(), id, true); !errors.Is(err, cloudErr) {
			t.Fatalf("err = %v, want %v", err, cloudErr)
		}
		if !cloud.called || cloud.remoteID != "r1" || cloud.held != id {
			t.Fatalf("cloud call = (%v, %q, %q), want (true, r1, v1)", cloud.called, cloud.remoteID, cloud.held)
		}
		if forget.called {
			t.Fatal("ForgetVault should not be called when deleting cloud copy")
		}
	})

	t.Run("forget error propagates", func(t *testing.T) {
		forget := &stubForgetter{err: forgetErr}
		stop := unlink.NewStopSync(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{link: vaultlink.Link{RemoteVaultID: "r1"}},
			Forget: forget,
		})
		if err := stop.Execute(t.Context(), id, false); !errors.Is(err, forgetErr) {
			t.Fatalf("err = %v, want %v", err, forgetErr)
		}
	})
}

func TestLeave_ReturnsErrorsAndRemovesReceivedVault(t *testing.T) {
	id := domain.VaultID("v1")
	lockErr := errors.New("lock failed")
	readErr := errors.New("read failed")
	forgetErr := errors.New("forget failed")

	t.Run("lock error", func(t *testing.T) {
		leave := unlink.NewLeave(unlink.Deps{Locker: stubLocker{err: lockErr}})
		if err := leave.Execute(t.Context(), id); !errors.Is(err, lockErr) {
			t.Fatalf("err = %v, want %v", err, lockErr)
		}
	})

	t.Run("read link error", func(t *testing.T) {
		leave := unlink.NewLeave(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{err: readErr},
		})
		if err := leave.Execute(t.Context(), id); !errors.Is(err, readErr) {
			t.Fatalf("err = %v, want %v", err, readErr)
		}
	})

	t.Run("not connected returns ErrNotReceived", func(t *testing.T) {
		leave := unlink.NewLeave(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{err: vaultlink.ErrNotConnected},
		})
		if err := leave.Execute(t.Context(), id); !errors.Is(err, domainshare.ErrNotReceived) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrNotReceived)
		}
	})

	t.Run("owned vault returns ErrNotReceived", func(t *testing.T) {
		leave := unlink.NewLeave(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{link: vaultlink.Link{RemoteVaultID: "r1"}},
		})
		if err := leave.Execute(t.Context(), id); !errors.Is(err, domainshare.ErrNotReceived) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrNotReceived)
		}
	})

	t.Run("forget error propagates without removing vault", func(t *testing.T) {
		vaults := &recordingVaults{}
		leave := unlink.NewLeave(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{link: vaultlink.Link{RemoteVaultID: "r1", Kind: vaultlink.KindReceived}},
			Forget: &stubForgetter{err: forgetErr},
			Vaults: vaults,
		})
		if err := leave.Execute(t.Context(), id); !errors.Is(err, forgetErr) {
			t.Fatalf("err = %v, want %v", err, forgetErr)
		}
		if vaults.called {
			t.Fatal("RemoveVault should not be called when ForgetVault fails")
		}
	})

	t.Run("received vault leaves cleanly", func(t *testing.T) {
		forget := &stubForgetter{}
		vaults := &recordingVaults{}
		leave := unlink.NewLeave(unlink.Deps{
			Locker: stubLocker{},
			Links:  stubLinks{link: vaultlink.Link{RemoteVaultID: "r1", Kind: vaultlink.KindReceived}},
			Forget: forget,
			Vaults: vaults,
		})
		if err := leave.Execute(t.Context(), id); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !forget.called || !vaults.called || vaults.removed != id {
			t.Fatalf("forget=%v vaults=(%v, %q), want true and (true, v1)", forget.called, vaults.called, vaults.removed)
		}
	})
}

type acceptingHealth struct{}

func (acceptingHealth) Report(context.Context, health.Item) error { return nil }
func (acceptingHealth) Clear(context.Context, string) error       { return nil }

func TestStopSyncing_ClearsTheErrorsOfTheVault(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "recipes", nil)
	state := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	reports := besthealth.New(acceptingHealth{}, func(string, error) {})
	full := health.Item{Key: healthkey.Create("storage-full", string(id)), Severity: health.Error, Text: "Cloud storage is full", Detail: "", Action: nil}
	if err := reports.Report(t.Context(), full); err != nil {
		t.Fatal(err)
	}
	stop := unlink.NewStopSync(unlink.Deps{Links: state, Forget: state, Vaults: nil, Cloud: nil, Locker: state, Errors: reports})

	if err := stop.Execute(t.Context(), id, false); err != nil {
		t.Fatal(err)
	}

	if text := reports.GetError(); text != "" {
		t.Fatalf("GetError after the vault stopped syncing = %q, want empty", text)
	}
}
