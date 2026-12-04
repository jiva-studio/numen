package note

import (
	"errors"
	"testing"
)

func TestCheckRoom_RefusesAListAtTheLimit(t *testing.T) {
	if err := CheckRoom(maxHeld - 1); err != nil {
		t.Errorf("a list one short of the limit = %v, want room", err)
	}
	if err := CheckRoom(maxHeld); !errors.Is(err, ErrTooManyPages) {
		t.Errorf("a list at the limit = %v, want ErrTooManyPages", err)
	}
}
