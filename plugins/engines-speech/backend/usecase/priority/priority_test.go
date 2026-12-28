package priority_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/priority"
)

func TestARecordingWaitsUntilTheLastDictationEnds(t *testing.T) {
	dictations := &priority.Dictations{}
	endFirst, endSecond := dictations.StartDictation(), dictations.StartDictation()
	endFirst()
	endFirst()
	waited := make(chan error, 1)
	go func() { waited <- dictations.WaitForDictations(t.Context()) }()
	select {
	case err := <-waited:
		t.Fatalf("the recording went on while a dictation ran: %v", err)
	default:
	}
	endSecond()
	if err := <-waited; err != nil {
		t.Errorf("the wait ended with %v", err)
	}
}

func TestAWaitThatIsCanceledEnds(t *testing.T) {
	dictations := &priority.Dictations{}
	defer dictations.StartDictation()()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := dictations.WaitForDictations(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("the canceled wait returned %v", err)
	}
}
