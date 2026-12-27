package license_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	licenseusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/license"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func syncPlugins() []manifest.DiscoveredPlugin {
	return []manifest.DiscoveredPlugin{{
		Manifest: manifest.Manifest{
			ID:   "md.numen.sync",
			Name: "Numen Sync",
			Contributes: manifest.Contributes{
				Licenses: []manifest.License{{
					ID:          "sync",
					Title:       "Numen Sync",
					Description: "Synchronizes your vaults across devices",
					Providers: []manifest.LicenseProvider{
						{Provider: "creem", ProductID: "prod_sync"},
						{Provider: "dodo", ProductID: "pdt_sync"},
					},
				}},
			},
		},
	}}
}

func closeList(t *testing.T, listUC *licenseusecase.List) {
	t.Helper()
	t.Cleanup(func() {
		if err := listUC.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Errorf("List.Close() error = %v", err)
		}
	})
}

func TestActivateIdempotencyAndDeactivateConfirmation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	expires := now.Add(30 * 24 * time.Hour)
	keys := newFakeKeyStore()
	validator := &fakeValidator{
		activateResult: license.ActivationResult{
			Provider:   "creem",
			InstanceID: "li_101",
			Status:     license.StatusActive,
			ExpiresAt:  &expires,
		},
		validateResult: license.ValidationResult{
			Status:    license.StatusActive,
			ExpiresAt: &expires,
		},
	}
	clock := &fakeClock{now: now}
	changes := newFakeChangeHub()
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()},
		licenseusecase.NewEnvelopes(keys, fakeCodec{}),
		validator,
		fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"},
		clock,
		changes,
	)

	listUC := licenseusecase.NewList(deps, licenseusecase.NewVerify(deps))
	closeList(t, listUC)
	activateUC := licenseusecase.NewActivate(deps)
	deactivateUC := licenseusecase.NewDeactivate(deps)

	// Initial list shows inactive license with 2 provider options.
	initial, err := listUC.Execute(t.Context())
	if err != nil || len(initial) != 1 {
		t.Fatalf("List() = %+v, err = %v", initial, err)
	}
	if initial[0].IsActive || initial[0].HasKey || len(initial[0].Providers) != 2 {
		t.Fatalf("initial license = %+v", initial[0])
	}

	// Activate key.
	activated, err := activateUC.Execute(t.Context(), licenseusecase.ActivateRequest{
		LicenseID: "sync",
		Key:       "  CREEM-ABCD-814A \n",
	})
	if err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	if !activated.IsActive || !activated.HasKey || activated.KeyHint != "••••-814A" || activated.ActiveProvider != "creem" {
		t.Fatalf("activated = %+v", activated)
	}
	if validator.activateCalls != 1 {
		t.Fatalf("activateCalls = %d, want 1", validator.activateCalls)
	}

	// Re-activating the same key on the same machine calls Validate rather than burning another slot.
	reActivated, err := activateUC.Execute(t.Context(), licenseusecase.ActivateRequest{
		LicenseID: "sync",
		Key:       "CREEM-ABCD-814A",
	})
	if err != nil || !reActivated.IsActive {
		t.Fatalf("re-Activate() = %+v, err = %v", reActivated, err)
	}
	if validator.activateCalls != 1 || validator.validateCalls != 1 {
		t.Fatalf("activateCalls=%d validateCalls=%d, want 1 and 1", validator.activateCalls, validator.validateCalls)
	}

	// Deactivate fails when provider is unreachable and preserves the key in KeyStore.
	validator.deactivateErr = license.ErrProviderUnavailable
	if _, err := deactivateUC.Execute(t.Context(), "sync"); !errors.Is(err, license.ErrProviderUnavailable) {
		t.Fatalf("Deactivate(offline) error = %v, want ErrProviderUnavailable", err)
	}
	afterFailedDeactivate, err := listUC.Execute(t.Context())
	if err != nil || !afterFailedDeactivate[0].HasKey || !afterFailedDeactivate[0].IsActive {
		t.Fatalf("license after failed deactivate = %+v, err = %v", afterFailedDeactivate, err)
	}

	// Deactivate succeeds when provider returns 200 OK or 404 ErrNotFound.
	validator.deactivateErr = license.ErrNotFound
	deactivated, err := deactivateUC.Execute(t.Context(), "sync")
	if err != nil {
		t.Fatalf("Deactivate(404) error = %v", err)
	}
	if deactivated.HasKey || deactivated.IsActive || deactivated.Status != license.StatusInactive {
		t.Fatalf("deactivated = %+v, want inactive with HasKey=false", deactivated)
	}
}

func TestVerifyUpdatesStatusAfterTTL(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	keys := newFakeKeyStore()
	validator := &fakeValidator{
		activateResult: license.ActivationResult{
			Provider:   "dodo",
			InstanceID: "lki_55",
			Status:     license.StatusActive,
		},
		validateResult: license.ValidationResult{
			Status: license.StatusExpired,
		},
	}
	clock := &fakeClock{now: now}
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()},
		licenseusecase.NewEnvelopes(keys, fakeCodec{}),
		validator,
		fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"},
		clock,
		newFakeChangeHub(),
	)

	activateUC := licenseusecase.NewActivate(deps)
	verifyUC := licenseusecase.NewVerify(deps)

	if _, err := activateUC.Execute(t.Context(), licenseusecase.ActivateRequest{
		LicenseID: "sync",
		Key:       "DODO-1234-9999",
	}); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}

	// Advance clock by 2 hours (past 1h FreshnessTTL) and verify.
	clock.set(now.Add(2 * time.Hour))
	verified, err := verifyUC.Execute(t.Context(), "sync")
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if verified.IsActive || verified.Status != license.StatusExpired || !verified.HasKey {
		t.Fatalf("verified = %+v, want expired with HasKey=true", verified)
	}
}

func TestVerifyDoesNotRestoreDeactivatedLicense(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	keys := newFakeKeyStore()
	validator := &fakeValidator{
		activateResult: license.ActivationResult{
			Provider:   "creem",
			InstanceID: "li_101",
			Status:     license.StatusActive,
		},
		validateResult: license.ValidationResult{Status: license.StatusActive},
	}
	clock := &fakeClock{now: now}
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()},
		licenseusecase.NewEnvelopes(keys, fakeCodec{}),
		validator,
		fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"},
		clock,
		newFakeChangeHub(),
	)
	activateUC := licenseusecase.NewActivate(deps)
	verifyUC := licenseusecase.NewVerify(deps)
	deactivateUC := licenseusecase.NewDeactivate(deps)
	listUC := licenseusecase.NewList(deps, verifyUC)
	closeList(t, listUC)

	if _, err := activateUC.Execute(t.Context(), licenseusecase.ActivateRequest{
		LicenseID: "sync",
		Key:       "CREEM-ABCD-814A",
	}); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	clock.set(now.Add(2 * time.Hour))
	validator.validateStarted = make(chan struct{})
	validator.validateRelease = make(chan struct{})
	verifyDone := make(chan error, 1)
	go func() {
		_, err := verifyUC.Execute(t.Context(), "sync")
		verifyDone <- err
	}()
	<-validator.validateStarted

	if _, err := deactivateUC.Execute(t.Context(), "sync"); err != nil {
		t.Fatalf("Deactivate() error = %v", err)
	}
	close(validator.validateRelease)
	if err := <-verifyDone; err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	licenses, err := listUC.Execute(t.Context())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if licenses[0].HasKey || licenses[0].IsActive {
		t.Fatalf("license = %+v, want deactivated license", licenses[0])
	}
}

func TestActivateRejectsNonActiveProviderStatus(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	validator := &fakeValidator{activateResult: license.ActivationResult{
		Provider: "creem", InstanceID: "li_101", Status: license.StatusExpired,
	}}
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()}, licenseusecase.NewEnvelopes(newFakeKeyStore(), fakeCodec{}), validator,
		fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"},
		&fakeClock{now: now}, newFakeChangeHub(),
	)
	_, err := licenseusecase.NewActivate(deps).Execute(t.Context(), licenseusecase.ActivateRequest{
		LicenseID: "sync", Key: "CREEM-ABCD-814A",
	})
	if !errors.Is(err, license.ErrExpired) {
		t.Fatalf("Activate() error = %v, want ErrExpired", err)
	}
}

func TestListRevalidatesAStaleLicenseAfterTheRequestEnds(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	validator := &fakeValidator{
		activateResult:  license.ActivationResult{Provider: "creem", InstanceID: "li_7", Status: license.StatusActive},
		validateResult:  license.ValidationResult{Status: license.StatusActive},
		validateStarted: make(chan struct{}),
	}
	clock := &fakeClock{now: now}
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()}, licenseusecase.NewEnvelopes(newFakeKeyStore(), fakeCodec{}), validator,
		fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"}, clock, newFakeChangeHub(),
	)
	if _, err := licenseusecase.NewActivate(deps).Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "CREEM-ABCD-814A"}); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	clock.set(now.Add(2 * time.Hour))
	request, answered := context.WithCancel(t.Context())
	answered()

	listUC := licenseusecase.NewList(deps, licenseusecase.NewVerify(deps))
	closeList(t, listUC)
	if _, err := listUC.Execute(request); err != nil {
		t.Fatalf("List() error = %v", err)
	}

	select {
	case <-validator.validateStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the stale license was not revalidated: the check ended with the request that listed it")
	}
}

func TestListUsesInjectedVerifier(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	keys := newFakeKeyStore()
	clock := &fakeClock{now: now}
	decls := &fakeDeclarations{plugins: syncPlugins()}
	machine := fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"}

	listValidator := &fakeValidator{
		activateResult: license.ActivationResult{Provider: "creem", InstanceID: "li_7", Status: license.StatusActive},
		validateResult: license.ValidationResult{Status: license.StatusActive},
	}
	verifyValidator := &fakeValidator{
		validateResult:  license.ValidationResult{Status: license.StatusActive},
		validateStarted: make(chan struct{}),
	}

	listDeps := licenseusecase.NewDeps(decls, licenseusecase.NewEnvelopes(keys, fakeCodec{}), listValidator, machine, clock, newFakeChangeHub())
	verifyDeps := licenseusecase.NewDeps(decls, licenseusecase.NewEnvelopes(keys, fakeCodec{}), verifyValidator, machine, clock, newFakeChangeHub())

	if _, err := licenseusecase.NewActivate(listDeps).Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "CREEM-ABCD-814A"}); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	clock.set(now.Add(2 * time.Hour))

	listUC := licenseusecase.NewList(listDeps, licenseusecase.NewVerify(verifyDeps))
	if _, err := listUC.Execute(t.Context()); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	select {
	case <-verifyValidator.validateStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("injected verifier was not called")
	}
	if err := listUC.Close(t.Context()); err != nil {
		t.Fatalf("List.Close() error = %v", err)
	}

	verifyValidator.mu.Lock()
	verifyCalls := verifyValidator.validateCalls
	verifyValidator.mu.Unlock()
	listValidator.mu.Lock()
	listCalls := listValidator.validateCalls
	listValidator.mu.Unlock()
	if verifyCalls != 1 || listCalls != 0 {
		t.Fatalf("verifyCalls = %d, listCalls = %d, want 1 and 0", verifyCalls, listCalls)
	}
}

func TestListCloseCancelsAndWaitsForBackgroundRevalidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	validator := &fakeValidator{
		activateResult:   license.ActivationResult{Provider: "creem", InstanceID: "li_7", Status: license.StatusActive},
		validateStarted:  make(chan struct{}),
		validateCanceled: make(chan struct{}),
		validateRelease:  make(chan struct{}),
		validateExited:   make(chan struct{}),
	}
	clock := &fakeClock{now: now}
	var reported atomic.Int32
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()}, licenseusecase.NewEnvelopes(newFakeKeyStore(), fakeCodec{}), validator,
		fakeMachine{fingerprint: "fp-local", instanceName: "akd-laptop"}, clock, newFakeChangeHub(),
	).WithErrorReporter(func(error) { reported.Add(1) })

	if _, err := licenseusecase.NewActivate(deps).Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "CREEM-ABCD-814A"}); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	clock.set(now.Add(2 * time.Hour))

	listUC := licenseusecase.NewList(deps, licenseusecase.NewVerify(deps))
	if _, err := listUC.Execute(t.Context()); err != nil {
		t.Fatalf("List() error = %v", err)
	}

	select {
	case <-validator.validateStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("background revalidation did not start")
	}

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- listUC.Close(t.Context())
	}()

	select {
	case <-validator.validateCanceled:
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not cancel background revalidation context")
	}

	select {
	case err := <-closeDone:
		t.Fatalf("Close() returned (%v) before background revalidation exited", err)
	default:
	}

	close(validator.validateRelease)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not return after background revalidation exited")
	}

	select {
	case <-validator.validateExited:
	default:
		t.Fatal("background revalidation goroutine outlived Close()")
	}

	if reported.Load() != 0 {
		t.Fatalf("reported errors = %d, want 0 on shutdown cancellation", reported.Load())
	}

	// Executing after Close must not spawn new background work.
	if _, err := listUC.Execute(t.Context()); err != nil {
		t.Fatalf("List() after Close() error = %v", err)
	}
	validator.mu.Lock()
	calls := validator.validateCalls
	validator.mu.Unlock()
	if calls != 1 {
		t.Fatalf("validateCalls after Close() = %d, want 1", calls)
	}
}

type verifySetup struct {
	verify   *licenseusecase.Verify
	activate *licenseusecase.Activate
	clock    *fakeClock
	changes  *fakeChangeHub
}

func newVerifySetup(status license.Status, validateErr error) *verifySetup {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	expires := now.Add(30 * 24 * time.Hour)
	validator := &fakeValidator{
		activateResult: license.ActivationResult{
			Provider:   "creem",
			InstanceID: "li_1",
			Status:     license.StatusActive,
			ExpiresAt:  &expires,
		},
		validateResult: license.ValidationResult{Status: status, ExpiresAt: &expires},
		validateErr:    validateErr,
	}
	s := &verifySetup{clock: &fakeClock{now: now}, changes: newFakeChangeHub()}
	deps := licenseusecase.NewDeps(
		&fakeDeclarations{plugins: syncPlugins()},
		licenseusecase.NewEnvelopes(newFakeKeyStore(), fakeCodec{}),
		validator,
		fakeMachine{fingerprint: "fp-1", instanceName: "box"},
		s.clock,
		s.changes,
	)
	s.verify, s.activate = licenseusecase.NewVerify(deps), licenseusecase.NewActivate(deps)
	return s
}

func (s *verifySetup) activateKey(t *testing.T) {
	t.Helper()
	if _, err := s.activate.Execute(t.Context(), licenseusecase.ActivateRequest{LicenseID: "sync", Key: "KEY-0001"}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyOfALicenseNoPluginDeclaresFails(t *testing.T) {
	t.Parallel()
	if _, err := newVerifySetup(license.StatusActive, nil).verify.Execute(t.Context(), "unknown-id"); err == nil {
		t.Fatal("Verify accepted an unknown license")
	}
}

func TestVerifyWithoutAKeyIsInactive(t *testing.T) {
	t.Parallel()
	info, err := newVerifySetup(license.StatusActive, nil).verify.Execute(t.Context(), "sync")
	if err != nil || info.HasKey || info.IsActive {
		t.Fatalf("Verify = (%+v, %v), want an inactive license without a key", info, err)
	}
}

func TestVerifyDisablesALicenseTheProviderRejects(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status license.Status
		err    error
	}{
		"expired":   {license.StatusExpired, license.ErrExpired},
		"disabled":  {license.StatusDisabled, license.ErrDisabled},
		"not found": {license.StatusDisabled, license.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newVerifySetup(c.status, c.err)
			s.activateKey(t)
			s.clock.set(s.clock.now.Add(48 * time.Hour))
			before := s.changes.count
			info, err := s.verify.Execute(t.Context(), "sync")
			if err != nil || info.IsActive {
				t.Errorf("Verify = (%+v, %v), want an inactive license", info, err)
			}
			if errors.Is(c.err, license.ErrExpired) && info.Status != license.StatusExpired {
				t.Errorf("the status = %q, want %q", info.Status, license.StatusExpired)
			}
			if s.changes.count <= before {
				t.Error("Verify notified no change")
			}
		})
	}
}

func TestVerifyKeepsTheLicenseActiveWhileTheProviderIsUnreachable(t *testing.T) {
	t.Parallel()
	s := newVerifySetup(license.StatusActive, errors.New("network unreachable"))
	s.activateKey(t)
	s.clock.set(s.clock.now.Add(48 * time.Hour))
	if info, err := s.verify.Execute(t.Context(), "sync"); err != nil || !info.IsActive {
		t.Fatalf("Verify = (%+v, %v), want an active license", info, err)
	}
}

func TestVerifyOfAFreshLicenseDoesNotAskTheProvider(t *testing.T) {
	t.Parallel()
	s := newVerifySetup(license.StatusDisabled, license.ErrDisabled)
	s.activateKey(t)
	if info, err := s.verify.Execute(t.Context(), "sync"); err != nil || !info.IsActive {
		t.Fatalf("Verify = (%+v, %v), want an active license", info, err)
	}
}
