package sharekeys_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/sharekeys"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

func TestShareKeys_WrapRewrapsOnlyTheOpenSharesJustCreated(t *testing.T) {
	rewrap := &syncvaulttest.Rewrap{}
	keys := sharekeys.NewShareKeys(sharekeys.Deps{Shares: &syncvaulttest.SharesReader{}, Rewrap: rewrap, Rotate: nil, Health: syncvaulttest.NewHealth()})
	shares := []share.Root{
		{ID: []byte{1}, Folder: "closed", IsClosed: true, Phase: share.PhaseCreated},
		{ID: []byte{2}, Folder: "active", IsClosed: false, Phase: share.PhaseActive},
		{ID: []byte{3}, Folder: "creating", IsClosed: false, Phase: share.PhaseCreated},
	}

	if err := keys.Wrap(t.Context(), domain.VaultID("vault-1"), shares); err != nil {
		t.Fatalf("Wrap() err = %v", err)
	}
	if len(rewrap.Roots) != 1 || rewrap.Roots[0].Folder != "creating" {
		t.Errorf("rewrapped roots = %+v, want only creating", rewrap.Roots)
	}

	wantErr := errors.New("rewrap failed")
	rewrap.Err = wantErr
	if err := keys.Wrap(t.Context(), domain.VaultID("vault-1"), shares); !errors.Is(err, wantErr) {
		t.Fatalf("Wrap() err = %v, want %v", err, wantErr)
	}
}

type rotationFixture struct {
	shares *syncvaulttest.SharesReader
	rotate *syncvaulttest.Rotate
	health *syncvaulttest.Health
	keys   *sharekeys.ShareKeys
}

func newRotationFixture() *rotationFixture {
	f := &rotationFixture{shares: &syncvaulttest.SharesReader{}, rotate: &syncvaulttest.Rotate{}, health: syncvaulttest.NewHealth()}
	f.keys = sharekeys.NewShareKeys(sharekeys.Deps{Shares: f.shares, Rewrap: &syncvaulttest.Rewrap{}, Rotate: f.rotate, Health: f.health})
	return f
}

func createDueShare(folder string) share.Root {
	return share.Root{Folder: folder, Epoch: 2, Rotation: share.RotationMark{Epoch: 2, IsSet: true}}
}

func TestShareKeys_RotateRotatesOnlyTheDueSharesAndReadsThemAgain(t *testing.T) {
	f := newRotationFixture()
	plans := share.Root{Folder: "Plans", Epoch: 1}
	closed := createDueShare("Travel")
	closed.IsClosed = true
	rotated := share.Root{Folder: "Food", Epoch: 3, Rotation: share.RotationMark{Epoch: 2, IsSet: true}}
	f.shares.Shares = []share.Root{plans, closed, rotated}

	got, err := f.keys.Rotate(t.Context(), "vault-1", []share.Root{plans, closed, createDueShare("Food")})
	if err != nil {
		t.Fatal(err)
	}

	if len(f.rotate.Roots) != 1 || f.rotate.Roots[0].Folder != "Food" {
		t.Errorf("rotated shares = %+v, want Food only", f.rotate.Roots)
	}
	if !reflect.DeepEqual(got, f.shares.Shares) {
		t.Errorf("shares = %+v, want the ones read after the rotation", got)
	}
	if want := []string{healthkey.Create(share.RotationPendingKey, "vault-1")}; !slices.Equal(f.health.Cleared, want) {
		t.Errorf("cleared warnings = %v, want %v", f.health.Cleared, want)
	}
}

func TestShareKeys_RotateReadsNothingWhenNoShareIsDue(t *testing.T) {
	f := newRotationFixture()
	shares := []share.Root{{Folder: "Plans", Epoch: 1}}

	got, err := f.keys.Rotate(t.Context(), "vault-1", shares)

	if err != nil || !reflect.DeepEqual(got, shares) {
		t.Errorf("Rotate = (%+v, %v), want the shares as they are", got, err)
	}
	if f.shares.Calls != 0 || len(f.rotate.Roots) != 0 {
		t.Errorf("%d reads and %d rotations, want none", f.shares.Calls, len(f.rotate.Roots))
	}
}

func TestShareKeys_RotateReturnsTheFoldersThatAreStillDue(t *testing.T) {
	f := newRotationFixture()
	due := []share.Root{createDueShare("Food"), createDueShare("Plans")}
	rotated := createDueShare("Plans")
	rotated.Epoch = 3
	f.shares.Shares = []share.Root{due[0], rotated}

	_, err := f.keys.Rotate(t.Context(), "vault-1", due)

	pending, isPending := errors.AsType[share.RotationPendingError](err)
	if !isPending || !slices.Equal(pending.Folders, []string{"Food"}) {
		t.Errorf("Rotate = %v, want the rotation of Food pending", err)
	}
	if len(f.health.Cleared) != 0 {
		t.Errorf("cleared warnings = %v, want none", f.health.Cleared)
	}
}

func TestShareKeys_RotateReturnsTheErrorOfAStep(t *testing.T) {
	failed := errors.New("the server is not available")
	for name, change := range map[string]func(f *rotationFixture){
		"the rotation":             func(f *rotationFixture) { f.rotate.Err = failed },
		"the read of the shares":   func(f *rotationFixture) { f.shares.Err = failed },
		"the clear of the warning": func(f *rotationFixture) { f.health.ClearErr = failed },
	} {
		t.Run(name, func(t *testing.T) {
			f := newRotationFixture()
			change(f)

			if _, err := f.keys.Rotate(t.Context(), "vault-1", []share.Root{createDueShare("Food")}); !errors.Is(err, failed) {
				t.Errorf("Rotate = %v, want %v", err, failed)
			}
		})
	}
}

func TestShareKeys_RefreshRotatesTheSharesItReads(t *testing.T) {
	f := newRotationFixture()
	f.shares.Shares = []share.Root{createDueShare("Food")}

	_, err := f.keys.Refresh(t.Context(), "vault-1")

	if !errors.Is(err, share.ErrRotationPending) || len(f.rotate.Roots) != 1 || f.rotate.Roots[0].Folder != "Food" {
		t.Errorf("Refresh = %v after the rotations %+v, want Food rotated and pending", err, f.rotate.Roots)
	}

	f.shares.Err = errors.New("the server is not available")
	if _, err := f.keys.Refresh(t.Context(), "vault-1"); !errors.Is(err, f.shares.Err) {
		t.Errorf("Refresh = %v, want %v", err, f.shares.Err)
	}
}
