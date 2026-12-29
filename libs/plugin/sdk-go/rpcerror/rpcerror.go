// Package rpcerror gives a plugin the error codes of the calls it serves, so that a
// plugin names no RPC library of its own.
package rpcerror

import (
	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
)

// Code is the code of a failed call, as its client reads it.
type Code int

// The codes a plugin answers with.
const (
	Canceled Code = iota + 1
	DeadlineExceeded
	FailedPrecondition
	Internal
	Unavailable
	Unauthenticated
	InvalidArgument
)

// New returns err as the failure of a call with the given code.
func New(code Code, err error) error {
	return connect.NewError(getConnectCode(code), err)
}

// NewKeyError returns the failure of a call with the given code, whose message is a key of the locale files of the plugin
// and whose params are the values of the parameters of the key.
func NewKeyError(code Code, key string, params map[string]string) error {
	return errorparams.NewError(getConnectCode(code), key, params)
}

func getConnectCode(code Code) connect.Code {
	switch code {
	case Canceled:
		return connect.CodeCanceled
	case DeadlineExceeded:
		return connect.CodeDeadlineExceeded
	case FailedPrecondition:
		return connect.CodeFailedPrecondition
	case Internal:
		return connect.CodeInternal
	case Unavailable:
		return connect.CodeUnavailable
	case Unauthenticated:
		return connect.CodeUnauthenticated
	case InvalidArgument:
		return connect.CodeInvalidArgument
	}
	return connect.CodeUnknown
}
