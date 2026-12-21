package service

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

func TestTheToolIsOfferedOnceTheDeviceWithAnIdentityIsSignedIn(t *testing.T) {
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

	w.built.offer.Check(t.Context())

	if w.built.offer.IsAvailable() {
		t.Error("the offer is available though the sign-in server refused the device")
	}
}

func TestTheOfferEndsWhenTheSignInServerStopsGivingSessions(t *testing.T) {
	var isRefused atomic.Bool
	w := newWorldSignedBy(t, newHTTPClient(), func(key, message, signature []byte) bool {
		return !isRefused.Load() && isSignedForCompute(key, message, signature)
	}, "session-1")
	w.built.offer.Check(t.Context())
	isRefused.Store(true)

	err := w.built.sessions.Refresh(t.Context(), "session-1")

	if err == nil || w.built.offer.IsAvailable() {
		t.Errorf("after a refused sign-in (%v) the offer is available: %v, want not", err, w.built.offer.IsAvailable())
	}
	if w.tools.CountReports() != 2 {
		t.Errorf("the host received %d tool change reports, want twice", w.tools.CountReports())
	}
}

func TestTheOfferFollowsTheIdentityAppearingAndGoing(t *testing.T) {
	w := newWorld(t, "session-1")
	w.identity.RemoveIdentity()
	w.built.offer.Check(t.Context())

	w.identity.CreateIdentity()
	w.built.offer.CheckIdentity(t.Context())
	isAfterCreate := w.built.offer.IsAvailable()
	w.identity.RemoveIdentity()
	w.built.offer.CheckIdentity(t.Context())

	if !isAfterCreate || w.built.offer.IsAvailable() {
		t.Errorf("the offer was %v after the identity appeared and %v after it went, want true then false", isAfterCreate, w.built.offer.IsAvailable())
	}
	if w.tools.CountReports() != 2 {
		t.Errorf("the host received %d tool change reports, want two", w.tools.CountReports())
	}
}

func TestAnUnchangedIdentitySignsInNoMore(t *testing.T) {
	w := newWorld(t, "session-1")
	w.built.offer.Check(t.Context())

	w.built.offer.CheckIdentity(t.Context())

	if w.signIn.CountSignIns() != 1 || w.tools.CountReports() != 1 {
		t.Errorf("an unchanged identity signed in %d times and told the host %d times, want once each", w.signIn.CountSignIns(), w.tools.CountReports())
	}
}

func TestAServerThatDoesNotAnswerKeepsTheLastAnswer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.built.offer.Check(t.Context())

	w.built.offer.Record(t.Context(), session.ErrUnreachable)

	if !w.built.offer.IsAvailable() || w.tools.CountReports() != 1 {
		t.Errorf("after a server that did not answer the offer is %v and the host received %d tool change reports, want true and once", w.built.offer.IsAvailable(), w.tools.CountReports())
	}
}

func TestTheNextProcessStartsFromTheStoredAnswer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.built.offer.Check(t.Context())
	reports := w.tools.CountReports()

	next := newWorld(t, "session-2")
	isKept := next.built.offer.IsAvailable()
	next.built.offer.Check(t.Context())

	if !isKept {
		t.Error("the next process did not start from the kept answer")
	}
	if reports != 1 || next.tools.CountReports() != 0 {
		t.Errorf("the processes sent %d and %d tool change reports, want one and none", reports, next.tools.CountReports())
	}
	if isAvailable, _ := offerfile.New(cache.GetDataDir).Read(); !isAvailable {
		t.Error("the file does not keep the answer")
	}
}

func TestAListingInAProcessJustStartedListsTheFirstAnswer(t *testing.T) {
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
	if len(listing.GetTools()) != 1 || listing.GetTools()[0].GetName() != "transcript_create" {
		t.Errorf("the first listing gave %v, want transcript_create once the sign-in server gave a session", listing.GetTools())
	}
}

func TestACheckWithoutAnAnswerIsRepeatedAtTheNextTick(t *testing.T) {
	var isOffline atomic.Bool
	isOffline.Store(true)
	client := newHTTPClient()
	client.Transport = offlineTransport{isOffline: &isOffline, next: http.DefaultTransport}
	w := newWorldWithHTTPClient(t, client, "session-1")
	w.built.offer.Check(t.Context())
	isOffline.Store(false)

	w.built.offer.CheckIdentity(t.Context())

	if !w.built.offer.IsAvailable() || w.tools.CountReports() != 1 {
		t.Errorf("after the server answered again the offer is %v with %d tool change reports, want true and one", w.built.offer.IsAvailable(), w.tools.CountReports())
	}
}

type offlineTransport struct {
	isOffline *atomic.Bool
	next      http.RoundTripper
}

func (o offlineTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if o.isOffline.Load() {
		return nil, errors.New("the network is down")
	}
	return o.next.RoundTrip(request)
}
