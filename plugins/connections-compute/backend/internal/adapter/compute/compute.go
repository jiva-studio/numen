// Package compute is the Compute server, reached through the client of the Compute protocol.
package compute

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol/client"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/netaddr"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

// Server is the Compute server at the address a setting holds.
type Server struct {
	address func() string
	http    *http.Client
}

// New returns the server at the address address returns at each call, reached with httpClient. An address must be
// https, or http on this computer: the session never goes to another host in clear text.
func New(address func() string, httpClient *http.Client) *Server {
	return &Server{address: address, http: httpClient}
}

// EmbedTexts returns the vectors of the texts of the batch, made with the session of token.
func (s *Server) EmbedTexts(ctx context.Context, token string, batch embedding.Batch) (embedding.Vectors, error) {
	compute, err := s.getClient()
	if err != nil {
		return embedding.Vectors{}, err
	}
	purpose := computev1.EmbedPurpose_EMBED_PURPOSE_PASSAGE
	if batch.Purpose == embedding.PurposeQuery {
		purpose = computev1.EmbedPurpose_EMBED_PURPOSE_QUERY
	}
	answer, err := compute.EmbedTexts(ctx, token, &computev1.EmbedTextsRequest{RequestId: batch.RequestID, Texts: batch.Texts, Purpose: purpose})
	if err != nil {
		return embedding.Vectors{}, readError(err)
	}
	vectors := make([][]float32, len(answer.GetVectors()))
	for i, one := range answer.GetVectors() {
		vectors[i] = one.GetValues()
	}
	return embedding.Vectors{Model: answer.GetModel(), Vectors: vectors}, nil
}

func (s *Server) getClient() (*client.Client, error) {
	address := s.address()
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "https" && (parsed.Scheme != "http" || !netaddr.IsLoopbackHost(parsed.Hostname()))) {
		return nil, session.ErrInsecureAddress
	}
	return client.NewClient(address, s.http), nil
}

func readError(err error) error {
	if limit, isLimit := errors.AsType[*client.LimitReachedError](err); isLimit {
		return errors.Join(session.LimitReachedError{Until: limit.Until}, err)
	}
	for _, item := range []struct{ wire, domain error }{
		{client.ErrUpdateRequired, session.ErrUpdateRequired},
		{client.ErrUnauthenticated, session.ErrUnauthenticated},
		{client.ErrUnreachable, session.ErrUnreachable},
	} {
		if errors.Is(err, item.wire) {
			return errors.Join(item.domain, err)
		}
	}
	return err
}
