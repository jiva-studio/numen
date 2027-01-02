//go:build numen_debug

// Command dev runs the phone core on a computer for the page under `npm run dev`: the same core the phone binds, with
// a key file, the host name and a settings file in place of what Android gives it. It writes one JSON line with the
// port, the token, the folder and the plugin services once it serves, and stops on SIGINT, SIGTERM or the end of its
// input. A missing settings file stops it with a body for the local test server, so the dev core never signs in to
// the production server by default.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
	numensync "github.com/jiva-studio/numen/plugins/numen-sync"
)

const defaultOrigin = "http://localhost:5173"

// The feedback of the dev core goes to a local server, never to the production one.
const (
	feedbackVariable = "NUMEN_FEEDBACK_SERVER"
	devFeedback      = "http://127.0.0.1:8788"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// options are the folder of the core, its settings file and the origin of the page, read from the flags, then
// NUMEN_DEV_DIR and NUMEN_DEV_SETTINGS, then the defaults.
type options struct {
	dir      string
	settings string
	origin   string
}

// servingLine is the line the command writes once the core serves.
type servingLine struct {
	Port               int    `json:"port"`
	Token              string `json:"token"`
	Dir                string `json:"dir"`
	SyncService        string `json:"syncService"`
	AccountService     string `json:"accountService"`
	ComputeService     string `json:"computeService"`
	ChatHistoryService string `json:"chatHistoryService"`
	TermsURL           string `json:"termsUrl"`
	PrivacyURL         string `json:"privacyUrl"`
	ComputePrivacyURL  string `json:"computePrivacyUrl"`
	SubscriptionsURL   string `json:"subscriptionsUrl"`
	AppVersion         string `json:"appVersion"`
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, stderr)
	if err != nil {
		writeLine(stderr, "dev:", err)
		return 2
	}
	if _, err := os.Stat(opts.settings); err != nil {
		writeMissingSettings(stderr, opts.settings, err)
		return 2
	}
	if os.Getenv(feedbackVariable) == "" {
		if err := os.Setenv(feedbackVariable, devFeedback); err != nil {
			writeLine(stderr, "dev:", err)
			return 1
		}
	}
	hostname, err := os.Hostname()
	if err != nil {
		writeLine(stderr, "dev:", err)
		return 1
	}

	core := core.NewCore()
	core.SetKeyVault(newKeyFile(filepath.Join(opts.dir, "dev-keys.json")))
	core.SetDeviceName(hostname + " (dev)")
	core.SetSettingsFile(opts.settings)
	core.SetPageOrigin(opts.origin)
	port, err := core.Start(opts.dir)
	if err != nil {
		writeLine(stderr, "dev:", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		defer stop()
		if _, err := io.Copy(io.Discard, stdin); err != nil {
			writeLine(stderr, "dev: reading the input:", err)
		}
	}()

	line, err := json.Marshal(servingLine{
		Port: port, Token: core.Token(), Dir: opts.dir,
		SyncService: core.GetServiceName("sync"), AccountService: core.GetServiceName("account"), ComputeService: core.GetServiceName("compute"),
		ChatHistoryService: core.GetServiceName("chatHistory"),
		TermsURL:           core.GetLegalURL("terms"), PrivacyURL: core.GetLegalURL("privacy"), ComputePrivacyURL: core.GetLegalURL("computePrivacy"),
		SubscriptionsURL: core.GetSubscriptionsURL(), AppVersion: "dev",
	})
	if err == nil {
		_, err = fmt.Fprintf(stdout, "%s\n", line)
	}
	if err != nil {
		writeLine(stderr, "dev:", err)
		return closeCore(core, stderr, 1)
	}
	<-ctx.Done()
	return closeCore(core, stderr, 0)
}

func closeCore(core *core.Core, stderr io.Writer, code int) int {
	if err := core.Stop(); err != nil {
		writeLine(stderr, "dev:", err)
		return 1
	}
	return code
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet("dev", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var opts options
	flags.StringVar(&opts.dir, "dir", os.Getenv("NUMEN_DEV_DIR"), "the folder of the vault, the index and the keys (default <user cache>/numen/mobile-dev)")
	flags.StringVar(&opts.settings, "settings", os.Getenv("NUMEN_DEV_SETTINGS"), "the settings file of the phone (default <dir>/numen.json)")
	flags.StringVar(&opts.origin, "origin", defaultOrigin, "the origin of the page the core answers")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected arguments %q", flags.Args())
	}
	if opts.dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return options{}, err
		}
		opts.dir = filepath.Join(cache, "numen", "mobile-dev")
	}
	if opts.settings == "" {
		opts.settings = filepath.Join(opts.dir, "numen.json")
	}
	return opts, nil
}

func writeMissingSettings(stderr io.Writer, path string, err error) {
	if !errors.Is(err, fs.ErrNotExist) {
		writeLine(stderr, "dev:", err)
		return
	}
	var manifest struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(numensync.Manifest, &manifest); err != nil {
		writeLine(stderr, "dev:", err)
		return
	}
	example, err := json.Marshal(map[string]any{
		"v": 1,
		manifest.ID: map[string]any{
			"server":              "http://127.0.0.1:18700",
			"signInServer":        "http://127.0.0.1:18705",
			"epochRootKey":        "<NUMEN_SYNC_TEST_ROOT_KEY>",
			"syncIntervalSeconds": 1,
			"removalDelaySeconds": 1,
		},
	})
	if err != nil {
		writeLine(stderr, "dev:", err)
		return
	}
	writeLine(stderr, "dev: no settings file at "+path+"; write one for the local test server of tests/server, such as")
	writeLine(stderr, string(example))
}

func writeLine(to io.Writer, parts ...any) {
	if _, err := fmt.Fprintln(to, parts...); err != nil {
		return
	}
}
