// Package usage is the used part of the monthly allowance of an account.
package usage

import "time"

// Usage is the used part of the monthly allowance in whole percent, 0 to 100, and the time the allowance resets.
type Usage struct {
	Percent  int
	ResetsAt time.Time
}
