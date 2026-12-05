// Package linkrecord is the record kept beside the text of a link: what fetched the text and what
// kind it is.
package linkrecord

import "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

// Record is what fetched the text of a link.
type Record struct {
	Address    string
	Title      string
	Producer   string
	Downloader string
	Kind       domain.TextKind
}
