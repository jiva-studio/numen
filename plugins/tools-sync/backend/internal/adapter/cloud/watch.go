package cloud

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// WatchAPI is the stream of change hints of the sync server.
type WatchAPI struct {
	session credentials
	watch   *syncclient.WatchClient
}

// NewWatchAPI returns the hints of the server of the config, over its stream client.
func NewWatchAPI(cfg Config) *WatchAPI {
	return &WatchAPI{session: newCredentials(cfg), watch: syncclient.NewWatchClient(cfg.Address, cfg.Stream, cfg.Token)}
}

// Watch opens the stream of change hints. An open the server refuses for want of a session signs in again once, and an
// open refused after that opens once more when a sign-in elsewhere replaced the token it was refused with.
func (c *WatchAPI) Watch(ctx context.Context) (ports.Watch, error) {
	var used string
	open := func() (*syncclient.WatchStream, error) {
		used = c.session.token()
		return c.watch.WatchChanges(ctx)
	}
	stream, err := call(ctx, c.session, open)
	if errors.Is(err, session.ErrUnauthenticated) && c.session.token() != used {
		stream, err = open()
		err = classifyError(err)
	}
	if err != nil {
		return nil, err
	}
	return newWatch(stream), nil
}

type watchResult struct {
	event ports.HintEvent
	err   error
}

// watch reads the stream in a goroutine of its own, so that Receive can end with its context.
type watch struct {
	stream    *syncclient.WatchStream
	events    chan watchResult
	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func newWatch(stream *syncclient.WatchStream) *watch {
	w := &watch{stream: stream, events: make(chan watchResult), stop: make(chan struct{}), done: make(chan struct{}), closeOnce: sync.Once{}}
	go w.forwardEvents()
	return w
}

func (w *watch) forwardEvents() {
	defer close(w.done)
	defer close(w.events)
	for {
		message, err := w.stream.Receive()
		result := watchResult{event: ports.HintEvent{RemoteVaultID: "", Seq: 0, Account: nil, Share: nil}, err: classifyError(err)}
		if err == nil {
			var isEvent bool
			if result.event, isEvent = readEvent(message); !isEvent {
				continue
			}
		}
		select {
		case w.events <- result:
		case <-w.stop:
			return
		}
		if err != nil {
			return
		}
	}
}

func readEvent(message *syncv1.WatchChangesResponse) (ports.HintEvent, bool) {
	event := ports.HintEvent{RemoteVaultID: "", Seq: 0, Account: nil, Share: nil}
	switch {
	case len(message.GetHint().GetVaultId()) > 0:
		event.RemoteVaultID, event.Seq = hex.EncodeToString(message.GetHint().GetVaultId()), message.GetHint().GetSeq()
	case message.GetAccount() != nil:
		account := message.GetAccount()
		event.Account = &ports.AccountHint{CatalogVersion: account.GetCatalogVersion(), ChainLength: account.GetChainLength(),
			IsEntitlementChanged: account.GetEntitlementChanged(), IsUsageChanged: account.GetUsageChanged()}
	case len(message.GetShare().GetShareRootId()) > 0:
		share := message.GetShare()
		event.Share = &ports.ShareHint{ShareRootID: hex.EncodeToString(share.GetShareRootId()), LogVersion: share.GetLogVersion(), Seq: share.GetSeq(),
			IsRotationDue: share.GetRotationDue()}
	default:
		return event, message.GetHeartbeat() != nil
	}
	return event, true
}

// GetHeartbeat returns the longest silence the server announced.
func (w *watch) GetHeartbeat() time.Duration { return w.stream.Heartbeat() }

// Receive returns the next hint or heartbeat, io.EOF at a clean end, or the error of ctx when it ends first.
func (w *watch) Receive(ctx context.Context) (ports.HintEvent, error) {
	if err := ctx.Err(); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="ports.HintEvent{RemoteVaultID: \"\", Seq: 0, Account: nil, Share: nil} is the zero value of ports.HintEvent"
		return ports.HintEvent{RemoteVaultID: "", Seq: 0, Account: nil, Share: nil}, fmt.Errorf("receive a hint: %w", err)
	}
	select {
	case result, isOpen := <-w.events:
		if !isOpen {
			// gomutants:disable-next-line RETURN_ZERO reason="ports.HintEvent{RemoteVaultID: \"\", Seq: 0, Account: nil, Share: nil} is the zero value of ports.HintEvent"
			return ports.HintEvent{RemoteVaultID: "", Seq: 0, Account: nil, Share: nil}, io.EOF
		}
		return result.event, result.err
	case <-ctx.Done():
		// gomutants:disable-next-line RETURN_ZERO reason="ports.HintEvent{RemoteVaultID: \"\", Seq: 0, Account: nil, Share: nil} is the zero value of ports.HintEvent"
		return ports.HintEvent{RemoteVaultID: "", Seq: 0, Account: nil, Share: nil}, fmt.Errorf("receive a hint: %w", ctx.Err())
	}
}

// Close ends the stream and waits for its reader.
func (w *watch) Close() error {
	var err error
	w.closeOnce.Do(func() {
		close(w.stop)
		err = w.stream.Close()
		<-w.done
	})
	return err
}
