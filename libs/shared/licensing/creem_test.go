package licensing_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/shared/licensing"
)

type fakeHTTPDoer struct {
	do func(req *http.Request) (*http.Response, error)
}

func (f fakeHTTPDoer) Do(req *http.Request) (*http.Response, error) {
	return f.do(req)
}

func newResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func writeReply(t *testing.T, w http.ResponseWriter, statusCode int, body string) {
	t.Helper()
	w.WriteHeader(statusCode)
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("write response: %v", err)
	}
}

func decodeBodyMap(t *testing.T, r *http.Request) map[string]string {
	t.Helper()
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Errorf("decode request body: %v", err)
	}
	return body
}

func TestCreemBuildCheckoutURL(t *testing.T) {
	t.Parallel()
	p := licensing.NewCreemProvider()

	urlFromID, err := p.BuildCheckoutURL("prod_12345", "")
	if err != nil {
		t.Fatalf("BuildCheckoutURL(prod_12345) error = %v", err)
	}
	if urlFromID != "https://creem.io/payment/prod_12345" {
		t.Fatalf("BuildCheckoutURL(prod_12345) = %q, want https://creem.io/payment/prod_12345", urlFromID)
	}

	explicitURL, err := p.BuildCheckoutURL("prod_12345", "https://custom.example.com/pay/123")
	if err != nil {
		t.Fatalf("BuildCheckoutURL(explicit) error = %v", err)
	}
	if explicitURL != "https://custom.example.com/pay/123" {
		t.Fatalf("BuildCheckoutURL(explicit) = %q, want https://custom.example.com/pay/123", explicitURL)
	}

	if _, err := p.BuildCheckoutURL("", "http://insecure.example.com"); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("BuildCheckoutURL(http) error = %v, want ErrInvalidArgument", err)
	}
	if _, err := p.BuildCheckoutURL("", ""); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("BuildCheckoutURL(empty) error = %v, want ErrInvalidArgument", err)
	}
}

func TestCreemActivateValidateAndDeactivate(t *testing.T) {
	t.Parallel()
	var sawAPIKey atomic.Pointer[string]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headerVal := r.Header.Get("X-Api-Key")
		sawAPIKey.Store(&headerVal)
		switch r.URL.Path {
		case "/v1/licenses/activate":
			body := decodeBodyMap(t, r)
			if body["key"] != "CREEM-KEY-1" || body["instance_name"] != "akd-laptop" {
				http.Error(w, `{"error":"Bad Request","message":["invalid payload"]}`, http.StatusBadRequest)
				return
			}
			writeReply(t, w, http.StatusOK, `{
				"id": "lic_1",
				"product_id": "prod_sync",
				"status": "active",
				"expires_at": "2027-01-15T12:00:00Z",
				"instance": {
					"id": "li_999",
					"name": "akd-laptop",
					"status": "active"
				}
			}`)
		case "/v1/licenses/validate":
			writeReply(t, w, http.StatusOK, `{
				"id": "lic_1",
				"product_id": "prod_sync",
				"status": "active",
				"expires_at": "2027-02-15T12:00:00Z",
				"instance": {
					"id": "li_999",
					"status": "active"
				}
			}`)
		case "/v1/licenses/deactivate":
			writeReply(t, w, http.StatusOK, `{"id":"lic_1","status":"inactive"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := licensing.NewCreemProvider()
	p.Configure(srv.URL, "creem_test_secret", srv.Client())

	if info := p.GetInfo(); info.ID != licensing.ProviderIDCreem {
		t.Fatalf("GetInfo().ID = %q, want %q", info.ID, licensing.ProviderIDCreem)
	}

	act, err := p.Activate(t.Context(), licensing.ActivationRequest{
		Key:          "  CREEM-KEY-1 \n",
		InstanceName: "akd-laptop",
		ProductID:    "prod_sync",
	})
	if err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	if gotKey := sawAPIKey.Load(); gotKey == nil || *gotKey != "creem_test_secret" {
		t.Fatalf("x-api-key = %v, want creem_test_secret", gotKey)
	}
	if act.InstanceID != "li_999" || act.Status != licensing.StatusActive || act.ProductID != "prod_sync" {
		t.Fatalf("Activate() = %+v", act)
	}
	wantExp := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	if act.ExpiresAt == nil || !act.ExpiresAt.Equal(wantExp) {
		t.Fatalf("Activate().ExpiresAt = %v, want %v", act.ExpiresAt, wantExp)
	}

	val, err := p.Validate(t.Context(), "CREEM-KEY-1", "li_999")
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if val.Status != licensing.StatusActive || val.ExpiresAt == nil {
		t.Fatalf("Validate() = %+v", val)
	}

	if err := p.Deactivate(t.Context(), "CREEM-KEY-1", "li_999"); err != nil {
		t.Fatalf("Deactivate() error = %v", err)
	}
}

func TestCreemActivateRollsBackSlotOnProductMismatch(t *testing.T) {
	t.Parallel()
	var deactivatedInstance atomic.Pointer[string]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/licenses/activate":
			writeReply(t, w, http.StatusOK, `{
				"id": "lic_wrong",
				"product_id": "prod_other",
				"status": "active",
				"instance": {"id": "li_wrong_slot", "status": "active"}
			}`)
		case "/v1/licenses/deactivate":
			body := decodeBodyMap(t, r)
			inst := body["instance_id"]
			deactivatedInstance.Store(&inst)
			writeReply(t, w, http.StatusOK, `{"status":"inactive"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := licensing.NewCreemProvider()
	p.Configure(srv.URL, "", nil)
	_, err := p.Activate(t.Context(), licensing.ActivationRequest{
		Key:          "CREEM-KEY-OTHER",
		InstanceName: "akd-laptop",
		ProductID:    "prod_expected",
	})
	if !errors.Is(err, licensing.ErrProductMismatch) {
		t.Fatalf("Activate() error = %v, want ErrProductMismatch", err)
	}
	if gotID := deactivatedInstance.Load(); gotID == nil || *gotID != "li_wrong_slot" {
		t.Fatalf("deactivated instance = %v, want li_wrong_slot", gotID)
	}
}

func TestCreemErrorClassification(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantErr    error
	}{
		{
			name:       "not found 404",
			statusCode: http.StatusNotFound,
			body:       `{"error":"Not Found","message":["License not found"]}`,
			wantErr:    licensing.ErrLicenseNotFound,
		},
		{
			name:       "expired 410",
			statusCode: http.StatusGone,
			body:       `{"error":"Gone","message":["License has expired"]}`,
			wantErr:    licensing.ErrLicenseExpired,
		},
		{
			name:       "activation limit 403",
			statusCode: http.StatusForbidden,
			body:       `{"error":"Forbidden","message":["Activation limit reached"]}`,
			wantErr:    licensing.ErrActivationLimitReached,
		},
		{
			name:       "disabled 400",
			statusCode: http.StatusBadRequest,
			body:       `{"error":"Bad Request","message":["License is disabled"]}`,
			wantErr:    licensing.ErrLicenseDisabled,
		},
		{
			name:       "rate limited 429",
			statusCode: http.StatusTooManyRequests,
			body:       `{"error":"Too Many Requests"}`,
			wantErr:    licensing.ErrProviderUnavailable,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeReply(t, w, tc.statusCode, tc.body)
			}))
			defer srv.Close()

			p := licensing.NewCreemProvider()
			p.Configure(srv.URL, "", nil)
			_, err := p.Activate(t.Context(), licensing.ActivationRequest{
				Key:          "KEY",
				InstanceName: "machine",
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Activate() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestCreemConfigureSelectsTestAPIBaseAndCustomClient(t *testing.T) {
	t.Parallel()
	var gotURL, gotKey string
	client := fakeHTTPDoer{
		do: func(req *http.Request) (*http.Response, error) {
			gotURL = req.URL.String()
			gotKey = req.Header.Get("X-Api-Key")
			return newResponse(http.StatusOK, `{"status":"active","instance":{"id":"li_1","status":"active"}}`), nil
		},
	}

	p := licensing.NewCreemProvider()
	p.Configure("", "creem_test_key_123", client)
	if _, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"}); err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	if gotURL != "https://test-api.creem.io/v1/licenses/activate" {
		t.Fatalf("request URL = %q, want test API base", gotURL)
	}
	if gotKey != "creem_test_key_123" {
		t.Fatalf("x-api-key = %q, want creem_test_key_123", gotKey)
	}

	pLive := licensing.NewCreemProvider()
	pLive.Configure("", "creem_live_key_456", client)
	if _, err := pLive.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"}); err != nil {
		t.Fatalf("Activate(live) error = %v", err)
	}
	if gotURL != "https://api.creem.io/v1/licenses/activate" {
		t.Fatalf("live request URL = %q, want live API base", gotURL)
	}
}

func TestCreemActivateValidatesInputsAndResponseEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("missing key or instance name", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				t.Fatal("Do should not be called for invalid arguments")
				return nil, nil
			},
		})
		for _, req := range []licensing.ActivationRequest{
			{Key: "", InstanceName: "host"},
			{Key: "KEY", InstanceName: ""},
			{Key: "   ", InstanceName: "   "},
		} {
			if _, err := p.Activate(t.Context(), req); !errors.Is(err, licensing.ErrInvalidArgument) {
				t.Fatalf("Activate(%+v) error = %v, want ErrInvalidArgument", req, err)
			}
		}
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()
		netErr := errors.New("dial tcp failed")
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return nil, netErr
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
		if !errors.Is(err, licensing.ErrProviderUnavailable) || !errors.Is(err, netErr) {
			t.Fatalf("Activate() error = %v, want ErrProviderUnavailable wrapping %v", err, netErr)
		}
	})

	t.Run("status code bounds 199 and 300 fail while 299 succeeds", func(t *testing.T) {
		t.Parallel()
		for _, statusCode := range []int{199, http.StatusMultipleChoices} {
			p := licensing.NewCreemProvider()
			p.Configure("https://api.creem.io", "", fakeHTTPDoer{
				do: func(_ *http.Request) (*http.Response, error) {
					return newResponse(statusCode, `{"error":"unexpected"}`), nil
				},
			})
			_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
			if !errors.Is(err, licensing.ErrProviderUnavailable) {
				t.Fatalf("Activate(code=%d) error = %v, want ErrProviderUnavailable", statusCode, err)
			}
		}

		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(299, `{"status":"active","product_id":"prod_1","instance":{"id":"li_1","status":"active"}}`), nil
			},
		})
		act, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
		if err != nil || act.InstanceID != "li_1" {
			t.Fatalf("Activate(299) = (%+v, %v), want success", act, err)
		}
	})

	t.Run("invalid json response", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{bad-json`), nil
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
		if !errors.Is(err, licensing.ErrProviderUnavailable) {
			t.Fatalf("Activate(bad json) error = %v, want ErrProviderUnavailable", err)
		}
		if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
			t.Fatalf("Activate(bad json) error = %v, want wrapped *json.SyntaxError", err)
		}
	})

	t.Run("product id empty on either side succeeds", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{"status":"active","product_id":"","instance":{"id":"li_1","status":"active"}}`), nil
			},
		})
		if _, err := p.Activate(t.Context(), licensing.ActivationRequest{
			Key: "KEY", InstanceName: "host", ProductID: "prod_expected",
		}); err != nil {
			t.Fatalf("Activate(empty response product_id) error = %v, want nil", err)
		}
	})

	t.Run("product mismatch without instance id skips deactivate", func(t *testing.T) {
		t.Parallel()
		deactivateCalled := false
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "/deactivate") {
					deactivateCalled = true
				}
				return newResponse(http.StatusOK, `{"status":"active","product_id":"prod_other"}`), nil
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{
			Key: "KEY", InstanceName: "host", ProductID: "prod_expected",
		})
		if !errors.Is(err, licensing.ErrProductMismatch) {
			t.Fatalf("Activate() error = %v, want ErrProductMismatch", err)
		}
		if deactivateCalled {
			t.Fatal("Deactivate should not be called when instance id is empty")
		}
	})

	t.Run("inactive status missing instance id and invalid expires_at", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name      string
			body      string
			wantErr   error
			wantParse bool
		}{
			{
				name:    "expired license status",
				body:    `{"status":"expired","instance":{"id":"li_1","status":"active"}}`,
				wantErr: licensing.ErrLicenseExpired,
			},
			{
				name:    "disabled instance status",
				body:    `{"status":"active","instance":{"id":"li_1","status":"disabled"}}`,
				wantErr: licensing.ErrLicenseDisabled,
			},
			{
				name:    "missing instance id",
				body:    `{"status":"active"}`,
				wantErr: licensing.ErrProviderUnavailable,
			},
			{
				name:      "invalid expires_at",
				body:      `{"status":"active","expires_at":"not-a-date","instance":{"id":"li_1","status":"active"}}`,
				wantErr:   licensing.ErrProviderUnavailable,
				wantParse: true,
			},
		}
		for _, tc := range cases {
			p := licensing.NewCreemProvider()
			p.Configure("https://api.creem.io", "", fakeHTTPDoer{
				do: func(_ *http.Request) (*http.Response, error) {
					return newResponse(http.StatusOK, tc.body), nil
				},
			})
			_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("%s: error = %v, want %v", tc.name, err, tc.wantErr)
			}
			if tc.wantParse {
				if parseErr, ok := errors.AsType[*time.ParseError](err); !ok || parseErr == nil {
					t.Fatalf("%s: error = %v, want wrapped *time.ParseError", tc.name, err)
				}
			}
		}
	})
}

func TestCreemActivateMismatchCleanupUsesTenSecondTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var gotDeadline time.Time
		var hasDeadline bool
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "/activate") {
					return newResponse(http.StatusOK, `{"status":"active","product_id":"prod_other","instance":{"id":"li_bad","status":"active"}}`), nil
				}
				gotDeadline, hasDeadline = req.Context().Deadline()
				return newResponse(http.StatusOK, `{"status":"inactive"}`), nil
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{
			Key: "KEY", InstanceName: "host", ProductID: "prod_expected",
		})
		if !errors.Is(err, licensing.ErrProductMismatch) {
			t.Fatalf("Activate() error = %v, want ErrProductMismatch", err)
		}
		wantDeadline := time.Date(2000, 1, 1, 0, 0, 10, 0, time.UTC)
		if !hasDeadline || !gotDeadline.Equal(wantDeadline) {
			t.Fatalf("cleanup deadline = (%v, %v), want %v", gotDeadline, hasDeadline, wantDeadline)
		}
	})
}

func TestCreemValidateHandlesErrorsAndStatuses(t *testing.T) {
	t.Parallel()

	t.Run("missing key or instance id", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewCreemProvider()
		if _, err := p.Validate(t.Context(), "", "li_1"); !errors.Is(err, licensing.ErrInvalidArgument) {
			t.Fatalf("Validate(empty key) = %v, want ErrInvalidArgument", err)
		}
		if _, err := p.Validate(t.Context(), "KEY", ""); !errors.Is(err, licensing.ErrInvalidArgument) {
			t.Fatalf("Validate(empty instance) = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("transport and http status errors", func(t *testing.T) {
		t.Parallel()
		netErr := errors.New("reset by peer")
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return nil, netErr
			},
		})
		if _, err := p.Validate(t.Context(), "KEY", "li_1"); !errors.Is(err, netErr) {
			t.Fatalf("Validate(transport) = %v, want %v", err, netErr)
		}

		for _, tc := range []struct {
			code    int
			wantErr error
		}{
			{199, licensing.ErrProviderUnavailable},
			{http.StatusMultipleChoices, licensing.ErrProviderUnavailable},
			{http.StatusNotFound, licensing.ErrLicenseNotFound},
		} {
			p.Configure("https://api.creem.io", "", fakeHTTPDoer{
				do: func(_ *http.Request) (*http.Response, error) {
					return newResponse(tc.code, `{"error":"err"}`), nil
				},
			})
			if _, err := p.Validate(t.Context(), "KEY", "li_1"); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate(code=%d) = %v, want %v", tc.code, err, tc.wantErr)
			}
		}
	})

	t.Run("invalid json and expires_at", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewCreemProvider()
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{bad`), nil
			},
		})
		_, err := p.Validate(t.Context(), "KEY", "li_1")
		if !errors.Is(err, licensing.ErrProviderUnavailable) {
			t.Fatalf("Validate(bad json) = %v, want ErrProviderUnavailable", err)
		}
		if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
			t.Fatalf("Validate(bad json) = %v, want wrapped *json.SyntaxError", err)
		}

		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{"status":"active","expires_at":"invalid"}`), nil
			},
		})
		_, err = p.Validate(t.Context(), "KEY", "li_1")
		if !errors.Is(err, licensing.ErrProviderUnavailable) {
			t.Fatalf("Validate(bad expires_at) = %v, want ErrProviderUnavailable", err)
		}
		if parseErr, ok := errors.AsType[*time.ParseError](err); !ok || parseErr == nil {
			t.Fatalf("Validate(bad expires_at) = %v, want wrapped *time.ParseError", err)
		}
	})

	t.Run("status resolution across license and instance fields", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			body       string
			wantStatus licensing.Status
		}{
			{`{"status":"expired"}`, licensing.StatusExpired},
			{`{"status":"active"}`, licensing.StatusActive},
			{`{"status":"active","instance":{"id":"li_1","status":""}}`, licensing.StatusActive},
			{`{"status":"active","instance":{"id":"li_1","status":"disabled"}}`, licensing.StatusDisabled},
			{`{"status":"active","instance":{"id":"li_1","status":"active"}}`, licensing.StatusActive},
		}
		for _, tc := range cases {
			p := licensing.NewCreemProvider()
			p.Configure("https://api.creem.io", "", fakeHTTPDoer{
				do: func(_ *http.Request) (*http.Response, error) {
					return newResponse(http.StatusOK, tc.body), nil
				},
			})
			val, err := p.Validate(t.Context(), "KEY", "li_1")
			if err != nil {
				t.Fatalf("Validate(%s) error = %v", tc.body, err)
			}
			if val.Status != tc.wantStatus {
				t.Fatalf("Validate(%s).Status = %q, want %q", tc.body, val.Status, tc.wantStatus)
			}
		}
	})
}

func TestCreemDeactivateHandlesErrorsAndStatusBounds(t *testing.T) {
	t.Parallel()
	p := licensing.NewCreemProvider()

	if err := p.Deactivate(t.Context(), "", "li_1"); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("Deactivate(empty key) = %v, want ErrInvalidArgument", err)
	}
	if err := p.Deactivate(t.Context(), "KEY", ""); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("Deactivate(empty instance) = %v, want ErrInvalidArgument", err)
	}

	netErr := errors.New("eof")
	p.Configure("https://api.creem.io", "", fakeHTTPDoer{
		do: func(_ *http.Request) (*http.Response, error) {
			return nil, netErr
		},
	})
	if err := p.Deactivate(t.Context(), "KEY", "li_1"); !errors.Is(err, netErr) {
		t.Fatalf("Deactivate(transport) = %v, want %v", err, netErr)
	}

	for _, tc := range []struct {
		code    int
		wantErr error
	}{
		{199, licensing.ErrProviderUnavailable},
		{http.StatusMultipleChoices, licensing.ErrProviderUnavailable},
		{http.StatusNotFound, licensing.ErrLicenseNotFound},
	} {
		p.Configure("https://api.creem.io", "", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(tc.code, `{"error":"fail"}`), nil
			},
		})
		if err := p.Deactivate(t.Context(), "KEY", "li_1"); !errors.Is(err, tc.wantErr) {
			t.Fatalf("Deactivate(code=%d) = %v, want %v", tc.code, err, tc.wantErr)
		}
	}
}

func TestCreemErrorClassificationAndMessageExtraction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		code        int
		body        string
		wantErr     error
		wantContain string
	}{
		{
			name:        "422 fallback to limit reached",
			code:        http.StatusUnprocessableEntity,
			body:        `{"message":"unprocessable"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "unprocessable",
		},
		{
			name:        "422 expired message",
			code:        http.StatusUnprocessableEntity,
			body:        `{"message":"key expired"}`,
			wantErr:     licensing.ErrLicenseExpired,
			wantContain: "key expired",
		},
		{
			name:        "403 limit keyword only",
			code:        http.StatusForbidden,
			body:        `{"message":"device limit reached"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "device limit reached",
		},
		{
			name:        "403 cap keyword only",
			code:        http.StatusForbidden,
			body:        `{"message":"seat cap exceeded"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "seat cap exceeded",
		},
		{
			name:        "403 activation keyword only",
			code:        http.StatusForbidden,
			body:        `{"message":"activation blocked"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "activation blocked",
		},
		{
			name:        "403 fallback to disabled",
			code:        http.StatusForbidden,
			body:        `{"message":"revoked by owner"}`,
			wantErr:     licensing.ErrLicenseDisabled,
			wantContain: "revoked by owner",
		},
		{
			name:        "400 limit keyword",
			code:        http.StatusBadRequest,
			body:        `{"message":"limit reached"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "limit reached",
		},
		{
			name:        "400 max keyword",
			code:        http.StatusBadRequest,
			body:        `{"message":"max seats used"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "max seats used",
		},
		{
			name:        "400 expired keyword",
			code:        http.StatusBadRequest,
			body:        `{"message":"subscription expired"}`,
			wantErr:     licensing.ErrLicenseExpired,
			wantContain: "subscription expired",
		},
		{
			name:        "400 not found keyword",
			code:        http.StatusBadRequest,
			body:        `{"message":"key not found"}`,
			wantErr:     licensing.ErrLicenseNotFound,
			wantContain: "key not found",
		},
		{
			name:        "json message array joins with semicolon",
			code:        http.StatusBadRequest,
			body:        `{"message":["first reason","second reason"]}`,
			wantErr:     licensing.ErrLicenseDisabled,
			wantContain: "first reason; second reason",
		},
		{
			name:        "empty message array falls back to error field",
			code:        http.StatusBadRequest,
			body:        `{"message":[],"error":"ArrayFallback"}`,
			wantErr:     licensing.ErrLicenseDisabled,
			wantContain: "ArrayFallback",
		},
		{
			name:        "empty string message falls back to error field",
			code:        http.StatusBadRequest,
			body:        `{"message":"","error":"EmptyStringFallback"}`,
			wantErr:     licensing.ErrLicenseDisabled,
			wantContain: "EmptyStringFallback",
		},
		{
			name:        "non-string message falls back to error field",
			code:        http.StatusBadRequest,
			body:        `{"message":123,"error":"NumericFallback"}`,
			wantErr:     licensing.ErrLicenseDisabled,
			wantContain: "NumericFallback",
		},
		{
			name:        "plain text body",
			code:        http.StatusInternalServerError,
			body:        "  upstream timeout  ",
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "upstream timeout",
		},
		{
			name:        "empty body defaults to request failed",
			code:        http.StatusInternalServerError,
			body:        "   ",
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "request failed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := licensing.NewCreemProvider()
			p.Configure("https://api.creem.io", "", fakeHTTPDoer{
				do: func(_ *http.Request) (*http.Response, error) {
					return newResponse(tc.code, tc.body), nil
				},
			})
			_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantContain) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantContain)
			}
		})
	}
}
