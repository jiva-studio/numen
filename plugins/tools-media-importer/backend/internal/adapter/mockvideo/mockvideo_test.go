package mockvideo

import "testing"

func TestCanHandleRejectsMalformedAddresses(t *testing.T) {
	if (Video{}).CanHandle("https://youtu.be/%") {
		t.Error("CanHandle accepted a malformed address")
	}
}
