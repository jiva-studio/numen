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

// startRefusingServer answers every call with the bytes write puts on the wire.
func startRefusingServer(t *testing.T, write func(w http.ResponseWriter, r *http.Request)) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(write))
	t.Cleanup(server.Close)
	return server.URL
}

// writeRefusal answers as the observe interceptor of the sync server does: the Connect error with the id of the call in its meta.
func writeRefusal(code connect.Code, detail proto.Message) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		failure := connect.NewError(code, errors.New("refused"))
		if detail != nil {
			if value, err := connect.NewErrorDetail(detail); err == nil {
				failure.AddDetail(value)
			}
		}
		failure.Meta().Set("X-Request-Id", requestID)
		_ = connect.NewErrorWriter().Write(w, r, failure)
	}
}

func callCatalog(t *testing.T, address string) error {
	t.Helper()
	_, err := syncclient.NewCatalogClient(address, &http.Client{}, func() string { return "token" }).GetCatalog(t.Context(), 0)
	return err
}

func callSignIn(t *testing.T, address string) error {
	t.Helper()
	_, err := syncclient.NewSignInClient(address, &http.Client{}, time.Now).GetChallenge(t.Context(), make([]byte, 32))
	return err
}

func TestARefusalKeepsTheRequestIDOfTheServer(t *testing.T) {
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

func TestARefusalOfASessionCallKeepsTheRequestIDOfTheServer(t *testing.T) {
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
