package accountprotocol

import (
	"errors"

	"connectrpc.com/connect"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

// ReadStorePurchaseError is ReadError for the calls about a purchase in an app store: a server of another version stays
// ErrUpdateRequired, and it maps ALREADY_EXISTS to ErrAlreadySubscribed, INVALID_ARGUMENT to ErrUnknownPlan, NOT_FOUND to
// ErrUnknownPurchase, a server that sells nothing through the store to ErrBillingUnavailable, and FAILED_PRECONDITION with
// the detail StorePurchaseFailed to ErrAlreadySubscribed, ErrPurchaseOfOtherAccount or ErrPurchaseEnded.
func ReadStorePurchaseError(err error) error {
	err = ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	failure, ok := errors.AsType[*connect.Error](err)
	// gomutants:disable-next-line BRANCH_IF reason="Code of a nil connect.Error is CodeUnknown, which the default case returns as it came"
	if !ok {
		return err
	}
	switch failure.Code() {
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrAlreadySubscribed, cause: failure}
	case connect.CodeInvalidArgument:
		return refusalError{sentinel: ErrUnknownPlan, cause: failure}
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrUnknownPurchase, cause: failure}
	case connect.CodeUnimplemented:
		return refusalError{sentinel: ErrBillingUnavailable, cause: failure}
	case connect.CodeFailedPrecondition:
		if sentinel := readStorePurchaseRefusal(failure); sentinel != nil {
			return refusalError{sentinel: sentinel, cause: failure}
		}
		return err
	default:
		return err
	}
}

func readStorePurchaseRefusal(failure *connect.Error) error {
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		// gomutants:disable-next-line BRANCH_IF reason="a detail that does not decode has a nil value, which matches no StorePurchaseFailed"
		if valueErr != nil {
			continue
		}
		if refused, isRefused := value.(*accountv1.StorePurchaseFailed); isRefused {
			switch refused.GetError() {
			case accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_ALREADY_SUBSCRIBED:
				return ErrAlreadySubscribed
			case accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_OTHER_ACCOUNT:
				return ErrPurchaseOfOtherAccount
			case accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_ENDED:
				return ErrPurchaseEnded
			case accountv1.StorePurchaseError_STORE_PURCHASE_ERROR_UNSPECIFIED:
			}
		}
	}
	return nil
}
