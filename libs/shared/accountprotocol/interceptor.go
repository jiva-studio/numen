package accountprotocol

import (
	"context"
	"strconv"

	"connectrpc.com/connect"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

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
