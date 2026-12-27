package unlink_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/unlink"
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

func TestLeave_CancelsActivePassBeforeRemovingShare(t *testing.T) {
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

type refusingVaults struct{ *recordingVaults }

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
	leave := unlink.NewLeave(unlink.Deps{Links: state, Forget: state, Vaults: refusingVaults{&recordingVaults{}}, Cloud: nil, Locker: state, Errors: nil})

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

func newReceivedVault(t *testing.T) (*hoststore.Links, domain.Vault) {
	t.Helper()
	state, id := newLinkedVault(t, vaultlink.KindReceived)
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00", Kind: vaultlink.KindReceived, ServerSeq: 7}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteRecords(t.Context(), id, []transfer.FileRecord{{Path: "Soup.md"}}); err != nil {
		t.Fatal(err)
	}
	return state, domain.Vault{ID: id, Name: "Food", Path: "/vaults/Food"}
}

func TestLeave_MakesAVaultTheApplicationKeepsAnOrdinaryVault(t *testing.T) {
	for name, one := range map[string]struct {
		isShown bool
		others  []domain.Vault
	}{
		"the vault the window shows": {isShown: true, others: []domain.Vault{{ID: "home", Name: "Home", Path: "/vaults/Home"}}},
		"the only vault":             {isShown: false, others: nil},
	} {
		t.Run(name, func(t *testing.T) {
			state, food := newReceivedVault(t)
			vaults := &recordingVaults{listed: append(one.others, food)}
			if one.isShown {
				vaults.shown = food.ID
			}
			leave := unlink.NewLeave(unlink.Deps{Links: state, Forget: state, Vaults: vaults, Cloud: nil, Locker: state, Errors: nil})

			if err := leave.Execute(t.Context(), food.ID); err != nil {
				t.Fatal(err)
			}

			if _, err := state.ReadLink(t.Context(), food.ID); !errors.Is(err, vaultlink.ErrNotConnected) {
				t.Errorf("ReadLink = %v, want ErrNotConnected", err)
			}
			if want := []string{"Food /vaults/Food"}; !slices.Equal(vaults.added, want) || vaults.called {
				t.Errorf("made ordinary = %v, removed = %v, want %v and nothing removed", vaults.added, vaults.called, want)
			}
		})
	}
}

func TestLeave_LeavesTheShareAsItWasWhenTheShownVaultCannotBeMadeOrdinary(t *testing.T) {
	state, food := newReceivedVault(t)
	addErr := errors.New("the disk is full")
	vaults := &recordingVaults{listed: []domain.Vault{food}, shown: food.ID, addErr: addErr}
	leave := unlink.NewLeave(unlink.Deps{Links: state, Forget: state, Vaults: vaults, Cloud: nil, Locker: state, Errors: nil})

	err := leave.Execute(t.Context(), food.ID)

	if !errors.Is(err, addErr) || !errors.Is(err, domainshare.ErrNotLeft) {
		t.Errorf("err = %v, want %v with %v", err, domainshare.ErrNotLeft, addErr)
	}
	link, linkErr := state.ReadLink(t.Context(), food.ID)
	records, recordsErr := state.ReadRecords(t.Context(), food.ID)
	if linkErr != nil || recordsErr != nil {
		t.Fatal(linkErr, recordsErr)
	}
	if link.ServerSeq != 7 || len(records) != 1 {
		t.Errorf("position = %d with %d records, want 7 with 1: the share was not left", link.ServerSeq, len(records))
	}
}

// refusingForgetter fails while it has an error, and otherwise forgets for real.
type refusingForgetter struct {
	*hoststore.Links
	err error
}

func (f *refusingForgetter) ForgetVault(ctx context.Context, id domain.VaultID) error {
	if f.err != nil {
		return f.err
	}
	return f.Links.ForgetVault(ctx, id)
}

func TestLeave_FinishesASecondTimeWhenTheShownVaultWasMadeOrdinaryAndTheShareWasNotForgotten(t *testing.T) {
	state, food := newReceivedVault(t)
	vaults := &recordingVaults{listed: []domain.Vault{food}, shown: food.ID}
	forget := &refusingForgetter{Links: state, err: errors.New("the disk is full")}
	leave := unlink.NewLeave(unlink.Deps{Links: state, Forget: forget, Vaults: vaults, Cloud: nil, Locker: state, Errors: nil})
	if err := leave.Execute(t.Context(), food.ID); !errors.Is(err, domainshare.ErrNotLeft) {
		t.Fatalf("err = %v, want %v", err, domainshare.ErrNotLeft)
	}
	if link, err := state.ReadLink(t.Context(), food.ID); err != nil || link.Kind != vaultlink.KindReceived {
		t.Fatalf("link = %+v, error = %v, want the share still received", link, err)
	}

	forget.err = nil
	if err := leave.Execute(t.Context(), food.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := state.ReadLink(t.Context(), food.ID); !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("ReadLink = %v, want ErrNotConnected", err)
	}
	if vaults.called {
		t.Error("the shown vault was removed from the list")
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

// recordingVaults is a list of vaults whose window shows the vault shown, or none, and that records what is changed.
type recordingVaults struct {
	listed  []domain.Vault
	shown   domain.VaultID
	addErr  error
	added   []string
	removed domain.VaultID
	called  bool
}

func (v *recordingVaults) GetVault(context.Context) (domain.Vault, error) {
	if v.shown == "" {
		return domain.Vault{}, host.ErrNoVault
	}
	return domain.Vault{ID: v.shown}, nil
}

func (v *recordingVaults) GetVaults(context.Context) ([]domain.Vault, error) { return v.listed, nil }

func (v *recordingVaults) AddVault(_ context.Context, path, name string) (domain.Vault, error) {
	if v.addErr != nil {
		return domain.Vault{}, v.addErr
	}
	v.added = append(v.added, name+" "+path)
	return domain.Vault{Name: name, Path: path}, nil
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
