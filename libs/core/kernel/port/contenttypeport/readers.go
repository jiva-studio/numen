package contenttypeport

import "github.com/jiva-studio/numen/libs/shared/note/domain"

// ReaderTypes gives the content types the readers of the enabled plugins declare.
type ReaderTypes interface {
	// ListReaderTypes lists each content type a reader of an enabled plugin declares, masks included.
	ListReaderTypes() []domain.ContentType
}
