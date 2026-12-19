//go:build darwin && !kqueue && cgo

package watchhub

import "github.com/rjeczalik/notify"

func getEventNumber(event notify.EventInfo) (uint64, bool) {
	fse, is := event.Sys().(*notify.FSEvent)
	if !is {
		return 0, false
	}
	return fse.ID, true
}
