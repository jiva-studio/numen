package service

import (
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/httpclient"
)

func (w world) useCompute(t *testing.T) {
	t.Helper()
	if _, err := w.built.sessions.GetAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestTheToolIsOfferedOnceTheDeviceIsSignedInToCompute(t *testing.T) {
	a := newAgentTools(t)
	a.chooseProvider(pluginID)

	if !a.isListed(t) {
		t.Error("transcript_create is not listed for a device with an identity that is signed in")
	}
	if a.tools.CountReports() != 1 {
		t.Errorf("the host received %d tool change reports, want once", a.tools.CountReports())
	}
}

func TestTheOfferEndsWhenTheSignInServerStopsGivingSessions(t *testing.T) {
	var isRefused atomic.Bool
	w := newWorldSignedBy(t, httpclient.New(), func(key, message, signature []byte) bool {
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
