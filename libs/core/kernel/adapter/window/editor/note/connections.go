package note

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/convert"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// connectionFailure is why a connection write did not land, as the schema
// carries it.
type connectionFailure struct {
	code      v1.ErrorCode
	isInvalid bool
	isCycle   bool
}

func getFailure(err error) (connectionFailure, error) {
	switch {
	case err == nil:
		return connectionFailure{}, nil
	case errors.Is(err, windowdomain.ErrClosing):
		return connectionFailure{}, connect.NewError(connect.CodeUnavailable, errClosing)
	case errors.Is(err, domain.ErrHierarchyCycle):
		return connectionFailure{isCycle: true}, nil
	case errors.Is(err, domain.ErrInvalidConnection):
		return connectionFailure{isInvalid: true}, nil
	}
	reason, ok := rpcerror.GetErrorCode(err)
	if !ok {
		return connectionFailure{}, connect.NewError(rpcerror.GetCode(err), err)
	}
	return connectionFailure{code: reason}, nil
}

// GetNoteConnection answers the relationship between two notes as a whole.
func (h *Connections) GetNoteConnection(
	ctx context.Context, r *connect.Request[v1.GetNoteConnectionRequest],
) (*connect.Response[v1.GetNoteConnectionResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	found, err := h.getConnection.Execute(ctx, showing, r.Msg.GetFirst(), r.Msg.GetSecond(), r.Msg.GetType())
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.GetNoteConnectionResponse{NoteConnection: convert.ConvertConnectionToWire(found)}), nil
}

// SaveNoteConnection replaces the records between two notes in both notes or in
// neither.
func (h *Connections) SaveNoteConnection(
	ctx context.Context, r *connect.Request[v1.SaveNoteConnectionRequest],
) (*connect.Response[v1.SaveNoteConnectionResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	saving, err := convert.ConvertConnectionFromWire(r.Msg.GetNoteConnection())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	isOutdated, err := h.saveConnection.Execute(ctx, showing, saving)
	h.reportIndex(isOutdated, err)
	failure, err := getFailure(err)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.SaveNoteConnectionResponse{
		Error: failure.code, IsInvalid: failure.isInvalid, IsCycle: failure.isCycle,
	}), nil
}

// DeleteNoteConnectionSide removes the record one note writes about another.
func (h *Connections) DeleteNoteConnectionSide(
	ctx context.Context, r *connect.Request[v1.DeleteNoteConnectionSideRequest],
) (*connect.Response[v1.DeleteNoteConnectionSideResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	isOutdated, err := h.deleteConnectionSide.Execute(ctx, showing, r.Msg.GetPath(), r.Msg.GetTo(), r.Msg.GetType())
	h.reportIndex(isOutdated, err)
	failure, err := getFailure(err)
	if err != nil {
		return nil, err
	}
	if failure.isInvalid || failure.isCycle {
		return nil, connect.NewError(connect.CodeInvalidArgument, domain.ErrInvalidConnection)
	}
	return connect.NewResponse(&v1.DeleteNoteConnectionSideResponse{Error: failure.code}), nil
}

// DeleteNoteConnection removes the records two notes write about each other.
func (h *Connections) DeleteNoteConnection(
	ctx context.Context, r *connect.Request[v1.DeleteNoteConnectionRequest],
) (*connect.Response[v1.DeleteNoteConnectionResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	isOutdated, err := h.deleteConnection.Execute(ctx, showing, r.Msg.GetFirst(), r.Msg.GetSecond(), r.Msg.GetType())
	h.reportIndex(isOutdated, err)
	failure, err := getFailure(err)
	if err != nil {
		return nil, err
	}
	if failure.isInvalid || failure.isCycle {
		return nil, connect.NewError(connect.CodeInvalidArgument, domain.ErrInvalidConnection)
	}
	return connect.NewResponse(&v1.DeleteNoteConnectionResponse{Error: failure.code}), nil
}

// CreateNoteConnectionSide makes one note write a record about another.
func (h *Connections) CreateNoteConnectionSide(
	ctx context.Context, r *connect.Request[v1.CreateNoteConnectionSideRequest],
) (*connect.Response[v1.CreateNoteConnectionSideResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	side, err := convert.ConvertSideFromWire(r.Msg.GetSide())
	if err != nil || side == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.Join(errNoSide, err))
	}
	isOutdated, err := h.join.Execute(ctx, showing, r.Msg.GetFrom(), r.Msg.GetTo(), *side)
	h.reportIndex(isOutdated, err)
	failure, err := getFailure(err)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.CreateNoteConnectionSideResponse{
		Error: failure.code, IsInvalid: failure.isInvalid, IsCycle: failure.isCycle,
	}), nil
}

var errNoSide = errors.New("a join needs the record to write")

// CreateRelatedNote makes a note joined to an existing one.
func (h *Links) CreateRelatedNote(
	ctx context.Context, r *connect.Request[v1.CreateRelatedNoteRequest],
) (*connect.Response[v1.CreateRelatedNoteResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	role, ok := convert.ConvertRoleFromWire(r.Msg.GetRole())
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("no note is created in this role"))
	}
	marker, ok := convert.ConvertMarkerFromWire(r.Msg.GetMarker())
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("no link has this marker"))
	}
	made, err := h.createRelated.Execute(ctx, showing, domain.NewRelatedNote{
		From: r.Msg.GetFrom(), Role: role, Title: r.Msg.GetTitle(), Type: r.Msg.GetType(), Marker: marker,
	})
	h.reportIndex(made.IndexOutdated, err)
	switch {
	case errors.Is(err, windowdomain.ErrClosing):
		return nil, connect.NewError(connect.CodeUnavailable, errClosing)
	case made.Path != "":
		return connect.NewResponse(&v1.CreateRelatedNoteResponse{Path: made.Path, IsIndexOutdated: made.IndexOutdated}), nil
	case errors.Is(err, domain.ErrNoFreeName):
		return connect.NewResponse(&v1.CreateRelatedNoteResponse{IsNameExhausted: true}), nil
	case errors.Is(err, domain.ErrNotCreatable):
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	reason, ok := rpcerror.GetErrorCode(err)
	if !ok {
		return nil, connect.NewError(rpcerror.GetCode(err), err)
	}
	return connect.NewResponse(&v1.CreateRelatedNoteResponse{Error: reason}), nil
}

// ListBacklinks answers the links written in other notes that point at a note.
func (h *Links) ListBacklinks(
	ctx context.Context, r *connect.Request[v1.ListBacklinksRequest],
) (*connect.Response[v1.ListBacklinksResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	found, err := h.getBacklinks.Execute(ctx, showing, r.Msg.GetPath())
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	out := &v1.ListBacklinksResponse{}
	for _, b := range found {
		out.Backlinks = append(out.Backlinks, &v1.Backlink{
			From:       &v1.Note{Path: b.From},
			Role:       convert.ConvertRoleToWire(b.Role),
			SourceRole: convert.ConvertRoleToWire(b.SourceRole),
			Type:       b.Type,
			Note:       b.Note,
			Label:      b.Label,
			Marker:     convert.ConvertMarkerToWire(b.Marker),
		})
	}
	return connect.NewResponse(out), nil
}
