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
	ctx context.Context, req *connect.Request[v1.HostNoteServiceCreateRelatedNoteRequest],
) (*connect.Response[v1.HostNoteServiceCreateRelatedNoteResponse], error) {
	input, err := readRelatedNote(req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return serve(ctx, e.calls, req, func(code v1.ErrorCode) *v1.HostNoteServiceCreateRelatedNoteResponse {
		return &v1.HostNoteServiceCreateRelatedNoteResponse{Error: code}
	}, func(access *Access) (*v1.HostNoteServiceCreateRelatedNoteResponse, error) {
		return createRelatedNote(ctx, access, input)
	})
}

func readRelatedNote(req *v1.HostNoteServiceCreateRelatedNoteRequest) (domain.NewRelatedNote, error) {
	role, known := convert.ConvertRoleFromWire(req.GetRole())
	from := req.GetFrom()
	if !known || !domain.IsConnectionRole(role) || !fs.ValidPath(from) || from == "." || strings.Contains(from, "\\") {
		return domain.NewRelatedNote{}, domain.ErrNotCreatable
	}
	return domain.NewRelatedNote{From: from, Role: role, Title: req.GetTitle()}, nil
}

func createRelatedNote(ctx context.Context, access *Access, input domain.NewRelatedNote) (*v1.HostNoteServiceCreateRelatedNoteResponse, error) {
	notes, err := access.Notes.GetNotes(ctx, []string{input.From})
	if err != nil {
		return nil, err
	}
	if _, found := notes[input.From]; !found {
		return nil, fs.ErrNotExist
	}
	created, err := access.Writer.CreateRelatedNote(ctx, input)
	if errors.Is(err, domain.ErrNoFreeName) {
		return &v1.HostNoteServiceCreateRelatedNoteResponse{IsNameExhausted: true}, nil
	}
	return &v1.HostNoteServiceCreateRelatedNoteResponse{Path: created}, err
}
