//go:build !darwin || kqueue || !cgo

package watchhub

import "github.com/rjeczalik/notify"

func getEventNumber(notify.EventInfo) (uint64, bool) { return 0, false }
