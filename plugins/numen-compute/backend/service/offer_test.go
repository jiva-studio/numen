package service

import (
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

// useCompute signs the device in the way a use of Numen Compute does.
func (w world) useCompute(t *testing.T) {
	t.Helper()
	if _, err := w.built.sessions.GetAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestTheToolIsOfferedOnceTheDeviceIsSignedInToCompute(t *testing.T) {
	a := newAgentTools(t)
	a.setOffered(true)

	if !a.isListed(t) {
		t.Error("transcript_create is not listed for a device with an identity that is signed in")
	}
	if a.tools.CountReports() != 1 {
		t.Errorf("the host received %d tool change reports, want once", a.tools.CountReports())
	}
}

func TestTheToolIsNotOfferedWhileTheSettingIsOffEvenWhenSignedIn(t *testing.T) {
	a := newAgentTools(t)

	if !a.built.offer.IsAvailable() || a.isListed(t) {
		t.Errorf("with the setting off and a session, available is %v and listed is %v, want true and false", a.built.offer.IsAvailable(), a.isListed(t))
	}
}

func TestACheckOfADeviceWithAnIdentityNeverSignsIn(t *testing.T) {
	w := newWorld(t, "session-1")
	created := w.identity.CreateCount()

	w.built.offer.Check(t.Context())
	w.built.offer.CheckIdentity(t.Context())

	if w.built.offer.IsAvailable() {
		t.Error("the offer is available on a device that never used Compute")
	}
	if w.signIn.CountSignIns() != 0 || w.identity.CreateCount() != created {
		t.Errorf("the checks signed in %d times and created %d identities, want none", w.signIn.CountSignIns(), w.identity.CreateCount()-created)
	}
	if w.tools.CountReports() != 0 {
		t.Errorf("the host received %d tool change reports, want none: it lists no tool of Compute already", w.tools.CountReports())
	}
}

func TestTheToolIsNotOfferedWithoutAnIdentityAndNoIdentityIsCreated(t *testing.T) {
	w := newWorld(t, "session-1")
	w.identity.RemoveIdentity()
	created := w.identity.CreateCount()

	w.built.offer.Check(t.Context())

	if w.built.offer.IsAvailable() {
		t.Error("the offer is available on a device without an identity")
	}
	if w.identity.CreateCount() != created || w.signIn.CountSignIns() != 0 {
		t.Errorf("the check created %d identities and signed in %d times, want none", w.identity.CreateCount()-created, w.signIn.CountSignIns())
	}
	if w.tools.CountReports() != 0 {
		t.Errorf("the host received %d tool change reports, want none: it lists no tool of Compute already", w.tools.CountReports())
	}
}

func TestTheToolIsNotOfferedWhenTheSignInServerRefusesTheDevice(t *testing.T) {
	w := newWorldSignedBy(t, newHTTPClient(), func([]byte, []byte, []byte) bool { return false }, "session-1")

	_, err := w.built.sessions.GetAccess(t.Context())

	if err == nil || w.built.offer.IsAvailable() {
		t.Errorf("after a refused sign-in (%v) the offer is available: %v, want not", err, w.built.offer.IsAvailable())
	}
}

func TestTheOfferEndsWhenTheSignInServerStopsGivingSessions(t *testing.T) {
	var isRefused atomic.Bool
	w := newWorldSignedBy(t, newHTTPClient(), func(key, message, signature []byte) bool {
		return !isRefused.Load() && isSignedForCompute(key, message, signature)
	}, "session-1")
	w.useCompute(t)
	isRefused.Store(true)

	err := w.built.sessions.Refresh(t.Context(), "session-1")

	if err == nil || w.built.offer.IsAvailable() {
		t.Errorf("after a refused sign-in (%v) the offer is available: %v, want not", err, w.built.offer.IsAvailable())
	}
	if w.tools.CountReports() != 2 {
		t.Errorf("the host received %d tool change reports, want twice", w.tools.CountReports())
	}
}

func TestTheOfferEndsWhenTheIdentityGoesAndDoesNotSignInWhenAnotherAppears(t *testing.T) {
	w := newWorld(t, "session-1")
	w.useCompute(t)

	w.identity.RemoveIdentity()
	w.built.offer.CheckIdentity(t.Context())
	isAfterRemove := w.built.offer.IsAvailable()
	w.identity.CreateIdentity()
	w.built.offer.CheckIdentity(t.Context())

	if isAfterRemove || w.built.offer.IsAvailable() {
		t.Errorf("the offer was %v after the identity went and %v after another appeared, want false both", isAfterRemove, w.built.offer.IsAvailable())
	}
	if w.signIn.CountSignIns() != 1 || w.tools.CountReports() != 2 {
		t.Errorf("the device signed in %d times and told the host %d times, want once and twice", w.signIn.CountSignIns(), w.tools.CountReports())
	}
}

func TestAnUnchangedIdentityKeepsTheOfferWithoutSigningIn(t *testing.T) {
	w := newWorld(t, "session-1")
	w.useCompute(t)

	w.built.offer.CheckIdentity(t.Context())
	w.built.offer.CheckIdentity(t.Context())

	if !w.built.offer.IsAvailable() {
		t.Error("the offer ended while the session lives")
	}
	if w.signIn.CountSignIns() != 1 || w.tools.CountReports() != 1 {
		t.Errorf("an unchanged identity signed in %d times and told the host %d times, want once each", w.signIn.CountSignIns(), w.tools.CountReports())
	}
}

func TestAServerThatDoesNotAnswerKeepsTheLastAnswer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.useCompute(t)

	w.built.offer.Record(t.Context(), session.ErrUnreachable)

	if !w.built.offer.IsAvailable() || w.tools.CountReports() != 1 {
		t.Errorf("after a server that did not answer the offer is %v and the host received %d tool change reports, want true and once", w.built.offer.IsAvailable(), w.tools.CountReports())
	}
}

func TestTheNextProcessStartsFromTheStoredAnswerAndEndsItWithoutSigningIn(t *testing.T) {
	w := newWorld(t, "session-1")
	w.useCompute(t)
	reports := w.tools.CountReports()

	next := newWorld(t, "session-2")
	isKept := next.built.offer.IsAvailable()
	next.built.offer.Check(t.Context())

	if !isKept {
		t.Error("the next process did not start from the kept answer")
	}
	if isAvailable, _ := offerfile.New(cache.GetDataDir).Read(); isAvailable {
		t.Error("the file keeps the offer though the next process holds no session")
	}
	if next.built.offer.IsAvailable() || next.signIn.CountSignIns() != 0 {
		t.Errorf("the next process offers %v after %d sign-ins, want no offer and no sign-in", next.built.offer.IsAvailable(), next.signIn.CountSignIns())
	}
	if reports != 1 || next.tools.CountReports() != 1 {
		t.Errorf("the processes sent %d and %d tool change reports, want one each", reports, next.tools.CountReports())
	}
}

func TestAListingInAProcessJustStartedSignsInNowhere(t *testing.T) {
	w := newWorld(t, "session-1")
	w.settings.Apply(map[string]string{
		hostsettings.SettingServer: w.standURL + "/", hostsettings.SettingSignInServer: w.signIn.URL,
		hostsettings.SettingOfferTranscriptionToAgent: "true",
	})
	registry, err := newTools(nil, w.settings, w.built.offer)
	if err != nil {
		t.Fatal(err)
	}
	w.built.offer.StartWatch(t.Context(), nil)

	listing, err := registry.ListTools(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Tools) != 0 || w.signIn.CountSignIns() != 0 {
		t.Errorf("the first listing gave %v after %d sign-ins, want no tool and no sign-in", listing.Tools, w.signIn.CountSignIns())
	}
}
