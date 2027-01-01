// Package connection serves a window's ProviderConnectionService: the connections to services and
// programs, and the kinds of connection the installed plugins provide.
package connection

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	connections "github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
)

// Edits are the use cases that change the list of connections.
type Edits struct {
	Create *connections.Create
	Update *connections.Update
	Delete *connections.Delete
}

// RowOptions refreshes the values a row field can take, and tells a list that misses values the provider could
// not read now.
type RowOptions interface {
	RefreshOptions(ctx context.Context, connectionID, field string, options map[string]string, operations []string) (modelcall.ListedOptions, error)
}

// NoRowOptions is the list with no options, where the installation has no provider to ask.
type NoRowOptions struct{}

func (NoRowOptions) RefreshOptions(context.Context, string, string, map[string]string, []string) (modelcall.ListedOptions, error) {
	return modelcall.ListedOptions{Options: nil, IsPartial: false}, nil
}

// Reads are the use cases that read the connections, their kinds and the values of their row fields.
type Reads struct {
	List       *connections.List
	ListTypes  *connections.ListTypes
	RowOptions RowOptions
}

// UseCases are the use cases ProviderConnectionService is answered through.
type UseCases struct {
	Edits
	Reads
}

// Handler serves ProviderConnectionService over the use cases on connections.
type Handler struct {
	connections UseCases
}

// NewHandler is the handler over the connections of this installation.
func NewHandler(useCases UseCases) *Handler {
	return &Handler{connections: useCases}
}

// ListProviderConnectionTypes returns the kinds of connection the plugins declare, and the titles the
// plugins give their operations.
func (h *Handler) ListProviderConnectionTypes(
	_ context.Context, _ *connect.Request[v1.ListProviderConnectionTypesRequest],
) (*connect.Response[v1.ListProviderConnectionTypesResponse], error) {
	response := &v1.ListProviderConnectionTypesResponse{}
	list := h.connections.ListTypes.Execute()
	for _, one := range list.Types {
		wired, err := writeType(one)
		if err != nil {
			return nil, rpcerror.NewInternalError(err)
		}
		response.Types = append(response.Types, wired)
	}
	for _, one := range list.Operations {
		response.Operations = append(response.Operations, &v1.ManifestOperation{Name: one.Name, Title: one.Title})
	}
	return connect.NewResponse(response), nil
}

// ListProviderConnections returns the connections in list order.
func (h *Handler) ListProviderConnections(
	ctx context.Context, _ *connect.Request[v1.ListProviderConnectionsRequest],
) (*connect.Response[v1.ListProviderConnectionsResponse], error) {
	entries, err := h.connections.List.Execute(ctx)
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	response := &v1.ListProviderConnectionsResponse{}
	for _, one := range entries {
		wired, err := writeConnection(one)
		if err != nil {
			return nil, rpcerror.NewInternalError(err)
		}
		response.Connections = append(response.Connections, wired)
	}
	return connect.NewResponse(response), nil
}

// CreateProviderConnection adds a connection and keeps its secret fields in the key store.
func (h *Handler) CreateProviderConnection(
	ctx context.Context, r *connect.Request[v1.CreateProviderConnectionRequest],
) (*connect.Response[v1.CreateProviderConnectionResponse], error) {
	entry, err := h.connections.Create.Execute(ctx, connections.CreateRequest{
		TypeID:  r.Msg.GetTypeId(),
		Name:    r.Msg.GetName(),
		Fields:  readFields(r.Msg.GetFields()),
		Secrets: r.Msg.GetSecrets(),
	})
	if err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.CreateProviderConnectionResponse{Error: code, Detail: getDetail(err), Params: getParams(err)}), nil
	}
	wired, err := writeConnection(entry)
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.CreateProviderConnectionResponse{Connection: wired}), nil
}

// UpdateProviderConnection changes the connection that has the revision the request carries.
func (h *Handler) UpdateProviderConnection(
	ctx context.Context, r *connect.Request[v1.UpdateProviderConnectionRequest],
) (*connect.Response[v1.UpdateProviderConnectionResponse], error) {
	entry, err := h.connections.Update.Execute(ctx, connections.UpdateRequest{
		ID:       r.Msg.GetId(),
		Revision: int(r.Msg.GetRevision()),
		Name:     r.Msg.GetName(),
		Fields:   readFields(r.Msg.GetFields()),
		Secrets:  r.Msg.GetSecrets(),
	})
	if err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.UpdateProviderConnectionResponse{Error: code, Detail: getDetail(err), Params: getParams(err)}), nil
	}
	wired, err := writeConnection(entry)
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.UpdateProviderConnectionResponse{Connection: wired}), nil
}

// DeleteProviderConnection removes a connection and its secret fields.
func (h *Handler) DeleteProviderConnection(
	ctx context.Context, r *connect.Request[v1.DeleteProviderConnectionRequest],
) (*connect.Response[v1.DeleteProviderConnectionResponse], error) {
	removed, err := h.connections.Delete.Execute(ctx, r.Msg.GetId())
	if err != nil {
		code, served := getErrorCode(err)
		if !served {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.DeleteProviderConnectionResponse{Error: code, Detail: getDetail(err)}), nil
	}
	return connect.NewResponse(&v1.DeleteProviderConnectionResponse{RemovedUses: writeUses(removed)}), nil
}

// ListRowOptions asks the provider of a connection again for the values a row field of its type can take,
// and keeps them for the choices the plugin views offer. A list that misses values the provider could not read
// now is marked partial, so the window asks again.
func (h *Handler) ListRowOptions(
	ctx context.Context, r *connect.Request[v1.ListRowOptionsRequest],
) (*connect.Response[v1.ListRowOptionsResponse], error) {
	listed, err := h.connections.RowOptions.RefreshOptions(ctx, r.Msg.GetConnectionId(), r.Msg.GetField(), r.Msg.GetOptions(), r.Msg.GetOperations())
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, connect.NewError(connect.CodeCanceled, ctxErr)
		}
		code, served := getErrorCode(err)
		if !served {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.ListRowOptionsResponse{Error: code, Detail: getDetail(err)}), nil
	}
	options := make([]*v1.Option, len(listed.Options))
	for i, one := range listed.Options {
		options[i] = &v1.Option{Value: one.Value, Title: one.Title, Group: one.Group}
	}
	return connect.NewResponse(&v1.ListRowOptionsResponse{Options: options, IsPartial: listed.IsPartial}), nil
}

func getDetail(err error) string {
	if key := getTextKey(err); key != "" {
		return key
	}
	return rpcerror.GetErrorDetail(err,
		connection.ErrNotFound, connections.ErrNameTaken, connection.ErrInvalidField,
		connection.ErrTypeUnavailable, connection.ErrKeyStore, connection.ErrStaleRevision,
		connections.ErrProviderUnavailable, connections.ErrNoOptions,
	)
}

func getTextKey(err error) string {
	if errors.Is(err, connections.ErrKeyMissing) {
		return "connection.keyMissing"
	}
	if invalid, isInvalid := errors.AsType[*connection.InvalidFieldError](err); isInvalid {
		return invalid.Message
	}
	if failed, isFailed := errors.AsType[*connections.ProviderError](err); isFailed {
		return getReasonKey(failed.Reason)
	}
	return ""
}

func getParams(err error) map[string]string {
	if invalid, isInvalid := errors.AsType[*connection.InvalidFieldError](err); isInvalid {
		return invalid.Params
	}
	return nil
}

func getReasonKey(reason connection.FailureReason) string {
	switch reason {
	case connection.FailureReasonRejectedKey:
		return "connection.rejectedKey"
	case connection.FailureReasonPaymentRequired:
		return "connection.paymentRequired"
	case connection.FailureReasonRateLimited:
		return "connection.rateLimited"
	case connection.FailureReasonInvalidRequest:
		return "connection.invalidRequest"
	case connection.FailureReasonUnavailable, connection.FailureReasonModelDownloading, connection.FailureReasonModelDownloadFailed,
		connection.FailureReasonModelDownloadNetwork, connection.FailureReasonModelDownloadStorage, connection.FailureReasonModelDownloadNoSpace:
		return "connection.unavailable"
	}
	return "connection.unavailable"
}

func getErrorCode(err error) (v1.ErrorCode, bool) {
	switch {
	case errors.Is(err, connection.ErrNotFound):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, true
	case errors.Is(err, connections.ErrNameTaken):
		return v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS, true
	case errors.Is(err, connection.ErrInvalidField):
		return v1.ErrorCode_ERROR_CODE_INVALID, true
	case errors.Is(err, connection.ErrTypeUnavailable):
		return v1.ErrorCode_ERROR_CODE_TYPE_UNAVAILABLE, true
	case errors.Is(err, connection.ErrKeyStore):
		return v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED, true
	case errors.Is(err, connection.ErrStaleRevision):
		return v1.ErrorCode_ERROR_CODE_CONFLICT, true
	case errors.Is(err, connections.ErrProviderUnavailable):
		return v1.ErrorCode_ERROR_CODE_UNAVAILABLE, true
	case errors.Is(err, connections.ErrNoOptions):
		return v1.ErrorCode_ERROR_CODE_INVALID, true
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, false
}
