package license_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	licenseusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/license"
)

func TestVerifyHandlesExpiredDisabledTransientAndMissingEnvelopes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	expires := now.Add(30 * 24 * time.Hour)

	setup := func(valErr error, valStatus license.Status) (*licenseusecase.Verify, *licenseusecase.Activate, *fakeClock, *fakeChangeHub) {
		t.Helper()
		keys := newFakeKeyStore()
		validator := &fakeValidator{
			activateResult: license.ActivationResult{
				Provider:   "creem",
				InstanceID: "li_1",
				Status:     license.StatusActive,
				ExpiresAt:  &expires,
			},
			validateResult: license.ValidationResult{
				Status:    valStatus,
				ExpiresAt: &expires,
			},
			validateErr: valErr,
		}
		clock := &fakeClock{now: now}
		changes := newFakeChangeHub()
		deps := licenseusecase.NewDeps(
			&fakeDeclarations{plugins: syncPlugins()},
			licenseusecase.NewEnvelopes(keys, fakeCodec{}),
			validator,
			fakeMachine{fingerprint: "fp-1", instanceName: "box"},
			clock,
			changes,
		)
		return licenseusecase.NewVerify(deps), licenseusecase.NewActivate(deps), clock, changes
	}

	// Verify unknown license returns error.
	verifyUC, _, _, _ := setup(nil, license.StatusActive)
	if _, err := verifyUC.Execute(t.Context(), "unknown-id"); err == nil {
		t.Error("Verify(unknown) returned nil error")
	}

	// Verify when no envelope stored returns inactive info without error.
	info, err := verifyUC.Execute(t.Context(), "sync")
	if err != nil || info.HasKey || info.IsActive {
		t.Errorf("Verify(no envelope) = (%+v, %v), want inactive without key", info, err)
	}

	// Verify on ErrExpired marks status expired and notifies change.
	verifyExp, activateExp, clockExp, changesExp := setup(license.ErrExpired, license.StatusExpired)
	if _, err := activateExp.Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "KEY-EXP-1"}); err != nil {
		t.Fatal(err)
	}
	clockExp.set(now.Add(48 * time.Hour))
	beforeNotify := changesExp.count
	expInfo, err := verifyExp.Execute(t.Context(), "sync")
	if err != nil || expInfo.Status != license.StatusExpired || expInfo.IsActive {
		t.Errorf("Verify(ErrExpired) = (%+v, %v), want expired", expInfo, err)
	}
	if changesExp.count <= beforeNotify {
		t.Error("Verify(ErrExpired) did not notify change")
	}

	// Verify on ErrDisabled marks license inactive and notifies change.
	verifyDis, activateDis, clockDis, changesDis := setup(license.ErrDisabled, license.StatusDisabled)
	if _, err := activateDis.Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "KEY-DIS-1"}); err != nil {
		t.Fatal(err)
	}
	clockDis.set(now.Add(48 * time.Hour))
	beforeDis := changesDis.count
	disInfo, err := verifyDis.Execute(t.Context(), "sync")
	if err != nil || disInfo.IsActive {
		t.Errorf("Verify(ErrDisabled) = (%+v, %v), want inactive", disInfo, err)
	}
	if changesDis.count <= beforeDis {
		t.Error("Verify(ErrDisabled) did not notify change")
	}

	// Verify on ErrNotFound marks license inactive and notifies change.
	verifyNF, activateNF, clockNF, changesNF := setup(license.ErrNotFound, license.StatusDisabled)
	if _, err := activateNF.Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "KEY-NF-1"}); err != nil {
		t.Fatal(err)
	}
	clockNF.set(now.Add(48 * time.Hour))
	beforeNF := changesNF.count
	nfInfo, err := verifyNF.Execute(t.Context(), "sync")
	if err != nil || nfInfo.IsActive {
		t.Errorf("Verify(ErrNotFound) = (%+v, %v), want inactive", nfInfo, err)
	}
	if changesNF.count <= beforeNF {
		t.Error("Verify(ErrNotFound) did not notify change")
	}

	// Verify on transient network error preserves active status.
	verifyNet, activateNet, clockNet, _ := setup(errors.New("network unreachable"), license.StatusActive)
	if _, err := activateNet.Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "KEY-NET-1"}); err != nil {
		t.Fatal(err)
	}
	clockNet.set(now.Add(48 * time.Hour))
	netInfo, err := verifyNet.Execute(t.Context(), "sync")
	if err != nil || !netInfo.IsActive {
		t.Errorf("Verify(transient error) = (%+v, %v), want still active", netInfo, err)
	}

	// Verify when fresh does not call online validator.
	verifyFresh, activateFresh, _, _ := setup(license.ErrDisabled, license.StatusDisabled)
	if _, err := activateFresh.Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "KEY-FRESH-1"}); err != nil {
		t.Fatal(err)
	}
	freshInfo, err := verifyFresh.Execute(t.Context(), "sync")
	if err != nil || !freshInfo.IsActive {
		t.Errorf("Verify(fresh) = (%+v, %v), want active without online call", freshInfo, err)
	}
}
