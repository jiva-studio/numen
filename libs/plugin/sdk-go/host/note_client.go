package host

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// NoteClient calls HostNoteService for the notes of a vault: lookups, frontmatter, renames, moves and
// removals.
type NoteClient struct {
	notes numenv1connect.HostNoteServiceClient
	vault string
}

var _ NoteLookup = (*NoteClient)(nil)

// With returns the client for the vault with the given identity.
func (c *NoteClient) With(id domain.VaultID) *NoteClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func (c *NoteClient) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	res, err := c.notes.ListNoteRefs(ctx, request(c.vault, &v1.ListNoteRefsRequest{Paths: paths}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make(map[string]domain.NoteRef, len(res.Msg.GetNotes()))
	for _, one := range res.Msg.GetNotes() {
		out[one.GetPath()] = domain.NoteRef{Path: one.GetPath(), Title: one.GetTitle(), ID: one.GetIdentifier()}
	}
	return out, nil
}

func (c *NoteClient) GetTypes(ctx context.Context, paths []string) (map[string]domain.NoteType, error) {
	res, err := c.notes.ListNoteTypes(ctx, request(c.vault, &v1.ListNoteTypesRequest{Paths: paths}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make(map[string]domain.NoteType, len(res.Msg.GetTypes()))
	for path, noteType := range res.Msg.GetTypes() {
		out[path] = domain.NoteType(noteType)
	}
	return out, nil
}

func (c *NoteClient) ListNamedPaths(ctx context.Context, name string) ([]string, error) {
	res, err := c.notes.ListNamedPaths(ctx, request(c.vault, &v1.ListNamedPathsRequest{Name: name}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return res.Msg.GetPaths(), nil
}

func (c *NoteClient) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	res, err := c.notes.ListPathsOfType(ctx, request(c.vault, &v1.ListPathsOfTypeRequest{Type: string(noteType)}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return res.Msg.GetPaths(), nil
}
