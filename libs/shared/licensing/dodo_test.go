package licensing_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/shared/licensing"
)

func TestDodoBuildCheckoutURL(t *testing.T) {
	t.Parallel()
	p := licensing.NewDodoProvider()

	urlFromID, err := p.BuildCheckoutURL("pdt_sync", "")
	if err != nil {
		t.Fatalf("BuildCheckoutURL(pdt_sync) error = %v", err)
	}
	if urlFromID != "https://checkout.dodopayments.com/buy/pdt_sync" {
		t.Fatalf("BuildCheckoutURL(pdt_sync) = %q, want https://checkout.dodopayments.com/buy/pdt_sync", urlFromID)
	}
}

func TestDodoActivateValidateAndDeactivate(t *testing.T) {
	t.Parallel()
	var validState atomic.Bool
	validState.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/licenses/activate":
			body := decodeBodyMap(t, r)
			if body["license_key"] != "DODO-KEY-1" || body["name"] != "akd-workstation" {
				http.Error(w, `{"code":"BAD_REQUEST","message":"invalid payload"}`, http.StatusBadRequest)
				return
			}
			writeReply(t, w, http.StatusCreated, `{
				"id": "lki_777",
				"license_key_id": "lic_777",
				"name": "akd-workstation",
				"product": {
					"product_id": "pdt_sync",
					"name": "Numen Sync"
				}
			}`)
		case "/licenses/validate":
			body := decodeBodyMap(t, r)
			if body["license_key"] != "DODO-KEY-1" || body["license_key_instance_id"] != "lki_777" {
				http.Error(w, `{"code":"LICENSE_KEY_NOT_FOUND","message":"not found"}`, http.StatusNotFound)
				return
			}
			if validState.Load() {
				writeReply(t, w, http.StatusOK, `{"valid":true}`)
			} else {
				writeReply(t, w, http.StatusOK, `{"valid":false}`)
			}
		case "/licenses/deactivate":
			writeReply(t, w, http.StatusOK, `{"message":"License key instance deactivated successfully."}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := licensing.NewDodoProvider()
	p.Configure(srv.URL, srv.Client())

	if info := p.GetInfo(); info.ID != licensing.ProviderIDDodo {
		t.Fatalf("GetInfo().ID = %q, want %q", info.ID, licensing.ProviderIDDodo)
	}

	act, err := p.Activate(t.Context(), licensing.ActivationRequest{
		Key:          "DODO-KEY-1",
		InstanceName: "akd-workstation",
		ProductID:    "pdt_sync",
	})
	if err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	if act.InstanceID != "lki_777" || act.ProductID != "pdt_sync" || act.Status != licensing.StatusActive {
		t.Fatalf("Activate() = %+v", act)
	}

	val, err := p.Validate(t.Context(), "DODO-KEY-1", "lki_777")
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if val.Status != licensing.StatusActive {
		t.Fatalf("Validate().Status = %q, want active", val.Status)
	}

	validState.Store(false)
	valInactive, err := p.Validate(t.Context(), "DODO-KEY-1", "lki_777")
	if err != nil {
		t.Fatalf("Validate(inactive) error = %v", err)
	}
	if valInactive.Status != licensing.StatusInactive {
		t.Fatalf("Validate(inactive).Status = %q, want inactive", valInactive.Status)
	}

	if err := p.Deactivate(t.Context(), "DODO-KEY-1", "lki_777"); err != nil {
		t.Fatalf("Deactivate() error = %v", err)
	}
}

func TestDodoActivateRollsBackSlotOnProductMismatch(t *testing.T) {
	t.Parallel()
	var deactivatedInstance atomic.Pointer[string]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/licenses/activate":
			writeReply(t, w, http.StatusCreated, `{
				"id": "lki_wrong_slot",
				"product": {"product_id": "pdt_other", "name": "Other"}
			}`)
		case "/licenses/deactivate":
			body := decodeBodyMap(t, r)
			inst := body["license_key_instance_id"]
			deactivatedInstance.Store(&inst)
			writeReply(t, w, http.StatusOK, `{"message":"ok"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := licensing.NewDodoProvider()
	p.Configure(srv.URL, nil)
	_, err := p.Activate(t.Context(), licensing.ActivationRequest{
		Key:          "DODO-KEY-OTHER",
		InstanceName: "akd-workstation",
		ProductID:    "pdt_expected",
	})
	if !errors.Is(err, licensing.ErrProductMismatch) {
		t.Fatalf("Activate() error = %v, want ErrProductMismatch", err)
	}
	if gotID := deactivatedInstance.Load(); gotID == nil || *gotID != "lki_wrong_slot" {
		t.Fatalf("deactivated instance = %v, want lki_wrong_slot", gotID)
	}
}

func TestDodoErrorClassification(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantErr    error
	}{
		{
			name:       "limit reached 422",
			statusCode: http.StatusUnprocessableEntity,
			body:       `{"code":"LICENSE_KEY_LIMIT_REACHED","message":"License key activation limit reached"}`,
			wantErr:    licensing.ErrActivationLimitReached,
		},
		{
			name:       "not active 403",
			statusCode: http.StatusForbidden,
			body:       `{"code":"LICENSE_KEY_NOT_ACTIVE","message":"License key is not active"}`,
			wantErr:    licensing.ErrLicenseDisabled,
		},
		{
			name:       "not found 404",
			statusCode: http.StatusNotFound,
			body:       `{"code":"LICENSE_KEY_NOT_FOUND","message":"License key not found"}`,
			wantErr:    licensing.ErrLicenseNotFound,
		},
		{
			name:       "server error 503",
			statusCode: http.StatusServiceUnavailable,
			body:       `{"message":"temporarily unavailable"}`,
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

			p := licensing.NewDodoProvider()
			p.Configure(srv.URL, nil)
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

func TestDodoConfigureUsesCustomClient(t *testing.T) {
	t.Parallel()
	var gotURL string
	p := licensing.NewDodoProvider()
	p.Configure("https://custom.dodopayments.com/", fakeHTTPDoer{
		do: func(req *http.Request) (*http.Response, error) {
			gotURL = req.URL.String()
			return newResponse(http.StatusOK, `{"id":"lki_1","product":{"product_id":"pdt_1"}}`), nil
		},
	})
	act, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
	if err != nil {
		t.Fatalf("Activate() error = %v", err)
	}
	if gotURL != "https://custom.dodopayments.com/licenses/activate" {
		t.Fatalf("request URL = %q, want https://custom.dodopayments.com/licenses/activate", gotURL)
	}
	if act.InstanceID != "lki_1" {
		t.Fatalf("InstanceID = %q, want lki_1", act.InstanceID)
	}
}

func TestDodoActivateValidatesInputsAndResponseEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("missing key or instance name", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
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
		netErr := errors.New("connection reset")
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return nil, netErr
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
		if !errors.Is(err, licensing.ErrProviderUnavailable) || !errors.Is(err, netErr) {
			t.Fatalf("Activate() error = %v, want ErrProviderUnavailable wrapping %v", err, netErr)
		}
	})

	t.Run("status code bounds 199 and 300 fail while 200 succeeds", func(t *testing.T) {
		t.Parallel()
		for _, code := range []int{199, http.StatusMultipleChoices} {
			p := licensing.NewDodoProvider()
			p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
				do: func(_ *http.Request) (*http.Response, error) {
					return newResponse(code, `{"message":"unexpected"}`), nil
				},
			})
			if _, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"}); !errors.Is(err, licensing.ErrProviderUnavailable) {
				t.Fatalf("Activate(code=%d) error = %v, want ErrProviderUnavailable", code, err)
			}
		}

		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{"id":"lki_200","product":{"product_id":"pdt_1"}}`), nil
			},
		})
		act, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
		if err != nil || act.InstanceID != "lki_200" {
			t.Fatalf("Activate(200) = (%+v, %v), want success", act, err)
		}
	})

	t.Run("invalid json response", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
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
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{"id":"lki_1","product":{"product_id":""}}`), nil
			},
		})
		if _, err := p.Activate(t.Context(), licensing.ActivationRequest{
			Key: "KEY", InstanceName: "host", ProductID: "pdt_expected",
		}); err != nil {
			t.Fatalf("Activate(empty actual product_id) error = %v, want nil", err)
		}
	})

	t.Run("product mismatch without instance id skips deactivate", func(t *testing.T) {
		t.Parallel()
		deactivateCalled := false
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "/deactivate") {
					deactivateCalled = true
				}
				return newResponse(http.StatusOK, `{"id":"","product":{"product_id":"pdt_other"}}`), nil
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{
			Key: "KEY", InstanceName: "host", ProductID: "pdt_expected",
		})
		if !errors.Is(err, licensing.ErrProductMismatch) {
			t.Fatalf("Activate() error = %v, want ErrProductMismatch", err)
		}
		if deactivateCalled {
			t.Fatal("Deactivate should not be called when instance id is empty")
		}
	})

	t.Run("missing instance id and invalid expires_at", func(t *testing.T) {
		t.Parallel()
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{"id":"   ","product":{"product_id":"pdt_1"}}`), nil
			},
		})
		if _, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"}); !errors.Is(err, licensing.ErrProviderUnavailable) {
			t.Fatalf("Activate(missing id) error = %v, want ErrProviderUnavailable", err)
		}

		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(http.StatusOK, `{"id":"lki_1","expires_at":"not-a-date","product":{"product_id":"pdt_1"}}`), nil
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{Key: "KEY", InstanceName: "host"})
		if !errors.Is(err, licensing.ErrProviderUnavailable) {
			t.Fatalf("Activate(bad expires_at) error = %v, want ErrProviderUnavailable", err)
		}
		if parseErr, ok := errors.AsType[*time.ParseError](err); !ok || parseErr == nil {
			t.Fatalf("Activate(bad expires_at) error = %v, want wrapped *time.ParseError", err)
		}
	})
}

func TestDodoActivateMismatchCleanupUsesTenSecondTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var gotDeadline time.Time
		var hasDeadline bool
		p := licensing.NewDodoProvider()
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "/activate") {
					return newResponse(http.StatusCreated, `{"id":"lki_bad","product":{"product_id":"pdt_other"}}`), nil
				}
				gotDeadline, hasDeadline = req.Context().Deadline()
				return newResponse(http.StatusOK, `{"message":"ok"}`), nil
			},
		})
		_, err := p.Activate(t.Context(), licensing.ActivationRequest{
			Key: "KEY", InstanceName: "host", ProductID: "pdt_expected",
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

func TestDodoValidateHandlesErrorsAndEdgeCases(t *testing.T) {
	t.Parallel()
	p := licensing.NewDodoProvider()

	if _, err := p.Validate(t.Context(), "", "lki_1"); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("Validate(empty key) = %v, want ErrInvalidArgument", err)
	}
	if _, err := p.Validate(t.Context(), "KEY", ""); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("Validate(empty instance) = %v, want ErrInvalidArgument", err)
	}

	netErr := errors.New("timeout")
	p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
		do: func(_ *http.Request) (*http.Response, error) {
			return nil, netErr
		},
	})
	if _, err := p.Validate(t.Context(), "KEY", "lki_1"); !errors.Is(err, netErr) {
		t.Fatalf("Validate(transport) = %v, want %v", err, netErr)
	}

	for _, tc := range []struct {
		code    int
		wantErr error
	}{
		{199, licensing.ErrProviderUnavailable},
		{http.StatusMultipleChoices, licensing.ErrProviderUnavailable},
		{http.StatusNotFound, licensing.ErrProviderUnavailable},
	} {
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(tc.code, `{"message":"err"}`), nil
			},
		})
		if _, err := p.Validate(t.Context(), "KEY", "lki_1"); !errors.Is(err, tc.wantErr) {
			t.Fatalf("Validate(code=%d) = %v, want %v", tc.code, err, tc.wantErr)
		}
	}

	p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
		do: func(_ *http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, `{bad`), nil
		},
	})
	_, err := p.Validate(t.Context(), "KEY", "lki_1")
	if !errors.Is(err, licensing.ErrProviderUnavailable) {
		t.Fatalf("Validate(bad json) = %v, want ErrProviderUnavailable", err)
	}
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
		t.Fatalf("Validate(bad json) = %v, want wrapped *json.SyntaxError", err)
	}

	p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
		do: func(_ *http.Request) (*http.Response, error) {
			return newResponse(http.StatusOK, `{"valid":true,"expires_at":"invalid"}`), nil
		},
	})
	_, err = p.Validate(t.Context(), "KEY", "lki_1")
	if !errors.Is(err, licensing.ErrProviderUnavailable) {
		t.Fatalf("Validate(bad expires_at) = %v, want ErrProviderUnavailable", err)
	}
	if parseErr, ok := errors.AsType[*time.ParseError](err); !ok || parseErr == nil {
		t.Fatalf("Validate(bad expires_at) = %v, want wrapped *time.ParseError", err)
	}
}

func TestDodoDeactivateHandlesErrorsAndStatusBounds(t *testing.T) {
	t.Parallel()
	p := licensing.NewDodoProvider()

	if err := p.Deactivate(t.Context(), "", "lki_1"); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("Deactivate(empty key) = %v, want ErrInvalidArgument", err)
	}
	if err := p.Deactivate(t.Context(), "KEY", ""); !errors.Is(err, licensing.ErrInvalidArgument) {
		t.Fatalf("Deactivate(empty instance) = %v, want ErrInvalidArgument", err)
	}

	netErr := errors.New("broken pipe")
	p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
		do: func(_ *http.Request) (*http.Response, error) {
			return nil, netErr
		},
	})
	if err := p.Deactivate(t.Context(), "KEY", "lki_1"); !errors.Is(err, netErr) {
		t.Fatalf("Deactivate(transport) = %v, want %v", err, netErr)
	}

	for _, tc := range []struct {
		code    int
		wantErr error
	}{
		{199, licensing.ErrProviderUnavailable},
		{http.StatusMultipleChoices, licensing.ErrProviderUnavailable},
		{http.StatusNotFound, licensing.ErrProviderUnavailable},
	} {
		p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
			do: func(_ *http.Request) (*http.Response, error) {
				return newResponse(tc.code, `{"message":"fail"}`), nil
			},
		})
		if err := p.Deactivate(t.Context(), "KEY", "lki_1"); !errors.Is(err, tc.wantErr) {
			t.Fatalf("Deactivate(code=%d) = %v, want %v", tc.code, err, tc.wantErr)
		}
	}
}

func TestDodoErrorClassificationAndMessageExtraction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		code        int
		body        string
		wantErr     error
		wantContain string
	}{
		{
			name:        "limit reached by code only",
			code:        http.StatusInternalServerError,
			body:        `{"code":"LICENSE_KEY_LIMIT_REACHED","message":"limit hit"}`,
			wantErr:     licensing.ErrActivationLimitReached,
			wantContain: "limit hit",
		},
		{
			name:        "422 status under an unknown code is unavailable",
			code:        http.StatusUnprocessableEntity,
			body:        `{"code":"OTHER","message":"unprocessable"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "unprocessable",
		},
		{
			name:        "expired by code only",
			code:        http.StatusInternalServerError,
			body:        `{"code":"LICENSE_KEY_EXPIRED","message":"past due"}`,
			wantErr:     licensing.ErrLicenseExpired,
			wantContain: "past due",
		},
		{
			name:        "410 status under an unknown code is unavailable",
			code:        http.StatusGone,
			body:        `{"code":"OTHER","message":"gone"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "gone",
		},
		{
			name:        "a message that says expired under an unknown code is no expiry",
			code:        http.StatusInternalServerError,
			body:        `{"code":"OTHER","message":"subscription expired"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "subscription expired",
		},
		{
			name:        "not active by code only",
			code:        http.StatusInternalServerError,
			body:        `{"code":"LICENSE_KEY_NOT_ACTIVE","message":"inactive key"}`,
			wantErr:     licensing.ErrLicenseDisabled,
			wantContain: "inactive key",
		},
		{
			name:        "403 status under an unknown code is unavailable",
			code:        http.StatusForbidden,
			body:        `{"code":"OTHER","message":"forbidden key"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "forbidden key",
		},
		{
			name:        "not found by code only",
			code:        http.StatusInternalServerError,
			body:        `{"code":"LICENSE_KEY_NOT_FOUND","message":"missing key"}`,
			wantErr:     licensing.ErrLicenseNotFound,
			wantContain: "missing key",
		},
		{
			name:        "404 status under an unknown code is unavailable",
			code:        http.StatusNotFound,
			body:        `{"code":"OTHER","message":"not here"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "not here",
		},
		{
			name:        "400 status under an unknown code is unavailable",
			code:        http.StatusBadRequest,
			body:        `{"code":"BAD","message":"bad request"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "bad request",
		},
		{
			name:        "code only with empty message uses code as message",
			code:        http.StatusInternalServerError,
			body:        `{"code":"LICENSE_KEY_NOT_FOUND","message":""}`,
			wantErr:     licensing.ErrLicenseNotFound,
			wantContain: "LICENSE_KEY_NOT_FOUND",
		},
		{
			name:        "message only with empty code",
			code:        http.StatusBadRequest,
			body:        `{"code":"","message":"message only"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "message only",
		},
		{
			name:        "json with empty code and message falls back to raw",
			code:        http.StatusInternalServerError,
			body:        `{"code":"","message":""}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: `{"code":"","message":""}`,
		},
		{
			name:        "an unknown code is reported with the status, the code and the body",
			code:        http.StatusNotFound,
			body:        `{"code":"OTHER","message":"not here"}`,
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: `http 404, code "OTHER": not here (body {"code":"OTHER","message":"not here"})`,
		},
		{
			name:        "plain text body",
			code:        http.StatusInternalServerError,
			body:        "  gateway error  ",
			wantErr:     licensing.ErrProviderUnavailable,
			wantContain: "gateway error",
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
			p := licensing.NewDodoProvider()
			p.Configure("https://live.dodopayments.com", fakeHTTPDoer{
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
