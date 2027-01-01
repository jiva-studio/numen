package host

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// TextClient works the text versions of a vault through HostTextService.
type TextClient struct {
	rpc   numenv1connect.HostTextServiceClient
	vault string
}

var (
	_ TextVersions = (*TextClient)(nil)
	_ TextReader   = (*TextClient)(nil)
)

// NewTextClientFromEnv connects to the host the process was started for. It
// returns hostcall.ErrNoHost when the environment names no host.
func NewTextClientFromEnv() (*TextClient, error) {
	addr, err := hostcall.ReadEnv()
	if err != nil {
		return nil, err
	}
	return NewTextClient(addr), nil
}

func NewTextClient(endpoint hostcall.Endpoint) *TextClient {
	return newTextClientOver(transport.GetHTTPClient(), endpoint)
}

func newTextClientOver(httpClient connect.HTTPClient, endpoint hostcall.Endpoint) *TextClient {
	return &TextClient{rpc: numenv1connect.NewHostTextServiceClient(httpClient, endpoint.BaseURL, transport.BuildOptions(endpoint)...)}
}

// With returns the client for the vault with the given identity, used as the shown vault is. A call on
// it returns ErrUnknownVault when the installation has no such vault.
func (c *TextClient) With(id domain.VaultID) *TextClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func newTextRequest[T any](c *TextClient, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if c.vault != "" {
		req.Header().Set(vaultHeader, c.vault)
	}
	return req
}

func failText(code v1.ErrorCode) error {
	switch code {
	case v1.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return nil
	case v1.ErrorCode_ERROR_CODE_NOT_FOUND:
		return ErrNotExist
	case v1.ErrorCode_ERROR_CODE_NO_VAULT:
		return ErrNoVault
	case v1.ErrorCode_ERROR_CODE_INVALID:
		return ErrInvalidVersion
	case v1.ErrorCode_ERROR_CODE_NOT_OWNER:
		return ErrNotOwner
	default:
		return fmt.Errorf("host: rejected with code %s", code)
	}
}

func (c *TextClient) PutVersion(ctx context.Context, params TextPut) (domain.TextVersion, error) {
	kept := int64(params.KeptSegmentCount)
	res, err := c.rpc.PutTextVersion(ctx, newTextRequest(c, &v1.PutTextVersionRequest{
		Path: params.Path, Key: params.Key, SourceVersionId: string(params.Source), Kind: string(params.Kind),
		InputHash: params.InputHash, InputSize: params.InputSize, KeptSegmentCount: &kept, Segments: writeTextSegments(params.Segments), IsPartial: params.IsPartial,
		SourceProperty: writeSourceProperty(params.SourceProperty),
	}))
	if err != nil {
		return domain.TextVersion{}, readError(err)
	}
	if err := failText(res.Msg.GetError()); err != nil {
		return domain.TextVersion{}, err
	}
	return readTextVersion(res.Msg.GetVersion()), nil
}

func (c *TextClient) ListVersions(ctx context.Context, path string) (TextVersionList, error) {
	res, err := c.rpc.ListTextVersions(ctx, newTextRequest(c, &v1.ListTextVersionsRequest{Path: path}))
	if err != nil {
		return TextVersionList{}, readError(err)
	}
	if err := failText(res.Msg.GetError()); err != nil {
		return TextVersionList{}, err
	}
	listing := TextVersionList{Live: domain.TextVersionID(res.Msg.GetLiveVersionId())}
	for _, one := range res.Msg.GetVersions() {
		listing.Versions = append(listing.Versions, readTextVersion(one))
	}
	return listing, nil
}

func (c *TextClient) ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (TextPage, error) {
	res, err := c.rpc.ReadText(ctx, newTextRequest(c, &v1.ReadTextRequest{Path: path, VersionId: string(id), PageToken: cursor}))
	if err != nil {
		return TextPage{}, readError(err)
	}
	if err := failText(res.Msg.GetError()); err != nil {
		return TextPage{}, err
	}
	return TextPage{Segments: readTextSegments(res.Msg.GetSegments()), NextCursor: res.Msg.GetNextPageToken()}, nil
}

func readTextVersion(v *v1.TextVersion) domain.TextVersion {
	return domain.TextVersion{
		Path: v.GetPath(), PluginID: v.GetPluginId(), Key: v.GetKey(), Source: domain.TextVersionID(v.GetSourceVersionId()),
		Kind: domain.TextKind(v.GetKind()), IsPartial: v.GetIsPartial(), InputHash: v.GetInputHash(), TextHash: v.GetTextHash(),
		CreateTime:     time.UnixMilli(v.GetCreateTimeUnixMs()),
		SourceProperty: domain.TextSourceProperty{Key: v.GetSourceProperty().GetKey(), Value: v.GetSourceProperty().GetValue()},
	}
}

func writeSourceProperty(p domain.TextSourceProperty) *v1.TextSourceProperty {
	if p.Key == "" {
		return nil
	}
	return &v1.TextSourceProperty{Key: p.Key, Value: p.Value}
}

func writeTextSegments(segments []domain.TextSegment) []*v1.TextSegment {
	out := make([]*v1.TextSegment, 0, len(segments))
	for _, s := range segments {
		segment := &v1.TextSegment{Text: s.Text, Heading: s.Heading, Selector: string(s.Selector)}
		if c := s.LineConfidence; c != nil {
			segment.LineConfidence = &v1.TextLineConfidence{Length: checkedint.ClampUint32(c.Length), Score: c.Score}
		}
		out = append(out, segment)
	}
	return out
}

func readTextSegments(segments []*v1.TextSegment) []domain.TextSegment {
	out := make([]domain.TextSegment, 0, len(segments))
	for _, s := range segments {
		segment := domain.TextSegment{Text: s.GetText(), Heading: s.GetHeading(), Selector: domain.Selector(s.GetSelector())}
		if c := s.GetLineConfidence(); c != nil {
			segment.LineConfidence = &domain.LineConfidence{Length: checkedint.ClampUint64ToInt(uint64(c.GetLength())), Score: c.GetScore()}
		}
		out = append(out, segment)
	}
	return out
}

func (c *TextClient) ReadTextRange(ctx context.Context, path string, id domain.TextVersionID, start, length int) (TextRange, error) {
	size := int64(length)
	res, err := c.rpc.ReadText(ctx, newTextRequest(c, &v1.ReadTextRequest{Path: path, VersionId: string(id), Start: int64(start), Length: &size}))
	if err != nil {
		return TextRange{}, readError(err)
	}
	if err := failText(res.Msg.GetError()); err != nil {
		return TextRange{}, err
	}
	return TextRange{Segments: readTextSegments(res.Msg.GetSegments()), Start: int(res.Msg.GetStart()), Size: int(res.Msg.GetSize())}, nil
}
