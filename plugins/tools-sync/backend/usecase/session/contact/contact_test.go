package contact

import (
	"errors"
	"testing"
)

func TestContact_KeepsTheOutcomeOfTheLastCall(t *testing.T) {
	t.Parallel()
	away := errors.New("away")
	c := New()
	if err := c.GetFailure(); err != nil {
		t.Errorf("GetFailure before any call = %v, want nil", err)
	}

	c.Record(away)
	if err := c.GetFailure(); !errors.Is(err, away) {
		t.Errorf("GetFailure after a failed call = %v, want %v", err, away)
	}

	c.Record(nil)
	if err := c.GetFailure(); err != nil {
		t.Errorf("GetFailure after an answered call = %v, want nil", err)
	}
}
