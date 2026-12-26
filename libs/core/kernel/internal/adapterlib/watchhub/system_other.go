//go:build !linux

package watchhub

import "github.com/rjeczalik/notify"

// notifySystem places watches through notify.
type notifySystem struct{}

func (notifySystem) Watch(path string, c chan<- notify.EventInfo, events ...notify.Event) error {
	return notify.Watch(path, c, events...)
}

func (notifySystem) Stop(c chan<- notify.EventInfo) { notify.Stop(c) }

func newSystem() (system, bool) { return notifySystem{}, false }
