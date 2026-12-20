package accountprotocol

import (
	"context"
	"errors"
	"maps"
	"strconv"

	"connectrpc.com/connect"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

type versionClientInterceptor struct{}

// NewVersionInterceptor returns the client interceptor that sends Version in every request and turns the
// answer of a server of another version into an error that wraps ErrUpdateRequired. It keeps caller
// cancellation when the response read also reports a broken socket.
func NewVersionInterceptor() connect.Interceptor { return versionClientInterceptor{} }

func (versionClientInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="Version is below 9, so bases 9, 10 and 11 write the same digits"
		req.Header().Set(HeaderVersion, strconv.FormatUint(uint64(Version), 10))
		response, err := next(ctx, req)
		return response, readResponseError(ctx.Err(), err)
	}
}

func (versionClientInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="Version is below 9, so bases 9, 10 and 11 write the same digits"
		conn.RequestHeader().Set(HeaderVersion, strconv.FormatUint(uint64(Version), 10))
		return versionStreamConn{StreamingClientConn: conn, getContextError: ctx.Err}
	}
}

// versionStreamConn reads the answer of a server of another version at the first Receive, where Connect reports
// the refusal of a stream.
type versionStreamConn struct {
	connect.StreamingClientConn
	getContextError func() error
}

func (c versionStreamConn) Receive(message any) error {
	err := c.StreamingClientConn.Receive(message)
	return readResponseError(c.getContextError(), err)
}

func (c versionStreamConn) CloseResponse() error {
	err := c.StreamingClientConn.CloseResponse()
	return readResponseError(c.getContextError(), err)
}

func (versionClientInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

func readResponseError(contextError, err error) error {
	if errors.Is(contextError, context.Canceled) && isCanceledSocketError(err) {
		return errors.Join(err, context.Canceled)
	}
	return readUpdateRequired(err)
}

func readUpdateRequired(err error) error {
	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeFailedPrecondition {
		return err
	}
	for _, detail := range failure.Details() {
		value, valueErr := detail.Value()
		// gomutants:disable-next-line BRANCH_IF reason="Value returns a nil message with its error, which matches no detail below"
		if valueErr != nil {
			continue
		}
		if _, isRequired := value.(*accountv1.UpdateRequired); isRequired {
			required := connect.NewError(connect.CodeFailedPrecondition, ErrUpdateRequired)
			for _, kept := range failure.Details() {
				required.AddDetail(kept)
			}
			maps.Copy(required.Meta(), failure.Meta())
			return required
		}
	}
	return err
}

// versionHandlerInterceptor takes WrapStreamingClient, which passes next through, from the nil UnaryInterceptorFunc:
// a server opens no client stream.
type versionHandlerInterceptor struct {
	connect.UnaryInterceptorFunc

	version uint32
}

// NewVersionHandlerInterceptor returns the server interceptor that answers a request whose header holds
// another version than version, or none, or something that is no number, with FAILED_PRECONDITION and an
// UpdateRequired detail, before the call runs.
func NewVersionHandlerInterceptor(version uint32) connect.Interceptor {
	return versionHandlerInterceptor{version: version}
}

func (i versionHandlerInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := i.check(req.Header().Get(HeaderVersion)); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i versionHandlerInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := i.check(conn.RequestHeader().Get(HeaderVersion)); err != nil {
			return err
		}
		return next(ctx, conn)
	}
}

func (i versionHandlerInterceptor) check(header string) error {
	if sent, err := strconv.ParseUint(header, 10, 32); err == nil && uint32(sent) == i.version {
		return nil
	}
	failure := connect.NewError(connect.CodeFailedPrecondition, ErrUpdateRequired)
	if detail, err := connect.NewErrorDetail(&accountv1.UpdateRequired{ServerVersion: i.version}); err == nil {
		failure.AddDetail(detail)
	}
	return failure
}
