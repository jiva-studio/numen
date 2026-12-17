package computeprotocol

import (
	"context"
	"errors"
	"strconv"

	"connectrpc.com/connect"

	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
)

// errUpdateRequired is the message of the refusal of a request of another protocol version.
var errUpdateRequired = errors.New("the Compute server needs another version of Numen")

type versionHandlerInterceptor struct{ version uint32 }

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

func (versionHandlerInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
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
	failure := connect.NewError(connect.CodeFailedPrecondition, errUpdateRequired)
	if detail, err := connect.NewErrorDetail(&computev1.UpdateRequired{ServerVersion: i.version}); err == nil {
		failure.AddDetail(detail)
	}
	return failure
}
