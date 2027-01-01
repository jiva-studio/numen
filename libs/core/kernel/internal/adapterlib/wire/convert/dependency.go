package convert

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// ConvertDependencyFailureToWire identifies the failed part of a download without exposing paths or URLs.
func ConvertDependencyFailureToWire(err error) v1.DependencyFailure {
	var path *os.PathError
	var link *os.LinkError
	var network net.Error
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return v1.DependencyFailure_DEPENDENCY_FAILURE_NO_SPACE
	case errors.As(err, &path), errors.As(err, &link), errors.Is(err, io.ErrShortWrite):
		return v1.DependencyFailure_DEPENDENCY_FAILURE_STORAGE
	case errors.As(err, &network), errors.Is(err, io.ErrUnexpectedEOF):
		return v1.DependencyFailure_DEPENDENCY_FAILURE_NETWORK
	default:
		return v1.DependencyFailure_DEPENDENCY_FAILURE_UNSPECIFIED
	}
}
