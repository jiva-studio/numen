package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

const identityUsage = `usage:
  numen identity create
  numen identity restore [--mark <chain mark>]
  numen identity show
  numen identity devices`

// ErrNoKeyStore is the error of an identity command on an installation that keeps no keys.
var ErrNoKeyStore = errors.New("this installation keeps no keys")

// Identity is the use cases the identity commands call, over the keys this installation keeps.
type Identity struct {
	Get     *identity.GetIdentity
	Create  *identity.CreateIdentityOfNewWords
	Restore *identity.StartRestore
	Devices *devicelink.ListDevices
}

// identityCommand dispatches `identity` to the subcommand named by its first argument.
type identityCommand struct {
	subcommands []command
}

func newIdentityCommand(session Session) identityCommand {
	return identityCommand{subcommands: []command{
		createIdentityCommand{session: session},
		restoreIdentityCommand{session: session},
		showIdentityCommand{session: session},
		listDevicesCommand{session: session},
	}}
}

func (identityCommand) Name() string { return "identity" }

func (c identityCommand) Synopsis() string {
	lines := make([]string, len(c.subcommands))
	for i, sub := range c.subcommands {
		lines[i] = sub.Synopsis()
	}
	return strings.Join(lines, "\n")
}

func (c identityCommand) Run(ctx context.Context, term terminal, args []string) error {
	if len(args) == 0 {
		return errors.New(identityUsage)
	}
	for _, sub := range c.subcommands {
		if sub.Name() == args[0] {
			return sub.Run(ctx, term, args[1:])
		}
	}
	return fmt.Errorf("unknown identity command %q", args[0])
}

type createIdentityCommand struct {
	session Session
}

func (createIdentityCommand) Name() string { return "create" }

func (createIdentityCommand) Synopsis() string {
	return "  numen identity create                    make the identity of this device and print its recovery words"
}

func (c createIdentityCommand) Run(ctx context.Context, term terminal, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: numen identity create")
	}
	use, err := c.session.OpenIdentity()
	if err != nil {
		return err
	}
	created, err := use.Create.Execute(ctx)
	if err != nil {
		return err
	}
	r := newReporter(term.out)
	r.WriteFormat("words   %s\n", strings.Join(created.Words, " "))
	writeIdentity(r, created.Identity)
	return r.Err()
}

type restoreIdentityCommand struct {
	session Session
}

func (restoreIdentityCommand) Name() string { return "restore" }

func (restoreIdentityCommand) Synopsis() string {
	return "  numen identity restore [--mark <mark>]   restore the account of the recovery words read from stdin"
}

func (c restoreIdentityCommand) Run(ctx context.Context, term terminal, args []string) error {
	fs := flag.NewFlagSet("identity restore", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mark := fs.String("mark", "", "the chain mark of the recovery kit")
	rest, err := parseInterspersedFlags(fs, args)
	if err != nil || len(rest) != 0 {
		return errors.New("usage: numen identity restore [--mark <chain mark>] < words")
	}
	words, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read the recovery words: %w", err)
	}
	use, err := c.session.OpenIdentity()
	if err != nil {
		return err
	}
	// The person who runs the command without a mark chose to restore without one.
	if err := use.Restore.Execute(ctx, strings.Fields(string(words)), *mark, *mark == ""); err != nil {
		return err
	}
	r := newReporter(term.out)
	r.WriteLine("restore started: it completes when a plugin of the account reads the account from its server")
	return r.Err()
}

type showIdentityCommand struct {
	session Session
}

func (showIdentityCommand) Name() string { return "show" }

func (showIdentityCommand) Synopsis() string {
	return "  numen identity show                      show the account and the device of this identity"
}

func (c showIdentityCommand) Run(ctx context.Context, term terminal, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: numen identity show")
	}
	use, err := c.session.OpenIdentity()
	if err != nil {
		return err
	}
	found, err := use.Get.Execute(ctx)
	if err != nil {
		return err
	}
	r := newReporter(term.out)
	writeIdentity(r, found)
	return r.Err()
}

type listDevicesCommand struct {
	session Session
}

func (listDevicesCommand) Name() string { return "devices" }

func (listDevicesCommand) Synopsis() string {
	return "  numen identity devices                   list the devices of the account of this identity"
}

func (c listDevicesCommand) Run(ctx context.Context, term terminal, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: numen identity devices")
	}
	use, err := c.session.OpenIdentity()
	if err != nil {
		return err
	}
	devices, err := use.Devices.Execute(ctx)
	if err != nil {
		return err
	}
	r := newReporter(term.out)
	for _, device := range devices {
		this := ""
		switch {
		case device.IsThis:
			this = "  (this device)"
		case device.IsRevoked:
			this = "  removed " + device.RemovedAt.UTC().Format(time.RFC3339)
		}
		r.WriteFormat("%s  %s  added %s%s\n", device.Fingerprint, device.Name, device.AddedAt.UTC().Format(time.RFC3339), this)
	}
	return r.Err()
}

func writeIdentity(r *reporter, found identitydomain.Identity) {
	r.WriteFormat("account %s\ndevice  %s  %s\n", found.AccountFingerprint, found.DeviceFingerprint, found.DeviceName)
}
