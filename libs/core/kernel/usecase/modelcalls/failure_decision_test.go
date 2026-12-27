package modelcalls

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
)

func TestDecideFailureGivesOneDecisionForEachError(t *testing.T) {
	boom := errors.New("boom")
	skip := func(reason string) *connection.Failure {
		return &connection.Failure{ConnectionName: "Office", Reason: reason, Code: connection.FailureReasonUnavailable}
	}
	for name, c := range map[string]struct {
		err  error
		want failureDecision
	}{
		"an error of the consumer ends the call as it is": {&consumerError{err: boom}, failureDecision{err: boom}},
		"a full queue skips the row":                      {errQueueTimeout, failureDecision{isSkipped: true, skip: skip("busy")}},
		"a provider that does not start skips the row":    {&openError{err: boom}, failureDecision{isSkipped: true, skip: skip("unavailable")}},
		"a missing key skips the row":                     {connection.ErrSecretMissing, failureDecision{isSkipped: true, skip: skip("key missing")}},
		"a key store that fails skips the row":            {connection.ErrKeyStore, failureDecision{isSkipped: true, skip: skip("key store failed")}},
		"a connection edited in the call is read again":   {connection.ErrStaleRevision, failureDecision{isSkipped: true, isStale: true, skip: skip("changed during the call")}},
		"a wrong request ends the call": {
			&connection.StopError{Reason: connection.FailureReasonInvalidRequest},
			failureDecision{err: &connection.StoppedError{ConnectionName: "Office", Reason: "invalid request", Code: connection.FailureReasonInvalidRequest}},
		},
		"a refusal keeps the wait of the service": {
			&connection.TryNextError{Reason: connection.FailureReasonRateLimited, RetryAfter: 5 * time.Second},
			failureDecision{reason: connection.FailureReasonRateLimited, retryAfter: 5 * time.Second},
		},
		"an unknown error is an unavailable service": {boom, failureDecision{reason: connection.FailureReasonUnavailable}},
	} {
		if got := decideFailure(connection.Resolution{Name: "Office"}, c.err); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: decision = %+v, want %+v", name, got, c.want)
		}
	}
}
