package syncprotocol

import (
	"errors"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

// GetRequestID returns the id the sync server gave to the call that failed with err, from its X-Request-Id header, or an
// empty string.
func GetRequestID(err error) string {
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		return failure.Meta().Get(accountprotocol.HeaderRequestID)
	}
	return ""
}

func isGeneralRefusal(err error) bool {
	return errors.As(err, new(accountprotocol.RateLimitedError)) || errors.Is(err, accountprotocol.ErrUpdateRequired) ||
		errors.Is(err, accountprotocol.ErrUnauthenticated) || errors.Is(err, accountprotocol.ErrUnreachable)
}

// ReadCallError is accountprotocol.ReadError for the calls of a session: it also maps PERMISSION_DENIED as
// accountprotocol.ReadAccountError does (accountprotocol.AccountRestrictedError with the detail AccountRestricted,
// accountprotocol.ErrWriteNotAllowed otherwise), and the refusals of the sync server to ErrNoVault, ErrVaultExists,
// QuotaExceededError, BlobNotReadyError, BlobMissingError and MultipartIncompleteError, keeping the Connect error where
// there is one.
func ReadCallError(err error) error {
	err = accountprotocol.ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	var failure *connect.Error
	if !errors.As(err, &failure) {
		return err
	}
	if detailed := readDetail(failure); detailed != nil {
		return detailed
	}
	switch failure.Code() {
	case connect.CodePermissionDenied:
		return accountprotocol.ReadAccountError(failure)
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrNoVault, cause: failure}
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrVaultExists, cause: failure}
	default:
		return err
	}
}

func readDetail(failure *connect.Error) error {
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		// gomutants:disable-next-line BRANCH_IF reason="an undecodable detail has a nil value which matches no switch case"
		if valueErr != nil {
			continue
		}
		switch refusal := value.(type) {
		case *syncv1.UploadReservationsFull:
			return refusalError{sentinel: ErrUploadReservationsFull, cause: failure}
		case *syncv1.QuotaExceeded:
			return QuotaExceededError{Used: refusal.GetUsedBytes(), Limit: refusal.GetLimitBytes(), cause: failure}
		case *syncv1.BlobNotReady:
			return BlobNotReadyError{Index: refusal.GetRevisionIndex(), cause: failure}
		case *syncv1.BlobMissing:
			return BlobMissingError{IDs: refusal.GetBlobIds(), cause: failure}
		case *syncv1.MultipartIncomplete:
			return MultipartIncompleteError{Missing: refusal.GetMissing(), WrongSize: refusal.GetWrongSize(), cause: failure}
		}
	}
	return nil
}

// ReadShareError is ReadCallError for the calls of the share service: it maps NOT_FOUND to ErrNoShare, ALREADY_EXISTS
// to ErrShareExists, and the details ShareEnded to ShareEndedError, ShareFull to ShareFullError and LogFull to
// LogFullError.
func ReadShareError(err error) error {
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		if detailed := readShareDetail(failure); detailed != nil {
			return detailed
		}
	}
	err = accountprotocol.ReadError(err)
	if isGeneralRefusal(err) {
		return err
	}
	failure, ok := errors.AsType[*connect.Error](err)
	// gomutants:disable-next-line BRANCH_IF reason="a nil Connect error has CodeUnknown and ReadCallError returns the same unmapped error"
	if !ok {
		return err
	}
	switch failure.Code() {
	case connect.CodeNotFound:
		return refusalError{sentinel: ErrNoShare, cause: failure}
	case connect.CodeAlreadyExists:
		return refusalError{sentinel: ErrShareExists, cause: failure}
	default:
		return ReadCallError(err)
	}
}

func readShareDetail(failure *connect.Error) error {
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		// gomutants:disable-next-line BRANCH_IF reason="an undecodable detail has a nil value which matches no switch case"
		if valueErr != nil {
			continue
		}
		switch refusal := value.(type) {
		case *syncv1.ShareEnded:
			return ShareEndedError{Version: refusal.GetVersion(), cause: failure}
		case *syncv1.ShareFull:
			return ShareFullError{MaxReaders: refusal.GetMaxReaders(), cause: failure}
		case *syncv1.LogFull:
			return LogFullError{Bound: refusal.GetBound(), cause: failure}
		}
	}
	return nil
}
