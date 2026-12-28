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

func TestTheErrorOfATimedOutConfigureHasTheSecondsOfConfigureTimeout(t *testing.T) {
	want := fmt.Sprintf("configure plugin %s: Did not take its settings within %d seconds", orchardPlugin, int(ConfigureTimeout.Seconds()))

	late := newRefusedError(orchardPlugin, connect.NewError(connect.CodeDeadlineExceeded, errors.New("context deadline exceeded")), false)
	if got := late.Error(); got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
	canceled := newRefusedError(orchardPlugin, connect.NewError(connect.CodeCanceled, errors.New("context deadline exceeded")), true)
	if got := canceled.Error(); got != want {
		t.Errorf("error of a timed out cancel = %q, want %q", got, want)
	}
}

func TestARefusedConfigureReadsTheMessageOfThePluginOrTheCode(t *testing.T) {
	withMessage := connect.NewError(connect.CodeFailedPrecondition, errors.New("Choose a model that is still offered"))
	if got := newRefusedError(orchardPlugin, withMessage, false).Text; got != "Choose a model that is still offered" {
		t.Errorf("text of a refusal with a message = %q, want the message", got)
	}
	withoutMessage := connect.NewError(connect.CodeFailedPrecondition, nil)
	if got := newRefusedError(orchardPlugin, withoutMessage, false).Text; got != connect.CodeFailedPrecondition.String() {
		t.Errorf("text of a refusal without a message = %q, want %q", got, connect.CodeFailedPrecondition.String())
	}
}

// A start that is stopped while it launches ends its wait for the first configuration after the next start
// began its own, which must still hold back the callers of the next start.
func TestTheWaitForTheFirstConfigurationLastsUntilEveryStartEndedIt(t *testing.T) {
	d := New(&stoppedHost{revision: "pears-128"})
	d.AwaitFirstConfigure(orchardPlugin)
	d.AwaitFirstConfigure(orchardPlugin)

	d.ClearFirstConfigure(orchardPlugin)

	if !d.IsAwaitingFirstConfigure(orchardPlugin) {
		t.Fatal("the end of the stopped start ended the wait of the next start")
	}
	d.ClearFirstConfigure(orchardPlugin)
	if err := d.WaitFirstConfigure(t.Context(), orchardPlugin); err != nil {
		t.Fatalf("the wait did not end with the last start: %v", err)
	}
	if d.IsAwaitingFirstConfigure(orchardPlugin) {
		t.Error("the plugin still awaits its first configuration after every start ended the wait")
	}
}
