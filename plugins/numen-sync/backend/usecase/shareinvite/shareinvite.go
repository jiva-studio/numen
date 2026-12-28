// Package shareinvite shares a folder by a link: the sharer makes a link over a channel of the relay, the person who
// pastes it joins the channel, both show the same code, and the sharer approves the request, which adds the person as a
// reader of the folder and hands it the invitation over the same channel.
//
// A folder is shared read-only with another identity by a link, in three steps: the sharer makes the link
// (`StartShareInvitation`), the recipient pastes it (`AcceptShareInvitation`), and both show the same six-digit code;
// the sharer then allows (`ApproveShareRequest`) or declines (`DeclineShareRequest`). Allowing runs the add-reader use
// case of `usecase/share` with the identity the device sent, then sends the recipient the invitation over the same
// channel, which the recipient's plugin accepts at once. An empty folder is the whole vault: it is shared like any
// folder, every file of the vault is rewrapped, and it is refused (`ErrHoldsShare`, naming the share) while a folder
// inside it is shared, as a folder is refused (`ErrInsideShare`) while the vault is shared.
//
// The link is `numen-share:` and the base64url of `{v, p, f, i, e}` plus four bytes of its SHA-256: `p` is the text of
// a device-link payload (relay channel id, one-time X25519 public key, a 16-byte link secret, server origin), `f` the
// folder name (the vault name for the whole vault), `i` the fingerprint of the sharer identity, `e` the expiry in unix
// seconds. The handshake is the device-link handshake of `libs/shared/identity` (`LinkDisplayer` is the sharer,
// `LinkScanner` the recipient); the code is `LinkChannel.Code()`, derived from the keys of the channel, so a relay in
// the middle of the two sides makes the codes differ. The recipient sends its identity chain and device name sealed to
// the sharer after the hello, and nothing secret travels in the link besides the one-time public key and the link
// secret. A link works for one device (a second one gets a plain marker and reports "used"), until the relay ends the
// channel and 24 hours at most. The sharer keeps its links and requests in memory (the Hub), so they
// end when the plugin stops. While a request waits the plugin reports the health item `share-request-waiting`.
package shareinvite

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	// MaxLifetime is how long a link works, at most. The relay ends a channel sooner when its own lifetime is shorter.
	MaxLifetime     = 24 * time.Hour
	waitFor         = 10 * time.Second
	retryAfter      = time.Second
	maxDeliveryWait = time.Minute
	taskBuffer      = 16
	idSize          = 16
)

// Deps are what the use cases of sharing by link need besides the hub. Choose is optional.
type Deps struct {
	Relay         ports.Relay
	Health        ports.Health
	Clock         ports.Clock
	Identity      ports.Identity
	Device        ports.Device
	Sharing       ports.FolderSharer
	Receiving     ports.InvitationReceiver
	Random        io.Reader
	Links         ports.ShareLinks
	Server        string
	IsSameAddress func(a, b string) bool
	Choose        Chooser
}

// Chooser records that the person chose Numen Sync on this device.
type Chooser interface {
	Execute(ctx context.Context) error
}

// Hub keeps the links and requests of the plugin that run: it lives as long as the plugin does, and holds nothing
// that is not lost when the plugin stops.
type Hub struct {
	mu     sync.Mutex
	offers map[string]*offer
	joins  map[string]*join
	tasks  chan func(context.Context)
	warn   func(message string, err error)
}

// NewHub returns a hub with no link and no request. A request to join that fails gives warn its error.
func NewHub(warn func(message string, err error)) *Hub {
	return &Hub{mu: sync.Mutex{}, offers: map[string]*offer{}, joins: map[string]*join{}, tasks: make(chan func(context.Context), taskBuffer), warn: warn}
}

func (h *Hub) add(ctx context.Context, task func(context.Context)) error {
	select {
	case h.tasks <- task:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// offer is a link the sharer made. request is set when a person joined it and sent its identity; isRequestBusy while
// the sharer answers it; approval once the person was added as a reader. The approval is sealed once and every send
// sends the same bytes: each seal takes the next counter of the channel, and the person opens only the next one.
type offer struct {
	id            []byte
	vault         domain.VaultID
	folder        string
	name          string
	owner         string
	expiresAt     time.Time
	displayer     *identity.LinkDisplayer
	channel       *identity.LinkChannel
	request       *domainshare.LinkRequest
	approval      []byte
	isRequestBusy bool
	isDone        bool
}

// Request is a person who wants to read a folder, as the sharer lists it.
type Request struct {
	ID          string
	VaultID     domain.VaultID
	Folder      string
	Label       string
	DeviceName  string
	Fingerprint string
	Code        string
}
