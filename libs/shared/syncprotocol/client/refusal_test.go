package client_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

const requestID = "9c1e44b07a2d5f13"

func startRefusingServer(t *testing.T, write func(w http.ResponseWriter, r *http.Request)) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(write))
	t.Cleanup(server.Close)
	return server.URL
}

func writeRefusal(code connect.Code, detail proto.Message) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		failure := connect.NewError(code, errors.New("refused"))
		if detail != nil {
			if value, err := connect.NewErrorDetail(detail); err == nil {
				failure.AddDetail(value)
			}
		}
		failure.Meta().Set("X-Request-ID", requestID)
		if err := connect.NewErrorWriter().Write(w, r, failure); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
}

func callCatalog(t *testing.T, address string) error {
	t.Helper()
	_, err := syncclient.NewCatalogClient(address, &http.Client{}, func() string { return "token" }).GetCatalog(t.Context(), 0)
	return err
}

func callSignIn(t *testing.T, address string) error {
	t.Helper()
	_, err := syncclient.NewSignInClient(address, &http.Client{}, getNoon).GetChallenge(t.Context(), make([]byte, 32))
	return err
}

func TestReadErrorKeepsTheRequestIDOfTheServer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		code   connect.Code
		detail proto.Message
		is     error
	}{
		{"unauthenticated", connect.CodeUnauthenticated, nil, syncprotocol.ErrUnauthenticated},
		{"unavailable", connect.CodeUnavailable, nil, syncprotocol.ErrUnreachable},
		{"deadline", connect.CodeDeadlineExceeded, nil, syncprotocol.ErrUnreachable},
		{"update required", connect.CodeFailedPrecondition, &syncv1.UpdateRequired{}, syncprotocol.ErrUpdateRequired},
		{"revoked", connect.CodePermissionDenied, &syncv1.DeviceRevoked{Chain: []byte("chain")}, nil},
		{"chain stale", connect.CodeFailedPrecondition, &syncv1.ChainStale{Chain: []byte("chain")}, nil},
		{"internal", connect.CodeInternal, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			address := startRefusingServer(t, writeRefusal(tc.code, tc.detail))

			for call, err := range map[string]error{"GetCatalog": callCatalog(t, address), "GetChallenge": callSignIn(t, address)} {
				if tc.is != nil && !errors.Is(err, tc.is) {
					t.Errorf("%s = %v, want %v", call, err, tc.is)
				}
				if got := syncprotocol.GetRequestID(err); got != requestID {
					t.Errorf("%s: request id = %q, want %q", call, got, requestID)
				}
			}
		})
	}
}

func TestReadCallErrorKeepsTheRequestIDOfTheServer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		code   connect.Code
		detail proto.Message
		is     error
	}{
		{"not allowed", connect.CodePermissionDenied, nil, syncprotocol.ErrWriteNotAllowed},
		{"no vault", connect.CodeNotFound, nil, syncprotocol.ErrNoVault},
		{"vault exists", connect.CodeAlreadyExists, nil, syncprotocol.ErrVaultExists},
		{"reservations", connect.CodeResourceExhausted, &syncv1.UploadReservationsFull{}, syncprotocol.ErrUploadReservationsFull},
		{"quota", connect.CodeResourceExhausted, &syncv1.QuotaExceeded{UsedBytes: 9, LimitBytes: 10}, nil},
		{"restricted", connect.CodePermissionDenied, &syncv1.AccountRestricted{ReasonCode: "abuse"}, nil},
		{"blob not ready", connect.CodeFailedPrecondition, &syncv1.BlobNotReady{RevisionIndex: 2}, nil},
		{"blob missing", connect.CodeNotFound, &syncv1.BlobMissing{BlobIds: [][]byte{[]byte("blob")}}, syncprotocol.ErrBlobMissing},
		{"multipart", connect.CodeFailedPrecondition, &syncv1.MultipartIncomplete{Missing: []uint32{1}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := callCatalog(t, startRefusingServer(t, writeRefusal(tc.code, tc.detail)))

			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Errorf("GetCatalog = %v, want %v", err, tc.is)
			}
			if got := syncprotocol.GetRequestID(err); got != requestID {
				t.Errorf("request id = %q, want %q", got, requestID)
			}
		})
	}
}

func writeTooManyRefusedCredentials(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Retry-After", "30")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	if _, err := w.Write([]byte(`{"code":"resource_exhausted","message":"too many refused credentials, try again later"}`)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeWithRetryAfter(code connect.Code, detail proto.Message) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		writeRefusal(code, detail)(w, r)
	}
}

func TestALimitOfTheServerReadsAsRateLimitedWithTheWaitOfTheServer(t *testing.T) {
	for name, write := range map[string]func(http.ResponseWriter, *http.Request){
		"detail":      writeWithRetryAfter(connect.CodeResourceExhausted, &syncv1.RateLimited{RetryAfterSeconds: 30}),
		"header only": writeTooManyRefusedCredentials,
	} {
		t.Run(name, func(t *testing.T) {
			address := startRefusingServer(t, write)

			for call, err := range map[string]error{"GetCatalog": callCatalog(t, address), "GetChallenge": callSignIn(t, address)} {
				if limited, ok := errors.AsType[syncprotocol.RateLimitedError](err); !ok || limited.RetryAfter != 30*time.Second {
					t.Errorf("%s = %v, want RateLimitedError after 30 seconds", call, err)
				}
				if connect.CodeOf(err) != connect.CodeResourceExhausted {
					t.Errorf("%s: code = %v, want the Connect error kept", call, connect.CodeOf(err))
				}
			}
		})
	}
}

func TestAnUnavailableServerWithRetryAfterReadsAsUnreachableAndKeepsTheWait(t *testing.T) {
	address := startRefusingServer(t, writeWithRetryAfter(connect.CodeUnavailable, nil))

	for call, err := range map[string]error{"GetCatalog": callCatalog(t, address), "GetChallenge": callSignIn(t, address)} {
		if !errors.Is(err, syncprotocol.ErrUnreachable) {
			t.Errorf("%s = %v, want ErrUnreachable", call, err)
		}
		if failure, ok := errors.AsType[*connect.Error](err); !ok || failure.Meta().Get("Retry-After") != "30" {
			t.Errorf("%s = %v, want the Retry-After of the server kept", call, err)
		}
		if errors.As(err, new(syncprotocol.RateLimitedError)) {
			t.Errorf("%s = %v, want no RateLimitedError for a server that is away", call, err)
		}
	}
}

func TestALackOfQuotaIsNoRateLimit(t *testing.T) {
	err := callCatalog(t, startRefusingServer(t, writeRefusal(connect.CodeResourceExhausted, &syncv1.QuotaExceeded{UsedBytes: 9, LimitBytes: 10})))

	if quota, ok := errors.AsType[syncprotocol.QuotaExceededError](err); !ok || quota.Used != 9 || quota.Limit != 10 {
		t.Errorf("GetCatalog = %v, want QuotaExceededError", err)
	}
	if errors.As(err, new(syncprotocol.RateLimitedError)) {
		t.Errorf("GetCatalog = %v, want no RateLimitedError", err)
	}
}

func TestAResourceExhaustedWithoutAWaitStaysTheConnectError(t *testing.T) {
	address := startRefusingServer(t, writeRefusal(connect.CodeResourceExhausted, nil))

	for call, err := range map[string]error{"GetCatalog": callCatalog(t, address), "GetChallenge": callSignIn(t, address)} {
		if errors.As(err, new(syncprotocol.RateLimitedError)) || connect.CodeOf(err) != connect.CodeResourceExhausted {
			t.Errorf("%s = %v, want the Connect error ResourceExhausted", call, err)
		}
	}
}

func getNoon() time.Time { return time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC) }

func TestALimitOfTheRelayReadsAsRateLimitedWithTheWaitOfTheServer(t *testing.T) {
	address := startRefusingServer(t, writeWithRetryAfter(connect.CodeResourceExhausted, &syncv1.RateLimited{RetryAfterSeconds: 30}))

	_, err := syncclient.NewLinkClient(address, &http.Client{}).WaitMessages(t.Context(), make([]byte, 16), syncclient.LinkSideScanner, 0, time.Second)

	if !errors.Is(err, syncprotocol.ErrRateLimited) {
		t.Errorf("WaitMessages = %v, want ErrRateLimited", err)
	}
	if limited, ok := errors.AsType[syncprotocol.RateLimitedError](err); !ok || limited.RetryAfter != 30*time.Second {
		t.Errorf("WaitMessages = %v, want RateLimitedError after 30 seconds", err)
	}
}
