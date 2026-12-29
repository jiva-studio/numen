package connection

import (
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
	connections "github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
)

func TestGetDetailReturnsAKeyOfTheCore(t *testing.T) {
	for want, failure := range map[string]error{
		"connection.addressNotUrl":      connections.CheckAddress("http://[::1"),
		"connection.addressScheme":      connections.CheckAddress("ftp://models.example"),
		"connection.addressNoHost":      connections.CheckAddress("http://"),
		"connection.addressCredentials": connections.CheckAddress("https://anna:secret@models.example"),
		"connection.addressInsecure":    connections.CheckAddressWithKey("http://models.example"),
		"connection.addressForbidden":   connections.CheckAddress("http://169.254.169.254"),
		"connection.keyMissing":         connections.ErrKeyMissing,
		"connection.unavailable":        &connections.ProviderError{Reason: connection.FailureReasonUnavailable},
		"connection.rejectedKey":        &connections.ProviderError{Reason: connection.FailureReasonRejectedKey},
		"connection.paymentRequired":    &connections.ProviderError{Reason: connection.FailureReasonPaymentRequired},
		"connection.rateLimited":        &connections.ProviderError{Reason: connection.FailureReasonRateLimited},
		"connection.invalidRequest":     &connections.ProviderError{Reason: connection.FailureReasonInvalidRequest},
	} {
		got := getDetail(failure)
		if got != want {
			t.Errorf("%v: detail = %q, want %q", failure, got, want)
		}
		if locales.GetEnglishText(got, nil) == got {
			t.Errorf("%q is no key of the core", got)
		}
	}
}

func TestErrorCodesAreProducedFromFailures(t *testing.T) {
	for want, failure := range map[v1.ErrorCode]error{
		v1.ErrorCode_ERROR_CODE_UNSPECIFIED:      nil,
		v1.ErrorCode_ERROR_CODE_NOT_FOUND:        connection.ErrNotFound,
		v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS:   connections.ErrNameTaken,
		v1.ErrorCode_ERROR_CODE_INVALID:          connection.ErrInvalidField,
		v1.ErrorCode_ERROR_CODE_TYPE_UNAVAILABLE: connection.ErrTypeUnavailable,
		v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED: connection.ErrKeyStore,
		v1.ErrorCode_ERROR_CODE_CONFLICT:         connection.ErrStaleRevision,
		v1.ErrorCode_ERROR_CODE_UNAVAILABLE:      connections.ErrProviderUnavailable,
	} {
		if got, _ := getErrorCode(failure); got != want {
			t.Errorf("%v produced %v, want %v", failure, got, want)
		}
	}
}
