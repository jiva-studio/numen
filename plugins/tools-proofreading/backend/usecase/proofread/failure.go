package proofread

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// kindError is a version of a kind the plugin does not proofread.
type kindError struct {
	version domain.TextVersionID
	kind    domain.TextKind
}

func (e *kindError) Error() string {
	return fmt.Sprintf("%s is %s text: the plugin does not proofread this text kind", e.version, e.kind)
}

// DescribeFailure returns the key and the params of the sentence a person reads for a failure of the proofreading of
// the file at path.
func DescribeFailure(path string, err error) (key string, params map[string]string) {
	if errors.Is(err, ErrNoConnection) {
		return "error.noConnection", map[string]string{}
	}
	if errors.Is(err, errNoText) {
		return "error.noText", map[string]string{"path": path}
	}
	if unsupported, isUnsupported := errors.AsType[*kindError](err); isUnsupported {
		return "error.unsupportedKind", map[string]string{
			"version": string(unsupported.version), "kind": string(unsupported.kind),
		}
	}
	if all, isAllFailed := errors.AsType[*connection.AllFailedError](err); isAllFailed {
		return describeConnections(all.Failures)
	}
	if stopped, isStopped := errors.AsType[*connection.StoppedError](err); isStopped {
		return getReasonKey(stopped.Code), map[string]string{"connections": stopped.ConnectionName}
	}
	return "error.notProofread", map[string]string{"path": path}
}

func describeConnections(failures []connection.Failure) (key string, params map[string]string) {
	names := make([]string, len(failures))
	key = "error.connectionsFailed"
	for i, one := range failures {
		names[i] = one.ConnectionName
		switch reason := getReasonKey(one.Code); {
		case i == 0:
			key = reason
		case key != reason:
			key = "error.connectionsFailed"
		}
	}
	return key, map[string]string{"connections": strings.Join(names, ", ")}
}

func getReasonKey(reason connection.Reason) string {
	switch reason {
	case connection.ReasonRejectedKey:
		return "error.connectionsFailed.rejectedKey"
	case connection.ReasonPaymentRequired:
		return "error.connectionsFailed.paymentRequired"
	case connection.ReasonRateLimited:
		return "error.connectionsFailed.rateLimited"
	case connection.ReasonInvalidRequest:
		return "error.connectionsFailed.invalidRequest"
	case connection.ReasonUnavailable, connection.ReasonModelDownloading, connection.ReasonModelDownloadFailed,
		connection.ReasonModelDownloadNetwork, connection.ReasonModelDownloadStorage, connection.ReasonModelDownloadNoSpace:
	}
	return "error.connectionsFailed.unavailable"
}
