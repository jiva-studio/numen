// Package watchhub shares the operating system's folder watches between everything in the process
// that follows a folder.
//
// Watches never nest: a folder requested inside a folder already watched
// recursively is served by that watch, and a folder requested over existing
// watches replaces them. notify's recursive tree, which FSEvents uses, removes
// the outer watch when a watch nested inside it stops. Place on Linux is the one nested
// watch: it is an osWatch inside the recursive watch it lies in and is stopped with it.
//
// A follower receives the events that happened after it joined. FSEvents numbers its events, and notify
// delivers each in a goroutine of its own, so they reach the hub out of order: an event numbered at or
// below the last one the watch forwarded before a follower joined is not sent to that follower.
package watchhub

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/rjeczalik/notify"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// handover is how many events an osWatch holds before they are handed to the followers.
const handover = 1024

// follower is one caller following a folder.
type follower struct {
	dir            string
	isRecursive    bool
	c              chan<- notify.EventInfo
	lost           chan<- struct{}
	watch          *osWatch
	joinedAtNumber uint64
}

func (f *follower) signalLost() {
	select {
	case f.lost <- struct{}{}:
	default:
	}
}

func (f *follower) send(event notify.EventInfo) {
	select {
	case f.c <- event:
	default:
		f.signalLost()
	}
}

func (f *follower) isFollowing(path string) bool {
	if f.isRecursive {
		return pathscope.IsWithin(f.dir, path)
	}
	return path == f.dir || filepath.Dir(path) == f.dir
}

// osWatch is one watch of the operating system and the followers it serves.
type osWatch struct {
	dir         string
	isRecursive bool
	raw         chan notify.EventInfo
	quit        chan struct{}
	forwarded   chan struct{}

	mu           sync.Mutex
	followers    map[*follower]struct{}
	latestNumber uint64

	inner chan notify.EventInfo
}

func (p *osWatch) isCovering(dir string, isRecursive bool) bool {
	if p.isRecursive {
		return pathscope.IsWithin(p.dir, dir)
	}
	return dir == p.dir && !isRecursive
}

func (p *osWatch) forward(raw <-chan notify.EventInfo, quit <-chan struct{}, forwarded chan<- struct{}) {
	defer close(forwarded)
	for {
		select {
		case <-quit:
			return
		case event := <-raw:
			p.send(event)
		}
	}
}

func (p *osWatch) send(event notify.EventInfo) {
	number, isNumbered := getEventNumber(event)
	p.mu.Lock()
	defer p.mu.Unlock()
	for one := range p.followers {
		if one.isFollowing(event.Path()) && (!isNumbered || number > one.joinedAtNumber) {
			one.send(event)
		}
	}
	if isNumbered {
		p.latestNumber = max(p.latestNumber, number)
	}
}

// system is the operating system's watches, as notify places them.
type system interface {
	Watch(path string, c chan<- notify.EventInfo, events ...notify.Event) error
	Stop(c chan<- notify.EventInfo)
}

// notifySystem places watches through notify.
type notifySystem struct{}

func (notifySystem) Watch(path string, c chan<- notify.EventInfo, events ...notify.Event) error {
	return notify.Watch(path, c, events...)
}

func (notifySystem) Stop(c chan<- notify.EventInfo) { notify.Stop(c) }

// Hub places the watches of one container. notify keeps one watcher per process, so the hub that
// merges overlapping watches is one per container, and a container is one per process.
type Hub struct {
	system system

	mu     sync.Mutex
	placed map[*osWatch]struct{}
}

func newHub(watches system) *Hub {
	return &Hub{system: watches, placed: make(map[*osWatch]struct{})}
}

// ErrNoHub is returned by a watch asked of no hub.
var ErrNoHub = errors.New("a watch was asked of no hub")

// NewHub returns a hub placing its watches through notify.
func NewHub() *Hub { return newHub(notifySystem{}) }

// Watch reports to c each event at dir and the entries in it, or anywhere under it when recursive,
// until stop is called. dir names an existing folder. An event that finds c full is dropped.
func (h *Hub) Watch(dir string, isRecursive bool, c chan<- notify.EventInfo) (stop func(), err error) {
	return h.WatchReportingLoss(dir, isRecursive, c, nil)
}

// WatchReportingLoss is Watch that also sends to lost, without waiting, each time an event is dropped
// because c was full, so the follower can read the folder again.
func (h *Hub) WatchReportingLoss(
	dir string, isRecursive bool, c chan<- notify.EventInfo, lost chan<- struct{},
) (stop func(), err error) {
	if h == nil {
		return nil, ErrNoHub
	}
	canonical, err := getCanonicalPath(dir)
	if err != nil {
		return nil, err
	}
	one := &follower{dir: canonical, isRecursive: isRecursive, c: c, lost: lost}

	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.placed {
		if p.isCovering(canonical, isRecursive) {
			p.add(one)
			return h.newStop(one), nil
		}
	}
	if err := h.place(canonical, isRecursive, one); err != nil {
		return nil, err
	}
	return h.newStop(one), nil
}

func (h *Hub) place(dir string, isRecursive bool, one *follower) error {
	dir, isRecursive, inner := h.getInnerWatches(dir, isRecursive)

	// The watches inner over stop before the new one is placed: notify takes the new watch away
	// when one nested inside it stops.
	for _, p := range inner {
		h.removePlacement(p)
	}
	next := &osWatch{dir: dir, isRecursive: isRecursive, followers: make(map[*follower]struct{})}
	if err := h.start(next); err != nil {
		for _, p := range inner {
			err = errors.Join(err, h.start(p))
		}
		return err
	}
	for _, p := range inner {
		for moved := range p.followers {
			next.add(moved)
		}
	}
	next.add(one)
	return nil
}

func (h *Hub) getInnerWatches(dir string, isRecursive bool) (string, bool, []*osWatch) {
	for p := range h.placed {
		if pathscope.IsWithin(p.dir, dir) {
			dir, isRecursive = p.dir, true
		}
	}
	var inner []*osWatch
	for p := range h.placed {
		if !pathscope.IsWithin(dir, p.dir) {
			continue
		}
		inner = append(inner, p)
		if p.dir != dir || p.isRecursive {
			isRecursive = true
		}
	}
	return dir, isRecursive, inner
}

func (h *Hub) start(p *osWatch) error {
	target := p.dir
	if p.isRecursive {
		target = filepath.Join(p.dir, "...")
	}
	p.raw = make(chan notify.EventInfo, handover)
	p.quit = make(chan struct{})
	p.forwarded = make(chan struct{})
	if err := h.system.Watch(target, p.raw, notify.All); err != nil {
		return fmt.Errorf("watch %s: %w", p.dir, err)
	}
	h.placed[p] = struct{}{}
	go p.forward(p.raw, p.quit, p.forwarded)
	return nil
}

func (h *Hub) removePlacement(p *osWatch) {
	h.system.Stop(p.raw)
	if p.inner != nil {
		h.system.Stop(p.inner)
		p.inner = nil
	}
	close(p.quit)
	// A follower moves to the watch placed next; it is changed only after this watch has stopped reading it.
	<-p.forwarded
	delete(h.placed, p)
}

func (h *Hub) newStop(one *follower) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			p := one.watch
			p.mu.Lock()
			delete(p.followers, one)
			isEmpty := len(p.followers) == 0
			p.mu.Unlock()
			if isEmpty {
				h.removePlacement(p)
			}
		})
	}
}

func (p *osWatch) add(one *follower) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one.watch = p
	one.joinedAtNumber = max(one.joinedAtNumber, p.latestNumber)
	p.followers[one] = struct{}{}
}

func getCanonicalPath(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("watch %s: %w", dir, err)
	}
	return resolved, nil
}

// Place returns once the operating system reports what happens in dir, a folder inside a tree
// followed recursively. On Linux notify places the watch on a folder created in the tree in a
// goroutine of its own after it has delivered the event naming the folder, so a file written
// before that goes unreported; the watch placed here is in force when Place returns. FSEvents and
// ReadDirectoryChangesW watch the whole tree and need nothing.
func (h *Hub) Place(dir string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	if h == nil {
		return ErrNoHub
	}
	canonical, err := getCanonicalPath(dir)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.placed {
		if !p.isRecursive || !pathscope.IsWithin(p.dir, canonical) {
			continue
		}
		if p.inner == nil {
			p.inner = make(chan notify.EventInfo, handover)
			go drain(p.inner, p.quit)
		}
		if err := h.system.Watch(canonical, p.inner, notify.All); err != nil {
			return fmt.Errorf("watch %s: %w", dir, err)
		}
		return nil
	}
	return nil
}

func drain(c <-chan notify.EventInfo, quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case <-c:
		}
	}
}
