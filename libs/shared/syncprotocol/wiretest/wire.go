// Package wiretest is test support: what a test needs to look at the protocol messages as the server holds them, and the refusals of the server a test answers with.
package wiretest

import (
	"errors"
	"net/http"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

// EncodeMessage returns the bytes a message takes on the wire, for a test that looks for plain text in what the
// server would hold.
func EncodeMessage(message proto.Message) ([]byte, error) { return proto.Marshal(message) }

// CloneCatalogEntry returns a copy of the entry that a test may change without changing the server's.
func CloneCatalogEntry(entry *syncv1.CatalogEntry) *syncv1.CatalogEntry {
	cloned, isEntry := proto.Clone(entry).(*syncv1.CatalogEntry)
	if !isEntry {
		return nil
	}
	return cloned
}

// DecodeMessage fills the message from the bytes it takes on the wire.
func DecodeMessage(data []byte, message proto.Message) error { return proto.Unmarshal(data, message) }

// IsResourceExhausted reports whether the server refused the call for a limit it keeps.
func IsResourceExhausted(err error) bool { return connect.CodeOf(err) == connect.CodeResourceExhausted }

// WriteRestricted answers the request as the sync server answers a write of an account the operator restricted to reading: PERMISSION_DENIED with the
// AccountRestricted detail of the reason code.
func WriteRestricted(w http.ResponseWriter, r *http.Request, reasonCode string) error {
	detail, err := connect.NewErrorDetail(&syncv1.AccountRestricted{Kind: syncv1.AccountRestrictionKind_ACCOUNT_RESTRICTION_KIND_READ_ONLY, ReasonCode: reasonCode})
	if err != nil {
		return err
	}
	refused := connect.NewError(connect.CodePermissionDenied, errors.New("account_restricted: read_only: "+reasonCode))
	refused.AddDetail(detail)
	return connect.NewErrorWriter().Write(w, r, refused)
}

// WriteNotAllowed answers the request as the sync server answers a write the subscription of the account does not allow: PERMISSION_DENIED with no detail.
func WriteNotAllowed(w http.ResponseWriter, r *http.Request) error {
	return connect.NewErrorWriter().Write(w, r, connect.NewError(connect.CodePermissionDenied, errors.New("writes are not allowed")))
}

// WriteRevokeBoundaryStale answers the request as the sync server answers a chain whose revoke names a log head that moved: FAILED_PRECONDITION with the
// RevokeBoundaryStale detail.
func WriteRevokeBoundaryStale(w http.ResponseWriter, r *http.Request) error {
	detail, err := connect.NewErrorDetail(&syncv1.RevokeBoundaryStale{})
	if err != nil {
		return err
	}
	refused := connect.NewError(connect.CodeFailedPrecondition, errors.New("revoke_boundary_stale"))
	refused.AddDetail(detail)
	return connect.NewErrorWriter().Write(w, r, refused)
}
