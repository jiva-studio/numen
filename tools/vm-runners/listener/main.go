package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/actions/scaleset"
	"github.com/actions/scaleset/listener"
)

const guestOSWindows = "windows"

type options struct {
	url, name, labels, runnerGroup      string
	maxRunners                          int
	clientID, keyFile                   string
	installationID                      int64
	image, imagePrefix                  string
	guestOS, runnerDir, sshKey, sshUser string
	guestHome                           string
	networkPrefix                       string
	copyOnWrite                         bool
	bootWait, runnerTimeout             time.Duration
}

func parseOptions() options {
	var o options
	flag.StringVar(&o.url, "url", "", "organization URL, https://github.com/<organization>")
	flag.StringVar(&o.name, "name", "", "name of the runner scale set")
	flag.StringVar(&o.labels, "labels", "", "comma separated labels; the name when empty")
	flag.StringVar(&o.runnerGroup, "runner-group", "default", "runner group")
	flag.IntVar(&o.maxRunners, "max-runners", 1, "most runners at the same time")
	flag.StringVar(&o.clientID, "app-client-id", "", "client id of the GitHub App")
	flag.Int64Var(&o.installationID, "app-installation-id", 0, "installation id of the GitHub App")
	flag.StringVar(&o.keyFile, "app-private-key-file", "", "private key file of the GitHub App")
	flag.StringVar(&o.image, "image", "", "virtual machine to clone for every job")
	flag.StringVar(&o.imagePrefix, "image-prefix", "", "clone the last virtual machine whose name starts with this")
	flag.StringVar(&o.guestOS, "guest-os", "posix", "windows, macos or posix")
	flag.StringVar(&o.runnerDir, "runner-dir", "", "folder of the runner inside the guest")
	flag.StringVar(&o.guestHome, "guest-home", "", "home folder of the user inside a Windows guest")
	flag.StringVar(&o.networkPrefix, "network-prefix", "", "first three numbers of the guest network, to find a guest that does not report its address")
	flag.BoolVar(&o.copyOnWrite, "copy-on-write", false, "copy the image folder with APFS clones instead of a linked clone (macOS guests)")
	flag.StringVar(&o.sshKey, "ssh-key", "", "private key that opens the guest")
	flag.StringVar(&o.sshUser, "ssh-user", "admin", "user of the guest")
	flag.DurationVar(&o.bootWait, "boot-wait", 3*time.Minute, "time a guest has to accept a connection")
	flag.DurationVar(&o.runnerTimeout, "runner-timeout", 90*time.Minute, "longest time a runner may live")
	flag.Parse()
	return o
}

func (o options) validate() error {
	for name, value := range map[string]string{"url": o.url, "name": o.name, "app-client-id": o.clientID,
		"app-private-key-file": o.keyFile, "ssh-key": o.sshKey, "runner-dir": o.runnerDir} {
		if value == "" {
			return fmt.Errorf("-%s is required", name)
		}
	}
	if o.installationID == 0 {
		return fmt.Errorf("-app-installation-id is required")
	}
	if (o.image == "") == (o.imagePrefix == "") {
		return fmt.Errorf("give exactly one of -image and -image-prefix")
	}
	if o.guestOS != guestOSWindows && o.guestOS != "posix" && o.guestOS != "macos" {
		return fmt.Errorf("-guest-os is windows, macos or posix")
	}
	if o.guestOS == guestOSWindows && o.guestHome == "" {
		return fmt.Errorf("-guest-home is required for a Windows guest")
	}
	return nil
}

func main() {
	o := parseOptions()
	if err := o.validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := serve(o); err != nil {
		slog.Error("listener ended", logErrorKey, err)
		os.Exit(1)
	}
}

func serve(o options) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	key, err := os.ReadFile(o.keyFile)
	if err != nil {
		return fmt.Errorf("read the private key: %w", err)
	}
	client, err := scaleset.NewClientWithGitHubApp(scaleset.ClientWithGitHubAppConfig{
		GitHubConfigURL: o.url,
		GitHubAppAuth:   scaleset.GitHubAppAuth{ClientID: o.clientID, InstallationID: o.installationID, PrivateKey: string(key)},
	})
	if err != nil {
		return fmt.Errorf("create the client: %w", err)
	}
	set, labels, err := ensureScaleSet(ctx, client, o)
	if err != nil {
		return err
	}

	hostname, err := os.Hostname()
	if err != nil {
		return fmt.Errorf("read the host name: %w", err)
	}
	session, err := openSession(ctx, client, set.ID, hostname, logger)
	if err != nil {
		return fmt.Errorf("open the session: %w", err)
	}
	defer func() {
		if err := session.Close(context.WithoutCancel(ctx)); err != nil {
			logger.Error("close the session", logErrorKey, err)
		}
	}()

	jobs, stopJobs := context.WithCancel(context.Background())
	scaler := &Scaler{
		Client: client, ScaleSetID: set.ID, MaxRunners: o.maxRunners,
		Image: o.image, ImagePrefix: o.imagePrefix,
		Backend:       Parallels{SSHKey: o.sshKey, SSHUser: o.sshUser, BootWait: o.bootWait, NetworkPrefix: o.networkPrefix, CopyOnWrite: o.copyOnWrite, Clones: &sync.Mutex{}},
		Guest:         buildGuest(o),
		RunnerTimeout: o.runnerTimeout,
		Logger:        logger,
		NamePrefix:    "numen-job-" + o.name + "--",
		JobContext:    func() context.Context { return jobs },
		StopJobs:      stopJobs,
		active:        map[string]Instance{},
	}
	if err := scaler.Backend.DestroyLeftovers(ctx, scaler.NamePrefix); err != nil {
		return fmt.Errorf("remove the leftovers of an earlier run: %w", err)
	}
	defer scaler.Shutdown()

	l, err := listener.New(session, listener.Config{ScaleSetID: set.ID, MaxRunners: o.maxRunners, Logger: logger})
	if err != nil {
		return fmt.Errorf("create the listener: %w", err)
	}
	logger.Info("listening", "scaleSet", o.name, "id", set.ID, "labels", labels)
	if err := l.Run(ctx, scaler); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

func ensureScaleSet(ctx context.Context, client *scaleset.Client, o options) (*scaleset.RunnerScaleSet, string, error) {
	group, err := client.GetRunnerGroupByName(ctx, o.runnerGroup)
	if err != nil {
		return nil, "", fmt.Errorf("find the runner group: %w", err)
	}
	labels := o.labels
	if labels == "" {
		labels = o.name
	}
	var scaleSetLabels []scaleset.Label
	for label := range strings.SplitSeq(labels, ",") {
		scaleSetLabels = append(scaleSetLabels, scaleset.Label{Type: "System", Name: strings.TrimSpace(label)})
	}
	set, err := client.GetRunnerScaleSet(ctx, group.ID, o.name)
	if err != nil {
		return nil, "", fmt.Errorf("look up the scale set: %w", err)
	}
	if set == nil {
		set, err = client.CreateRunnerScaleSet(ctx, &scaleset.RunnerScaleSet{
			Name:          o.name,
			RunnerGroupID: group.ID,
			Labels:        scaleSetLabels,
			RunnerSetting: scaleset.RunnerSetting{DisableUpdate: true},
		})
		if err != nil {
			return nil, "", fmt.Errorf("create the scale set: %w", err)
		}
	}
	return set, labels, nil
}

func buildGuest(o options) Guest {
	if o.guestOS == guestOSWindows {
		return WindowsGuest{RunnerDir: o.runnerDir, Home: o.guestHome, User: o.sshUser}
	}
	return PosixGuest{RunnerDir: o.runnerDir, InSession: o.guestOS == "macos"}
}

func openSession(ctx context.Context, client *scaleset.Client, scaleSetID int, owner string, logger *slog.Logger) (*scaleset.MessageSessionClient, error) {
	waiting, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for {
		session, err := client.MessageSessionClient(ctx, scaleSetID, owner)
		if err == nil {
			return session, nil
		}
		if waiting.Err() != nil {
			return nil, err
		}
		logger.Warn("the session is not free, trying again", logErrorKey, err)
		select {
		case <-waiting.Done():
		case <-time.After(15 * time.Second):
		}
	}
}
