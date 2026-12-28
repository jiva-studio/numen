package account_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func TestGetLinkWork_ReturnsEveryFieldOfTheResponse(t *testing.T) {
	var received *v1.GetLinkWorkRequest
	client := dialHost(t, numenv1connect.HostAccountServiceGetLinkWorkProcedure, &v1.GetLinkWorkResponse{
		Version: 9, IsActive: true, WantsChannel: true, ChannelId: []byte("channel"), Server: "https://sync.example.org",
		Outbound: [][]byte{[]byte("first"), []byte("second")}, IsClosed: true, IsJoined: true,
	}, &received)

	work, err := client.GetLinkWork(t.Context(), 8, 0)

	want := account.LinkWork{
		Version: 9, IsActive: true, WantsChannel: true, ChannelID: []byte("channel"), Server: "https://sync.example.org",
		Outbound: [][]byte{[]byte("first"), []byte("second")}, IsClosed: true, IsJoined: true,
	}
	if err != nil || !reflect.DeepEqual(work, want) {
		t.Errorf("work = %+v, %v, want %+v", work, err, want)
	}
}

func TestGetLinkWork_SendsTheVersionAndTheWaitInWholeSeconds(t *testing.T) {
	for wait, want := range map[time.Duration]uint32{-time.Second: 0, 0: 0, 1500 * time.Millisecond: 1, 20 * time.Second: 20} {
		var received *v1.GetLinkWorkRequest
		client := dialHost(t, numenv1connect.HostAccountServiceGetLinkWorkProcedure, &v1.GetLinkWorkResponse{}, &received)

		_, err := client.GetLinkWork(t.Context(), 8, wait)

		if err != nil || received.GetSinceVersion() != 8 || received.GetWaitSeconds() != want {
			t.Errorf("a wait of %v is sent as %v, %v, want version 8 and %d seconds", wait, received, err, want)
		}
	}
}

func TestSetLinkChannel_SendsTheChannel(t *testing.T) {
	var received *v1.SetLinkChannelRequest
	client := dialHost(t, numenv1connect.HostAccountServiceSetLinkChannelProcedure, &v1.SetLinkChannelResponse{}, &received)

	err := client.SetLinkChannel(t.Context(), []byte("0123456789abcdef"))

	if err != nil || string(received.GetChannelId()) != "0123456789abcdef" {
		t.Errorf("error = %v for the channel %q, want the channel sent", err, received.GetChannelId())
	}
}

func TestClient_SendsTheInboundBlobOfTheLink(t *testing.T) {
	var received *v1.PutLinkInboundRequest
	client := dialHost(t, numenv1connect.HostAccountServicePutLinkInboundProcedure, &v1.PutLinkInboundResponse{}, &received)

	err := client.PutLinkInbound(t.Context(), []byte("blob"))

	if err != nil || string(received.GetBlob()) != "blob" {
		t.Errorf("error = %v for the blob %q, want the blob sent", err, received.GetBlob())
	}
}

func TestGetChainPublish_ReturnsEveryFieldOfTheResponse(t *testing.T) {
	for code, progress := range map[v1.RevokeProgress]account.RevokeProgress{
		v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED:    0,
		v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT:     account.RevokeSignedOut,
		v1.RevokeProgress_REVOKE_PROGRESS_HELD:           account.RevokeHeld,
		v1.RevokeProgress_REVOKE_PROGRESS_BOUNDARY_STALE: account.RevokeBoundaryStale,
		v1.RevokeProgress_REVOKE_PROGRESS_FAILED:         account.RevokeFailed,
		v1.RevokeProgress(99):                            0,
	} {
		var received *v1.GetChainPublishRequest
		client := dialHost(t, numenv1connect.HostAccountServiceGetChainPublishProcedure, &v1.GetChainPublishResponse{
			IsPending: true, Chain: []byte("chain"), IsReady: true, IsBounded: true, RevokedDeviceSignKey: []byte("phone"),
			IsAnswerDue: true, RevokeProgress: code, StaleChainLength: 5,
		}, &received)

		pending, err := client.GetChainPublish(t.Context())

		want := account.ChainPublish{
			IsPending: true, Chain: []byte("chain"), IsReady: true, IsBounded: true, RevokedDevice: []byte("phone"),
			IsAnswerDue: true, Progress: progress, StaleChainLength: 5,
		}
		if err != nil || !reflect.DeepEqual(pending, want) {
			t.Errorf("%s: pending = %+v, %v, want %+v", code, pending, err, want)
		}
	}
}

func TestClient_SendsTheAnswerOfTheServerToAPublishedChain(t *testing.T) {
	for _, isAccepted := range []bool{true, false} {
		var received *v1.PutChainPublishedRequest
		client := dialHost(t, numenv1connect.HostAccountServicePutChainPublishedProcedure, &v1.PutChainPublishedResponse{}, &received)

		err := client.PutChainPublished(t.Context(), isAccepted, []byte("latest"))

		if err != nil || received.GetAccepted() != isAccepted || string(received.GetLatest()) != "latest" {
			t.Errorf("error = %v for the request %v, want accepted = %v and the latest chain sent", err, received, isAccepted)
		}
	}
}

func TestAdoptChain_SendsTheChain(t *testing.T) {
	var received *v1.AdoptChainRequest
	client := dialHost(t, numenv1connect.HostAccountServiceAdoptChainProcedure, &v1.AdoptChainResponse{}, &received)

	err := client.AdoptChain(t.Context(), []byte("chain"))

	if err != nil || string(received.GetChain()) != "chain" {
		t.Errorf("error = %v for the chain %q, want the chain sent", err, received.GetChain())
	}
}

func TestClient_SendsTheBoundariesOfARevokeAndReturnsTheChainToPublish(t *testing.T) {
	var received *v1.PutRevokeBoundariesRequest
	client := dialHost(t, numenv1connect.HostAccountServicePutRevokeBoundariesProcedure, &v1.PutRevokeBoundariesResponse{Chain: []byte("chain")}, &received)
	share := account.LogPosition{Log: []byte("share"), Version: 2, Hash: [32]byte{2}}
	catalog := account.LogPosition{Log: []byte("catalog"), Version: 7, Hash: [32]byte{7}}

	chain, err := client.PutRevokeBoundaries(t.Context(), []byte("phone"), []account.LogPosition{share, catalog})

	if err != nil || string(chain) != "chain" || string(received.GetDeviceSignKey()) != "phone" || received.GetIsDeclined() {
		t.Errorf("chain = %q, %v for the request %v, want the chain of the host for the phone", chain, err, received)
	}
	sent := make([]account.LogPosition, 0, len(received.GetBoundaries()))
	for _, position := range received.GetBoundaries() {
		sent = append(sent, account.LogPosition{Log: position.GetLog(), Version: position.GetVersion(), Hash: [32]byte(position.GetHash())})
	}
	if want := []account.LogPosition{share, catalog}; !reflect.DeepEqual(sent, want) {
		t.Errorf("boundaries = %+v, want %+v", sent, want)
	}
}

func TestDeclineRevoke_SendsADeclineWithoutBoundaries(t *testing.T) {
	var received *v1.PutRevokeBoundariesRequest
	client := dialHost(t, numenv1connect.HostAccountServicePutRevokeBoundariesProcedure, &v1.PutRevokeBoundariesResponse{Chain: []byte("chain")}, &received)

	chain, err := client.DeclineRevoke(t.Context(), []byte("phone"))

	if err != nil || string(chain) != "chain" || string(received.GetDeviceSignKey()) != "phone" || !received.GetIsDeclined() || len(received.GetBoundaries()) != 0 {
		t.Errorf("chain = %q, %v for the request %v, want a decline for the phone", chain, err, received)
	}
}

func TestClient_SendsTheProgressOfARevokeAndTheDetail(t *testing.T) {
	for progress, want := range map[account.RevokeProgress]v1.RevokeProgress{
		0:                           v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED,
		account.RevokeSignedOut:     v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT,
		account.RevokeHeld:          v1.RevokeProgress_REVOKE_PROGRESS_HELD,
		account.RevokeBoundaryStale: v1.RevokeProgress_REVOKE_PROGRESS_BOUNDARY_STALE,
		account.RevokeFailed:        v1.RevokeProgress_REVOKE_PROGRESS_FAILED,
	} {
		var received *v1.PutRevokeProgressRequest
		client := dialHost(t, numenv1connect.HostAccountServicePutRevokeProgressProcedure, &v1.PutRevokeProgressResponse{}, &received)

		err := client.PutRevokeProgress(t.Context(), []byte("phone"), progress, "no connection")

		if err != nil || received.GetProgress() != want || string(received.GetDeviceSignKey()) != "phone" || received.GetDetail() != "no connection" {
			t.Errorf("error = %v for the request %v, want the progress %s of the phone with the detail", err, received, want)
		}
	}
}

func TestClient_SendsTheLengthOfTheChainOfTheServer(t *testing.T) {
	var received *v1.PutChainStaleRequest
	client := dialHost(t, numenv1connect.HostAccountServicePutChainStaleProcedure, &v1.PutChainStaleResponse{}, &received)

	err := client.PutChainStale(t.Context(), 12)

	if err != nil || received.GetChainLength() != 12 {
		t.Errorf("error = %v for the length %d, want 12 sent", err, received.GetChainLength())
	}
}
