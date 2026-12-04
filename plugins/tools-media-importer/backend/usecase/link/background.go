package link

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Background runs the work on links that goes on after the call that starts it, shows it in the host's
// list of tasks and reports what fails. The use cases of one host share one.
type Background struct {
	closing   chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup
	queue     host.Queue
	report    func(what string, err error)
}

// NewBackground returns the background work of the host.
func NewBackground(h Host) *Background {
	return &Background{closing: make(chan struct{}), closeOnce: sync.Once{}, wg: sync.WaitGroup{}, queue: h.Queue, report: h.Report}
}

// Close stops every run in the background and waits for them.
func (b *Background) Close() {
	b.closeOnce.Do(func() { close(b.closing) })
	b.wg.Wait()
}

func (b *Background) withClosing(ctx context.Context) (context.Context, context.CancelFunc) {
	runCtx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-b.closing:
			cancel()
		case <-runCtx.Done():
		}
	}()
	return runCtx, cancel
}

// start runs run in the background with the values of ctx; Close cancels it and waits for it.
func (b *Background) start(ctx context.Context, run func(ctx context.Context)) {
	b.wg.Go(func() {
		runCtx, cancel := b.withClosing(context.WithoutCancel(ctx))
		defer cancel()
		run(runCtx)
	})
}

// takeTurn waits for the turn of a download started by the person in the host's queue.
func (b *Background) takeTurn(ctx context.Context) (host.Turn, error) {
	return b.queue.EnqueueWork(ctx, host.Work{IsUserStarted: true, NotifyWaiting: nil})
}

func (b *Background) reportBackgroundError(ctx context.Context, work string, link Link, err error) {
	if err == nil || ctx.Err() != nil || errors.Is(err, ErrBeingFetched) {
		return
	}
	b.reportError(work+" "+link.Path, err)
}

func (b *Background) reportError(what string, err error) {
	if b.report != nil && err != nil {
		b.report(what, err)
	}
}

func (b *Background) reportTask(ctx context.Context, task host.Task) {
	// gomutants:disable-next-line CONDITIONALS_NEGATION,BRANCH_IF reason="stderr diagnostic log on queue failure has no observable effect"
	if err := b.queue.ReportTask(ctx, task); err != nil {
		b.reportError("show the task "+task.ID, err)
	}
}

func (b *Background) endTask(ctx context.Context, task host.Task, err error) {
	ctx = context.WithoutCancel(ctx)
	if err == nil || errors.Is(err, context.Canceled) {
		// gomutants:disable-next-line CONDITIONALS_NEGATION,BRANCH_IF reason="stderr diagnostic log on queue failure has no observable effect"
		if finishErr := b.queue.FinishTask(ctx, task.ID); finishErr != nil {
			b.reportError("finish the task "+task.ID, finishErr)
		}
		return
	}
	task.FailureReason = err.Error()
	b.reportTask(ctx, task)
}

// claims is the links one kind of work runs on, by the vault and the address of each: one run at a time
// per address of a vault.
type claims struct {
	mu      sync.Mutex
	running map[string]chan struct{}
}

func newClaims() *claims {
	return &claims{mu: sync.Mutex{}, running: map[string]chan struct{}{}}
}

func (c *claims) claim(link Link) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	name := getClaimName(link)
	if _, isRunning := c.running[name]; isRunning {
		return false
	}
	c.running[name] = make(chan struct{})
	return true
}

func (c *claims) waitClaim(ctx context.Context, link Link) error {
	name := getClaimName(link)
	for {
		c.mu.Lock()
		released, isRunning := c.running[name]
		if !isRunning {
			c.running[name] = make(chan struct{})
			c.mu.Unlock()
			return nil
		}
		c.mu.Unlock()
		select {
		case <-released:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (c *claims) release(link Link) {
	c.mu.Lock()
	defer c.mu.Unlock()
	name := getClaimName(link)
	if released, isRunning := c.running[name]; isRunning {
		close(released)
		delete(c.running, name)
	}
}

func getClaimName(link Link) string {
	return string(link.Vault) + "\x00" + link.Key
}

// taskTitles are the names of each type of work on a link in the task list.
const (
	fetchingText = "Fetching the text of a link"
	copyingVideo = "Copying a video"
)

func getTaskID(work string, vault domain.VaultID, path string) string {
	return work + ":" + string(vault) + ":" + path
}

// GetCopyTaskID returns the id of the copy of the video of a link note of a vault in the list of tasks.
func GetCopyTaskID(vault domain.VaultID, path string) string { return getTaskID("copy", vault, path) }
