package watchhub

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/rjeczalik/notify"
	"golang.org/x/sys/unix"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/errsink"
	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

const inotifyMask = unix.IN_CREATE | unix.IN_MOVED_TO | unix.IN_DELETE | unix.IN_DELETE_SELF |
	unix.IN_MODIFY | unix.IN_MOVED_FROM | unix.IN_MOVE_SELF

// inotifySystem watches one folder a call through an inotify instance of its own. notify is not used:
// it drops the error of a folder it could not watch and cannot take away the watch of one folder.
type inotifySystem struct {
	mu       sync.Mutex
	instance *inotify
	stopped  map[chan<- notify.EventInfo]chan struct{}
	// errs takes the refusals of the system to take a watch or an instance back, met outside a call.
	errs errsink.Sink
}

// inotify is one instance of the system and the watches placed in it.
type inotify struct {
	file    *os.File
	fd      int
	watches map[uint32]*folderWatch
}

type folderWatch struct {
	path     string
	channels map[chan<- notify.EventInfo]struct{}
}

type folderEvent struct {
	kind notify.Event
	path string
}

func (e folderEvent) Event() notify.Event { return e.kind }
func (e folderEvent) Path() string        { return e.path }
func (e folderEvent) Sys() any            { return nil }

type delivery struct {
	c       chan<- notify.EventInfo
	stopped <-chan struct{}
	event   notify.EventInfo
}

// newSystem returns the watches of the operating system, and whether a tree needs one on each folder.
func newSystem() (system, bool) {
	return &inotifySystem{stopped: make(map[chan<- notify.EventInfo]chan struct{})}, true
}

// Watch reports to c what happens in the folder at path and its entries. Every event is reported
// whatever events names.
func (s *inotifySystem) Watch(path string, c chan<- notify.EventInfo, _ ...notify.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.instance == nil {
		fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
		if err != nil {
			return err
		}
		s.instance = &inotify{file: os.NewFile(uintptr(fd), "inotify"), fd: fd, watches: make(map[uint32]*folderWatch)}
		go s.read(s.instance)
	}
	wd, err := unix.InotifyAddWatch(s.instance.fd, path, inotifyMask)
	if err != nil {
		s.closeUnused()
		return err
	}
	key := uint32(wd & math.MaxInt32)
	watch := s.instance.watches[key]
	if watch == nil {
		watch = &folderWatch{channels: make(map[chan<- notify.EventInfo]struct{})}
		s.instance.watches[key] = watch
	}
	watch.path = path
	watch.channels[c] = struct{}{}
	if s.stopped[c] == nil {
		s.stopped[c] = make(chan struct{})
	}
	return nil
}

// Stop takes away every watch of c.
func (s *inotifySystem) Stop(c chan<- notify.EventInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if stopped := s.stopped[c]; stopped != nil {
		close(stopped)
		delete(s.stopped, c)
	}
	if s.instance == nil {
		return
	}
	for wd, watch := range s.instance.watches {
		delete(watch.channels, c)
		if len(watch.channels) == 0 {
			s.remove(s.instance, wd)
		}
	}
	s.closeUnused()
}

// closeUnused gives the instance back to the system when nothing is watched.
func (s *inotifySystem) closeUnused() {
	if len(s.instance.watches) == 0 {
		if err := s.instance.file.Close(); err != nil {
			s.errs.Report(err)
		}
		s.instance = nil
	}
}

// remove takes a watch away. The system has already taken away the watch of a folder that has gone,
// and answers EINVAL for it.
func (s *inotifySystem) remove(instance *inotify, wd uint32) {
	if _, err := unix.InotifyRmWatch(instance.fd, wd); err != nil && !errors.Is(err, unix.EINVAL) {
		s.errs.Report(err)
	}
	delete(instance.watches, wd)
}

// read delivers the events of one instance until it is closed.
func (s *inotifySystem) read(instance *inotify) {
	buffer := make([]byte, 64*(unix.SizeofInotifyEvent+unix.NAME_MAX+1))
	for {
		n, err := instance.file.Read(buffer)
		if err != nil {
			return
		}
		for at := 0; at+unix.SizeofInotifyEvent <= n; {
			wd := binary.NativeEndian.Uint32(buffer[at:])
			mask := binary.NativeEndian.Uint32(buffer[at+4:])
			length := int(binary.NativeEndian.Uint32(buffer[at+12:]))
			at += unix.SizeofInotifyEvent
			name := string(bytes.TrimRight(buffer[at:at+length], "\x00"))
			at += length
			for _, one := range s.getDeliveries(instance, wd, mask, name) {
				select {
				case one.c <- one.event:
				case <-one.stopped:
				}
			}
		}
	}
}

func (s *inotifySystem) getDeliveries(instance *inotify, wd uint32, mask uint32, name string) []delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.instance != instance {
		return nil
	}
	if mask&unix.IN_Q_OVERFLOW != 0 {
		var all []delivery
		for c, stopped := range s.stopped {
			all = append(all, delivery{c: c, stopped: stopped, event: overflow{}})
		}
		return all
	}
	watch := instance.watches[wd]
	if watch == nil {
		return nil
	}
	if mask&unix.IN_IGNORED != 0 {
		delete(instance.watches, wd)
		s.closeUnused()
		return nil
	}
	kind, isReported := getEventKind(mask)
	if !isReported {
		return nil
	}
	event := folderEvent{kind: kind, path: filepath.Join(watch.path, name)}
	out := make([]delivery, 0, len(watch.channels))
	for c := range watch.channels {
		out = append(out, delivery{c: c, stopped: s.stopped[c], event: event})
	}
	// A watch follows its folder wherever it is moved, under the path it was placed on. The folders
	// that left are watched again from the event of the place they arrive in.
	if mask&unix.IN_MOVED_FROM != 0 && mask&unix.IN_ISDIR != 0 {
		for other, moved := range instance.watches {
			if pathscope.IsWithin(event.path, moved.path) {
				s.remove(instance, other)
			}
		}
		s.closeUnused()
	}
	return out
}

func getEventKind(mask uint32) (notify.Event, bool) {
	switch {
	case mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0:
		return notify.Create, true
	case mask&(unix.IN_DELETE|unix.IN_DELETE_SELF) != 0:
		return notify.Remove, true
	case mask&unix.IN_MODIFY != 0:
		return notify.Write, true
	case mask&(unix.IN_MOVED_FROM|unix.IN_MOVE_SELF) != 0:
		return notify.Rename, true
	}
	return 0, false
}
