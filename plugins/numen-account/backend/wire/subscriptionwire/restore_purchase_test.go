package subscriptionwire_test

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	sdkserver "github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/errorwire"
)

func createRestoreRequest() api.RestoreStorePurchaseRequest {
	return api.RestoreStorePurchaseRequest{Store: api.StoreGooglePlay, PurchaseToken: purchaseToken}
}

func TestRestoreStorePurchase_ChoosesTheServerAndReturnsTheSubscriptionOfTheAccount(t *testing.T) {
	stand := newPurchaseStand(t, &purchaseServer{})

	got, err := stand.methods.RestoreStorePurchase(t.Context(), createRestoreRequest())

	if err != nil || got.Error != "" || got.Subscription.Phase != api.PhaseActive || got.Subscription.Plan != "plus" || got.Subscription.Store != api.StoreGooglePlay {
		t.Errorf("RestoreStorePurchase = %+v, %v; want the active plan plus of Google Play", got, err)
	}
	stand.remote.checkOneCall(t, restoreMethod, append(encodeNumber(1, wireGooglePlay), encodeText(2, purchaseToken)...))
	if !stand.isChosen(t) {
		t.Error("the choice of the account server is not recorded, want it recorded")
	}
}

func TestRestoreStorePurchase_AnswersARefusedPurchaseWithItsReason(t *testing.T) {
	for name, one := range map[string]struct {
		refuse refusal
		want   api.StorePurchaseError
	}{
		"another subscription": {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition", reason: wireAlreadySubscribed}, want: api.StorePurchaseErrorAlreadySubscribed},
		"an ended purchase":    {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition", reason: wireEnded}, want: api.StorePurchaseErrorEnded},
		"an unknown purchase":  {refuse: refusal{status: http.StatusNotFound, code: "not_found"}, want: api.StorePurchaseErrorUnknownPurchase},
	} {
		stand := newPurchaseStand(t, &purchaseServer{refuse: &one.refuse})

		got, err := stand.methods.RestoreStorePurchase(t.Context(), createRestoreRequest())

		if err != nil || got.Error != one.want || !reflect.DeepEqual(got.Subscription, api.GetSubscriptionResponse{}) {
			t.Errorf("%s: RestoreStorePurchase = %+v, %v; want the reason %q and no subscription", name, got, err, one.want)
		}
	}
}

func TestRestoreStorePurchase_FailsTheCallForAnyOtherFailure(t *testing.T) {
	for name, one := range map[string]struct {
		refuse refusal
		want   sdkserver.ErrorCode
	}{
		"a server that is away":         {refuse: refusal{status: http.StatusServiceUnavailable, code: "unavailable"}, want: sdkserver.CodeUnavailable},
		"a server without the store":    {refuse: refusal{status: http.StatusNotImplemented, code: "unimplemented"}, want: sdkserver.CodeFailedPrecondition},
		"a failure inside the server":   {refuse: refusal{status: http.StatusInternalServerError, code: "internal"}, want: sdkserver.CodeInternal},
		"a purchase of another account": {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition", reason: wireOtherAccount}, want: sdkserver.CodeInternal},
		"a refusal without its reason":  {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition"}, want: sdkserver.CodeInternal},
	} {
		stand := newPurchaseStand(t, &purchaseServer{refuse: &one.refuse})

		got, err := stand.methods.RestoreStorePurchase(t.Context(), createRestoreRequest())

		if err == nil || got.Error != "" {
			t.Errorf("%s: RestoreStorePurchase = %+v, %v; want a failure of the call", name, got, err)
			continue
		}
		if code := errorwire.NewFailures().Describe(t.Context(), api.MethodRestoreStorePurchase, err).Code; code != one.want {
			t.Errorf("%s: the call fails with %q for %v, want %q", name, code, err, one.want)
		}
	}
}

func TestRestoreStorePurchase_NeitherChoosesNorAsksTheServerWithoutAnIdentity(t *testing.T) {
	stand := newPurchaseStandFor(t, &purchaseServer{}, identity{err: sessiondomain.ErrNoIdentity})

	_, err := stand.methods.RestoreStorePurchase(t.Context(), createRestoreRequest())

	if !errors.Is(err, sessiondomain.ErrNoIdentity) {
		t.Errorf("RestoreStorePurchase = %v, want ErrNoIdentity", err)
	}
	if stand.isChosen(t) || len(stand.remote.calls) != 0 {
		t.Errorf("chosen %v after the calls %q, want nothing chosen and no call", stand.isChosen(t), stand.remote.calls)
	}
}
