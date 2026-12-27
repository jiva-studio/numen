package core_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// linkRelay is the part of an account server two phones link through: it hands the messages of one channel to the side
// they are for and keeps the last chain it was given. It refuses nothing.
type linkRelay struct {
	accountv1connect.UnimplementedLinkServiceHandler
	accountv1connect.UnimplementedAccountServiceHandler

	mu       sync.Mutex
	changed  chan struct{}
	seq      uint32
	messages map[accountv1.LinkSide][]*accountv1.LinkMessage
	isClosed bool
	chain    []byte
}

func newLinkRelay() *linkRelay {
	return &linkRelay{changed: make(chan struct{}), messages: map[accountv1.LinkSide][]*accountv1.LinkMessage{}}
}

func (r *linkRelay) mount(mux *http.ServeMux) {
	mux.Handle(accountv1connect.NewLinkServiceHandler(r))
	mux.Handle(accountv1connect.NewAccountServiceHandler(r))
}

func (r *linkRelay) change(apply func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	apply()
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *linkRelay) CreateChannel(
	context.Context, *connect.Request[accountv1.CreateChannelRequest],
) (*connect.Response[accountv1.CreateChannelResponse], error) {
	return connect.NewResponse(&accountv1.CreateChannelResponse{
		ChannelId: []byte("0123456789abcdef"), ExpiresAt: container.GetClock(container.NewResources()).Now().Add(10 * time.Minute).Unix(),
	}), nil
}

func (r *linkRelay) SendMessage(
	_ context.Context, req *connect.Request[accountv1.SendMessageRequest],
) (*connect.Response[accountv1.SendMessageResponse], error) {
	answer := &accountv1.SendMessageResponse{}
	r.change(func() {
		r.seq++
		answer.Seq = r.seq
		to := req.Msg.GetTo()
		r.messages[to] = append(r.messages[to], &accountv1.LinkMessage{Seq: r.seq, Body: req.Msg.GetBody()})
	})
	return connect.NewResponse(answer), nil
}

func (r *linkRelay) read(reader accountv1.LinkSide, after uint32) (*accountv1.WaitMessagesResponse, <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	unread := slices.DeleteFunc(slices.Clone(r.messages[reader]), func(one *accountv1.LinkMessage) bool { return one.GetSeq() <= after })
	return &accountv1.WaitMessagesResponse{Messages: unread, IsClosed: r.isClosed}, r.changed
}

func (r *linkRelay) WaitMessages(
	ctx context.Context, req *connect.Request[accountv1.WaitMessagesRequest],
) (*connect.Response[accountv1.WaitMessagesResponse], error) {
	timeout := time.After(time.Duration(req.Msg.GetWaitSeconds()) * time.Second)
	for {
		answer, changed := r.read(req.Msg.GetReader(), req.Msg.GetAfterSeq())
		if len(answer.GetMessages()) > 0 || answer.GetIsClosed() {
			return connect.NewResponse(answer), nil
		}
		select {
		case <-changed:
		case <-timeout:
			return connect.NewResponse(answer), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (r *linkRelay) CloseChannel(
	context.Context, *connect.Request[accountv1.CloseChannelRequest],
) (*connect.Response[accountv1.CloseChannelResponse], error) {
	r.change(func() { r.isClosed = true })
	return connect.NewResponse(&accountv1.CloseChannelResponse{}), nil
}

func (r *linkRelay) AppendChain(
	_ context.Context, req *connect.Request[accountv1.AppendChainRequest],
) (*connect.Response[accountv1.AppendChainResponse], error) {
	r.change(func() { r.chain = req.Msg.GetChain() })
	return connect.NewResponse(&accountv1.AppendChainResponse{Accepted: true, Chain: req.Msg.GetChain()}), nil
}

func (r *linkRelay) GetAccountChain(
	context.Context, *connect.Request[accountv1.GetAccountChainRequest],
) (*connect.Response[accountv1.GetAccountChainResponse], error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return connect.NewResponse(&accountv1.GetAccountChainResponse{Chain: r.chain}), nil
}

func startPhoneOnAccountServer(t *testing.T, server string) *phone {
	t.Helper()
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(`{"v":1,%q:{"server":%q}}`, accountPlugin, server))
	return startPhone(t, dir, newMemoryKeyVault())
}

func (p *phone) askLink(t *testing.T, path string, body map[string]any) {
	t.Helper()
	if answer := p.ask(t, path, body); answer["error"] != nil {
		t.Fatalf("%s answered %v", path, answer)
	}
}

func (p *phone) waitForLink(t *testing.T, phase string) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var link map[string]any
	waitFor(ctx, t, "the link to be in "+phase, func() bool {
		link = asMap(t, p.ask(t, numenv1connect.IdentityServiceGetLinkProcedure, map[string]any{})["link"])
		if link["phase"] == "LINK_PHASE_FAILED" {
			t.Fatalf("the link failed on the way to %s: %v", phase, link)
		}
		return link["phase"] == phase
	})
	return link
}

func (p *phone) countDevices(t *testing.T) int {
	t.Helper()
	return len(asList(t, p.ask(t, numenv1connect.IdentityServiceListDevicesProcedure, map[string]any{})["devices"]))
}

// Each phone runs its own core and its own account plugin; only the account server between them is a stand-in.
func TestAPhoneJoinsTheIdentityOfAnotherPhoneByItsQRCode(t *testing.T) {
	server := startAccountStandIn(t, newLinkRelay().mount)
	host, joiner := startPhoneOnAccountServer(t, server), startPhoneOnAccountServer(t, server)
	account := asString(t, host.createIdentity(t)["accountFingerprint"])

	host.askLink(t, numenv1connect.IdentityServiceStartLinkProcedure, map[string]any{"role": "LINK_ROLE_HOST", "mode": "LINK_MODE_SHOW"})
	shown := host.waitForLink(t, "LINK_PHASE_WAITING_FOR_PEER")
	joiner.askLink(t, numenv1connect.IdentityServiceStartLinkProcedure, map[string]any{
		"role": "LINK_ROLE_JOINER", "mode": "LINK_MODE_SCAN", "scannedText": shown["qrText"],
	})
	host.waitForLink(t, "LINK_PHASE_CONFIRM_PEER")
	host.askLink(t, numenv1connect.IdentityServiceDecideLinkProcedure, map[string]any{"approve": true})
	offered := joiner.waitForLink(t, "LINK_PHASE_CONFIRM_ACCOUNT")
	before := joiner.getAccountFingerprint(t)
	joiner.askLink(t, numenv1connect.IdentityServiceConfirmJoinProcedure, map[string]any{"approve": true})
	joiner.waitForLink(t, "LINK_PHASE_LINKED")
	host.waitForLink(t, "LINK_PHASE_LINKED")

	if offered["accountFingerprint"] != account || before != "" {
		t.Errorf("the new phone was offered %v and had the identity %q, want %s offered and none taken before the person confirms", offered, before, account)
	}
	if got := joiner.getAccountFingerprint(t); got != account {
		t.Errorf("the new phone has the identity %q, want %s", got, account)
	}
	if hosts, joiners := host.countDevices(t), joiner.countDevices(t); hosts != 2 || joiners != 2 {
		t.Errorf("the phones list %d and %d devices, want 2 on each", hosts, joiners)
	}
}
