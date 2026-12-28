package subscriptionwire_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	sdkserver "github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/choice"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/signin"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/subscriptionwire"
)

const (
	purchaserID   = "5f0c8a3e-6b1d-4c27-9e42-7d3a1b9c0e64"
	purchaseToken = "invented-token-1"

	prepareMethod = "PrepareStorePurchase"
	reportMethod  = "ReportStorePurchase"
	restoreMethod = "RestoreStorePurchase"

	// The values of SubscriptionPhase, SubscriptionStore and StorePurchaseError of the account protocol.
	wireActive            = 2
	wireGooglePlay        = 2
	wireAlreadySubscribed = 1
	wireOtherAccount      = 2
	wireEnded             = 3
)

func encodeText(field uint64, text string) []byte {
	return append(binary.AppendUvarint(binary.AppendUvarint(nil, field<<3|2), uint64(len(text))), text...)
}

func encodeNumber(field, value uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, field<<3), value)
}

// refusal is a Connect error of the account server; reason is the value of its detail StorePurchaseFailed, 0 for none.
type refusal struct {
	status int
	code   string
	reason uint64
}

func (r refusal) write(w http.ResponseWriter) error {
	body := map[string]any{"code": r.code, "message": "the account server refuses the call"}
	if r.reason != 0 {
		body["details"] = []map[string]string{{
			"type": "numen.account.v1.StorePurchaseFailed", "value": base64.RawStdEncoding.EncodeToString(encodeNumber(1, r.reason)),
		}}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(r.status)
	return json.NewEncoder(w).Encode(body)
}

// purchaseCall is a call the account server got: the method and its message in the encoding of protobuf.
type purchaseCall struct {
	method string
	body   []byte
}

// purchaseServer is the subscription service of an account server that sells in an app store: the purchaser id, and an
// active subscription on the plan plus from Google Play after a report and after a restore. Every call is refused with refuse when it is set.
type purchaseServer struct {
	refuse *refusal
	calls  []purchaseCall
}

func (s *purchaseServer) handle(method string, answer []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.calls = append(s.calls, purchaseCall{method: method, body: body})
		if s.refuse != nil {
			err = s.refuse.write(w)
		} else {
			w.Header().Set("Content-Type", "application/proto")
			_, err = w.Write(answer)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
}

func (s *purchaseServer) checkOneCall(t *testing.T, method string, body []byte) {
	t.Helper()
	if len(s.calls) != 1 || s.calls[0].method != method || !bytes.Equal(s.calls[0].body, body) {
		t.Errorf("the server got %q, want one call of %s with %q", s.calls, method, body)
	}
}

// purchaseStand is the methods of the plugin over their real use cases, sign-in and client, and the account server.
type purchaseStand struct {
	methods *subscriptionwire.StorePurchases
	remote  *purchaseServer
	choices *datafile.Choices
}

func newPurchaseStand(t *testing.T, remote *purchaseServer) purchaseStand {
	t.Helper()
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return newPurchaseStandFor(t, remote, device{public: public, key: key})
}

func newPurchaseStandFor(t *testing.T, remote *purchaseServer, own ports.Identity) purchaseStand {
	t.Helper()
	now := func() time.Time { return time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC) }
	signIns := signintest.NewServer(t, now, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, "session-1")
	signInAddress, err := url.Parse(signIns.URL)
	if err != nil {
		t.Fatal(err)
	}
	subscription := slices.Concat(encodeNumber(1, wireActive), encodeText(5, "plus"), encodeNumber(13, wireGooglePlay))
	mux := http.NewServeMux()
	mux.Handle("/", httputil.NewSingleHostReverseProxy(signInAddress))
	mux.HandleFunc("/numen.account.v1.SubscriptionService/"+prepareMethod, remote.handle(prepareMethod, encodeText(1, purchaserID)))
	mux.HandleFunc("/numen.account.v1.SubscriptionService/"+reportMethod, remote.handle(reportMethod, encodeText(1, string(subscription))))
	mux.HandleFunc("/numen.account.v1.SubscriptionService/"+restoreMethod, remote.handle(restoreMethod, encodeText(1, string(subscription))))
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	signIns.URL = web.URL
	address := server.New(server.Config{Address: func() string { return web.URL }, HTTP: http.DefaultClient, Now: now})
	choices := datafile.New(cache.GetDataDir).GetChoices(web.URL)
	signIn := signin.New(signin.Deps{Identity: own, Server: address, Clock: fixedClock{now: now()}, Choices: choices})
	purchases := server.NewStorePurchases(server.NewSubscriptionAPI(address, signIn))
	choose := choice.NewChoose(choice.Deps{Identity: own, Choices: choices, Wake: nil})
	methods := subscriptionwire.NewStorePurchases(own, usecase.NewPrepareStorePurchase(purchases, choose), usecase.NewReportStorePurchase(purchases, choose),
		usecase.NewRestoreStorePurchase(purchases, choose))
	return purchaseStand{methods: methods, remote: remote, choices: choices}
}

func (s purchaseStand) choose(t *testing.T) {
	t.Helper()
	if err := s.choices.Choose(t.Context(), deviceAccount); err != nil {
		t.Fatal(err)
	}
}

func (s purchaseStand) isChosen(t *testing.T) bool {
	t.Helper()
	isChosen, err := s.choices.IsChosen(t.Context(), deviceAccount)
	if err != nil {
		t.Fatal(err)
	}
	return isChosen
}

func createPrepareRequest() api.PrepareStorePurchaseRequest {
	return api.PrepareStorePurchaseRequest{Plan: "plus", Store: api.StoreGooglePlay}
}

func createReportRequest() api.ReportStorePurchaseRequest {
	return api.ReportStorePurchaseRequest{Store: api.StoreGooglePlay, PurchaseToken: purchaseToken}
}

func TestPrepareStorePurchase_ChoosesTheServerAndReturnsThePurchaserID(t *testing.T) {
	stand := newPurchaseStand(t, &purchaseServer{})

	got, err := stand.methods.PrepareStorePurchase(t.Context(), createPrepareRequest())

	if err != nil || got.PurchaserID != purchaserID {
		t.Errorf("PrepareStorePurchase = %+v, %v; want the purchaser id of the server", got, err)
	}
	stand.remote.checkOneCall(t, prepareMethod, append(encodeText(1, "plus"), encodeNumber(2, wireGooglePlay)...))
	if !stand.isChosen(t) {
		t.Error("the choice of the account server is not recorded, want it recorded")
	}
}

func TestPrepareStorePurchase_ReturnsEachServerError(t *testing.T) {
	for name, one := range map[string]struct {
		refuse refusal
		want   sdkserver.ErrorCode
	}{
		"a running subscription":     {refuse: refusal{status: http.StatusConflict, code: "already_exists"}, want: sdkserver.CodeAlreadyExists},
		"an unknown plan":            {refuse: refusal{status: http.StatusBadRequest, code: "invalid_argument"}, want: sdkserver.CodeInvalidArgument},
		"a server without the store": {refuse: refusal{status: http.StatusNotImplemented, code: "unimplemented"}, want: sdkserver.CodeFailedPrecondition},
		"a server that is away":      {refuse: refusal{status: http.StatusServiceUnavailable, code: "unavailable"}, want: sdkserver.CodeUnavailable},
	} {
		stand := newPurchaseStand(t, &purchaseServer{refuse: &one.refuse})

		got, err := stand.methods.PrepareStorePurchase(t.Context(), createPrepareRequest())

		if err == nil || got.PurchaserID != "" {
			t.Errorf("%s: PrepareStorePurchase = %+v, %v; want a failure and no id", name, got, err)
			continue
		}
		if code := errorwire.NewFailures().Describe(t.Context(), api.MethodPrepareStorePurchase, err).Code; code != one.want {
			t.Errorf("%s: the call fails with %q for %v, want %q", name, code, err, one.want)
		}
	}
}

func TestReportStorePurchase_ReturnsTheSubscriptionOfTheAccount(t *testing.T) {
	stand := newPurchaseStand(t, &purchaseServer{})
	stand.choose(t)

	got, err := stand.methods.ReportStorePurchase(t.Context(), createReportRequest())

	if err != nil || got.Error != "" || got.Subscription.Phase != api.PhaseActive || got.Subscription.Plan != "plus" || got.Subscription.Store != api.StoreGooglePlay {
		t.Errorf("ReportStorePurchase = %+v, %v; want the active plan plus of Google Play", got, err)
	}
	stand.remote.checkOneCall(t, reportMethod, append(encodeNumber(1, wireGooglePlay), encodeText(2, purchaseToken)...))
}

func TestReportStorePurchase_AnswersARefusedPurchaseWithItsReason(t *testing.T) {
	for name, one := range map[string]struct {
		refuse refusal
		want   api.StorePurchaseError
	}{
		"another subscription": {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition", reason: wireAlreadySubscribed}, want: api.StorePurchaseErrorAlreadySubscribed},
		"another account":      {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition", reason: wireOtherAccount}, want: api.StorePurchaseErrorOtherIdentity},
		"an ended purchase":    {refuse: refusal{status: http.StatusBadRequest, code: "failed_precondition", reason: wireEnded}, want: api.StorePurchaseErrorEnded},
		"an unknown purchase":  {refuse: refusal{status: http.StatusNotFound, code: "not_found"}, want: api.StorePurchaseErrorUnknownPurchase},
	} {
		stand := newPurchaseStand(t, &purchaseServer{refuse: &one.refuse})
		stand.choose(t)

		got, err := stand.methods.ReportStorePurchase(t.Context(), createReportRequest())

		if err != nil || got.Error != one.want || !reflect.DeepEqual(got.Subscription, api.GetSubscriptionResponse{}) {
			t.Errorf("%s: ReportStorePurchase = %+v, %v; want the reason %q and no subscription", name, got, err, one.want)
		}
	}
}

func TestReportStorePurchase_FailsTheCallForAnyOtherFailure(t *testing.T) {
	for name, refuse := range map[string]refusal{
		"a server that is away":        {status: http.StatusServiceUnavailable, code: "unavailable"},
		"a server without the store":   {status: http.StatusNotImplemented, code: "unimplemented"},
		"a failure inside the server":  {status: http.StatusInternalServerError, code: "internal"},
		"a refusal without its reason": {status: http.StatusBadRequest, code: "failed_precondition"},
	} {
		stand := newPurchaseStand(t, &purchaseServer{refuse: &refuse})
		stand.choose(t)

		if got, err := stand.methods.ReportStorePurchase(t.Context(), createReportRequest()); err == nil || got.Error != "" {
			t.Errorf("%s: ReportStorePurchase = %+v, %v; want a failure of the call", name, got, err)
		}
	}
}

func TestReportStorePurchase_ChoosesTheServerOnADeviceThatNeverChoseIt(t *testing.T) {
	stand := newPurchaseStand(t, &purchaseServer{})

	got, err := stand.methods.ReportStorePurchase(t.Context(), createReportRequest())

	if err != nil || got.Error != "" || got.Subscription.Phase != api.PhaseActive {
		t.Errorf("ReportStorePurchase = %+v, %v; want the active subscription", got, err)
	}
	stand.remote.checkOneCall(t, reportMethod, append(encodeNumber(1, wireGooglePlay), encodeText(2, purchaseToken)...))
	if !stand.isChosen(t) {
		t.Error("the choice of the account server is not recorded, want it recorded")
	}
}

func TestStorePurchaseMethods_AskNoServerWithoutAnIdentity(t *testing.T) {
	stand := newPurchaseStandFor(t, &purchaseServer{}, identity{err: sessiondomain.ErrNoIdentity})

	_, prepareErr := stand.methods.PrepareStorePurchase(t.Context(), createPrepareRequest())
	_, reportErr := stand.methods.ReportStorePurchase(t.Context(), createReportRequest())

	for method, err := range map[string]error{"PrepareStorePurchase": prepareErr, "ReportStorePurchase": reportErr} {
		if !errors.Is(err, sessiondomain.ErrNoIdentity) {
			t.Errorf("%s = %v, want ErrNoIdentity", method, err)
		}
	}
	if len(stand.remote.calls) != 0 {
		t.Errorf("the server got %q, want no call", stand.remote.calls)
	}
}
