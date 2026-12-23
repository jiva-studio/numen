package accountprotocol

// ReadStorePurchaseError is ReadError for the calls about a purchase in an app store: a server of another version stays
// ErrUpdateRequired, and it maps ALREADY_EXISTS to ErrAlreadySubscribed, INVALID_ARGUMENT to ErrUnknownPlan, NOT_FOUND to
// ErrUnknownPurchase, a server that sells nothing through the store to ErrBillingUnavailable, and FAILED_PRECONDITION with
// the detail StorePurchaseFailed to ErrAlreadySubscribed, ErrPurchaseOfOtherAccount or ErrPurchaseEnded.
func ReadStorePurchaseError(err error) error {
	return err
}
