package searchquery

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// DocumentKinds gives a document of a query its kind from the content type of its path and the types the readers
// of the plugins open. A query reads the types of the readers once, when it starts. A nil ReaderTypes is an
// installation with no reader.
type DocumentKinds struct {
	ContentTypes contenttypeport.ContentTypeTable
	ReaderTypes  contenttypeport.ReaderTypes
}

type queryKinds struct {
	contentTypes contenttypeport.ContentTypeTable
	readerTypes  []domain.ContentType
}

func (k DocumentKinds) startQuery() queryKinds {
	kinds := queryKinds{contentTypes: k.ContentTypes}
	if k.ReaderTypes != nil {
		kinds.readerTypes = k.ReaderTypes.ListReaderTypes()
	}
	return kinds
}

func (k queryKinds) getKind(sourceKind domain.SourceKind, path string) string {
	return searchquery.GetKind(sourceKind, k.contentTypes.GetContentType(path), k.readerTypes)
}
