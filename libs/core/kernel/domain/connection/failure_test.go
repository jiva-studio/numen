package connection_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
)

func TestEachFailureReasonHasItsWords(t *testing.T) {
	for reason, want := range map[connection.FailureReason]string{
		connection.FailureReasonRejectedKey:          "key rejected",
		connection.FailureReasonPaymentRequired:      "payment required",
		connection.FailureReasonRateLimited:          "rate limited",
		connection.FailureReasonInvalidRequest:       "invalid request",
		connection.FailureReasonUnavailable:          "unavailable",
		connection.FailureReasonModelDownloading:     "model downloading",
		connection.FailureReasonModelDownloadFailed:  "model download failed",
		connection.FailureReasonModelDownloadNetwork: "model download failed on the network",
		connection.FailureReasonModelDownloadStorage: "model could not be written",
		connection.FailureReasonModelDownloadNoSpace: "not enough space for the model",
		connection.FailureReason(99):                 "unavailable",
	} {
		if got := reason.String(); got != want {
			t.Errorf("FailureReason(%d) = %q, want %q", int(reason), got, want)
		}
	}
}
