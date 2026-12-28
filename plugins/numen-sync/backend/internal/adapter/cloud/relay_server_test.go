package cloud_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func checkMessage(t *testing.T, device *cloud.Relay, channel []byte, side relay.Side, want string) {
	t.Helper()
	got, err := device.WaitMessages(t.Context(), channel, side, 0, time.Second)
	if err != nil || len(got.Messages) != 1 || string(got.Messages[0].Body) != want {
		t.Errorf("messages for side %d = %+v, error = %v, want %q", side, got, err, want)
	}
}

func TestRelay_CarriesAMessageEachWayAndRefusesASecondReaderOfAClosedChannel(t *testing.T) {
	server := stacktest.NewServer(t, stacktest.NewClock(stacktest.GetStart()))
	sharer := cloud.NewRelay(server.AccountURL, server.NewHTTP())
	reader := cloud.NewRelay(server.AccountURL, server.NewHTTP())
	second := cloud.NewRelay(server.AccountURL, server.NewHTTP())
	channel, err := sharer.CreateChannel(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := reader.SendMessage(t.Context(), channel.ID, relay.Displayer, []byte("may I read")); err != nil {
		t.Fatal(err)
	}
	checkMessage(t, sharer, channel.ID, relay.Displayer, "may I read")
	if _, err := sharer.SendMessage(t.Context(), channel.ID, relay.Scanner, []byte("approved")); err != nil {
		t.Fatal(err)
	}
	checkMessage(t, reader, channel.ID, relay.Scanner, "approved")

	if err := sharer.CloseChannel(t.Context(), channel.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := second.SendMessage(t.Context(), channel.ID, relay.Displayer, []byte("may I read")); !errors.Is(err, relay.ErrChannelGone) {
		t.Errorf("a second reader after the close: error = %v, want ErrChannelGone", err)
	}
}
