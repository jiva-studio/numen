package host

import (
	"fmt"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func readError(err error) error {
	if connect.CodeOf(err) == connect.CodeNotFound {
		return ErrUnknownVault
	}
	return err
}

func getHostVaultErrors() map[v1.ErrorCode]error {
	return map[v1.ErrorCode]error{
		v1.ErrorCode_ERROR_CODE_NO_VAULT:       ErrNoVault,
		v1.ErrorCode_ERROR_CODE_NOT_FOUND:      ErrNotExist,
		v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT:  ErrOutside,
		v1.ErrorCode_ERROR_CODE_CONFLICT:       ErrStale,
		v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS: ErrAlreadyExists,
		v1.ErrorCode_ERROR_CODE_LOCKED:         ErrLockedByAnother,
		v1.ErrorCode_ERROR_CODE_READ_ONLY:      ErrReadOnly,
		v1.ErrorCode_ERROR_CODE_NOT_A_NOTE:     ErrNotANote,
		v1.ErrorCode_ERROR_CODE_IS_FOLDER:      ErrIsFolder,
		v1.ErrorCode_ERROR_CODE_INVALID_NAME:   domain.ErrInvalidName,
		v1.ErrorCode_ERROR_CODE_NOT_TEXT:       ErrNotText,
		v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED:  ErrNotAttempted,
		v1.ErrorCode_ERROR_CODE_HASH_MISMATCH:  ErrHashMismatch,
		v1.ErrorCode_ERROR_CODE_INVALID_RANGE:  ErrInvalidRange,
		v1.ErrorCode_ERROR_CODE_FILE_ABSENT:    ErrFileAbsent,
		v1.ErrorCode_ERROR_CODE_FILE_PRESENT:   ErrFilePresent,
		v1.ErrorCode_ERROR_CODE_CHANGED:        ErrChanged,
	}
}

func fail(code v1.ErrorCode) error {
	if code == v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return nil
	}
	if err, isKnown := getHostVaultErrors()[code]; isKnown {
		return err
	}
	return fmt.Errorf("the host returned the error code %s", code)
}
