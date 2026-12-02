package delivery

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
)

func TestOnlyAnEndedContextOrATimeoutIsAFailureOfTheCaller(t *testing.T) {
	if !isCallerFailure(t.Context(), connect.NewError(connect.CodeDeadlineExceeded, errors.New("late"))) {
		t.Error("a timeout is not a failure of the caller")
	}
	if !isCallerFailure(t.Context(), connect.NewError(connect.CodeCanceled, errors.New("stopped"))) {
		t.Error("a cancel is not a failure of the caller")
	}
	if isCallerFailure(t.Context(), connect.NewError(connect.CodeInternal, errors.New("broken"))) {
		t.Error("an answer of the plugin is a failure of the caller")
	}
}

func TestATimedOutConfigureSaysItDidNotTakeItsSettingsWithinTheTimeout(t *testing.T) {
	got := getConfigureFailureText(connect.NewError(connect.CodeDeadlineExceeded, errors.New("context deadline exceeded")))

	if got != "Did not take its settings within 3 seconds" {
		t.Errorf("text = %q, want %q", got, "Did not take its settings within 3 seconds")
	}
	if want := fmt.Sprintf("Did not take its settings within %d seconds", int(ConfigureTimeout.Seconds())); got != want {
		t.Errorf("text = %q, want the seconds of ConfigureTimeout: %q", got, want)
	}
}

func TestARefusedConfigureReadsTheMessageOfThePluginOrTheCode(t *testing.T) {
	withMessage := connect.NewError(connect.CodeFailedPrecondition, errors.New("Choose a model that is still offered"))
	if got := getConfigureFailureText(withMessage); got != "Choose a model that is still offered" {
		t.Errorf("text of a refusal with a message = %q, want the message", got)
	}
	withoutMessage := connect.NewError(connect.CodeFailedPrecondition, nil)
	if got := getConfigureFailureText(withoutMessage); got != connect.CodeFailedPrecondition.String() {
		t.Errorf("text of a refusal without a message = %q, want %q", got, connect.CodeFailedPrecondition.String())
	}
}
