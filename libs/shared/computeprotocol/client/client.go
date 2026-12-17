// Package client is the Go client of the Compute server: the speech and embedding services, with the protocol
// version and the session of the caller on every request. It reaches the network, so a use case does not import it.
package client

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1/computev1connect"
)

var (
	// ErrUnauthenticated means the server holds no live session for the token of the call.
	ErrUnauthenticated = errors.New("the Compute server refused the session")
	// ErrUpdateRequired means the server implements another protocol version.
	ErrUpdateRequired = errors.New("the Compute server needs another version of Numen")
	// ErrUnreachable means the server did not answer.
	ErrUnreachable = errors.New("the Compute server could not be reached")
)

// LimitReachedError is the refusal of a call over a limit of the account. The call spent nothing.
type LimitReachedError struct {
	Metric computev1.Metric
	// Until is when the limit allows the call again.
	Until time.Time
}

func (e *LimitReachedError) Error() string {
	return fmt.Sprintf("the limit of %s is reached until %s", e.Metric, e.Until.UTC().Format(time.RFC3339))
}

// Client calls the services of one Compute server.
type Client struct {
	speech    computev1connect.SpeechServiceClient
	embedding computev1connect.EmbeddingServiceClient
}

// NewClient returns the client of the server at address, such as https://compute.numen.md.
func NewClient(address string, httpClient connect.HTTPClient) *Client {
	options := connect.WithInterceptors(versionInterceptor{})
	return &Client{
		speech:    computev1connect.NewSpeechServiceClient(httpClient, address, options),
		embedding: computev1connect.NewEmbeddingServiceClient(httpClient, address, options),
	}
}

// TranscribeFile transcribes one recording with the session of token. A refusal of the session is
// ErrUnauthenticated, a call over a limit a *LimitReachedError, a server of another version ErrUpdateRequired and
// one that does not answer ErrUnreachable.
func (c *Client) TranscribeFile(ctx context.Context, token string, request *computev1.TranscribeFileRequest) (*computev1.TranscribeFileResponse, error) {
	response, err := c.speech.TranscribeFile(ctx, newRequest(token, request))
	if err != nil {
		return nil, readError(err)
	}
	return response.Msg, nil
}

// EmbedTexts returns one vector for each text, with the errors of TranscribeFile.
func (c *Client) EmbedTexts(ctx context.Context, token string, request *computev1.EmbedTextsRequest) (*computev1.EmbedTextsResponse, error) {
	response, err := c.embedding.EmbedTexts(ctx, newRequest(token, request))
	if err != nil {
		return nil, readError(err)
	}
	return response.Msg, nil
}

func newRequest[T any](token string, message *T) *connect.Request[T] {
	request := connect.NewRequest(message)
	request.Header().Set("Authorization", "Bearer "+token)
	return request
}

func readError(err error) error {
	if limit, isLimit := readLimitReached(err); isLimit {
		return limit
	}
	code := connect.CodeOf(err)
	switch {
	case code == connect.CodeUnauthenticated:
		return fmt.Errorf("%w: %w", ErrUnauthenticated, err)
	case code == connect.CodeFailedPrecondition && hasDetail[*computev1.UpdateRequired](err):
		return fmt.Errorf("%w: %w", ErrUpdateRequired, err)
	case code == connect.CodeUnavailable, code == connect.CodeDeadlineExceeded:
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return err
}

func readLimitReached(err error) (*LimitReachedError, bool) {
	failure, isFailure := errors.AsType[*connect.Error](err)
	if !isFailure || failure.Code() != connect.CodeResourceExhausted {
		return nil, false
	}
	for _, detail := range failure.Details() {
		if limit, isLimit := readDetail[*computev1.LimitReached](detail); isLimit {
			return &LimitReachedError{Metric: limit.GetMetric(), Until: time.Unix(limit.GetUntil(), 0)}, true
		}
	}
	return nil, false
}

func hasDetail[T any](err error) bool {
	failure, isFailure := errors.AsType[*connect.Error](err)
	if !isFailure {
		return false
	}
	for _, detail := range failure.Details() {
		if _, isWanted := readDetail[T](detail); isWanted {
			return true
		}
	}
	return false
}

func readDetail[T any](detail *connect.ErrorDetail) (T, bool) {
	value, err := detail.Value()
	if err != nil {
		var none T
		return none, false
	}
	wanted, isWanted := value.(T)
	return wanted, isWanted
}

// versionInterceptor sends the protocol version in every unary request.
type versionInterceptor struct{}

func (versionInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		req.Header().Set(computeprotocol.HeaderVersion, strconv.FormatUint(uint64(computeprotocol.Version), 10))
		return next(ctx, req)
	}
}

// WrapStreamingClient leaves a stream as it is: the protocol has no stream yet.
func (versionInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (versionInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}
