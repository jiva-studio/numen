package vault

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/convert"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func (e *arrangeCalls) CreateRelatedNote(
	ctx context.Context, req *connect.Request[v1.CreateRelatedNoteRequest],
) (*connect.Response[v1.CreateRelatedNoteResponse], error) {
	input, err := readRelatedNote(req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return serve(ctx, e.calls, req, func(code v1.ErrorCode) *v1.CreateRelatedNoteResponse {
		return &v1.CreateRelatedNoteResponse{Error: code}
	}, func(access *Access) (*v1.CreateRelatedNoteResponse, error) {
		return createRelatedNote(ctx, access, input)
	})
}

func readRelatedNote(req *v1.CreateRelatedNoteRequest) (domain.NewRelatedNote, error) {
	role, known := convert.ConvertRoleFromWire(req.GetRole())
	marker, valid := convert.ConvertMarkerFromWire(req.GetMarker())
	from := req.GetFrom()
	if !known || !domain.IsConnectionRole(role) || !valid || !fs.ValidPath(from) || from == "." || strings.Contains(from, "\\") {
		return domain.NewRelatedNote{}, domain.ErrNotCreatable
	}
	return domain.NewRelatedNote{From: from, Role: role, Title: req.GetTitle(), Type: req.GetType(), Marker: marker}, nil
}

func createRelatedNote(ctx context.Context, access *Access, input domain.NewRelatedNote) (*v1.CreateRelatedNoteResponse, error) {
	notes, err := access.Notes.GetNotes(ctx, []string{input.From})
	if err != nil {
		return nil, err
	}
	if _, found := notes[input.From]; !found {
		return nil, fs.ErrNotExist
	}
	created, err := access.RelatedNotes.CreateRelatedNote(ctx, input)
	if errors.Is(err, domain.ErrNoFreeName) {
		return &v1.CreateRelatedNoteResponse{IsNameExhausted: true}, nil
	}
	return &v1.CreateRelatedNoteResponse{Path: created}, err
}
