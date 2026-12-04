package identity

import (
	"errors"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/identity/slip39"
)

func mapSheetError(err error) error {
	if sheetErr, ok := errors.AsType[*identitylib.SheetError](err); ok {
		return &identitydomain.SheetError{Position: sheetErr.Position, IsDuplicate: errors.Is(err, slip39.ErrDuplicateMember), Err: err}
	}
	return err
}
