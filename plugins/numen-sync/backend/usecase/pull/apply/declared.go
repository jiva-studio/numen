package apply

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// PageApplier applies the revisions of one page in order.
type PageApplier interface {
	ApplyPage(ctx context.Context, page []*note.StoredRevision) error
}

// DeclaredFirst applies the pages of one pull with the declared files of a page ahead of its notes.
type DeclaredFirst struct {
	pages    PageApplier
	verifier Verifier
	records  *transfer.Table
	declared transfer.MaskSet
	// applied holds the revisions applied ahead of their page, by their position.
	applied map[uint64]bool
}

// DeclaredParts are what tells the declared files of a page, and the masks the vault syncs.
type DeclaredParts struct {
	Verifier Verifier
	Records  *transfer.Table
	Declared transfer.MaskSet
}

// NewDeclaredFirst returns the applier over pages.
func NewDeclaredFirst(pages PageApplier, parts DeclaredParts) *DeclaredFirst {
	return &DeclaredFirst{pages: pages, verifier: parts.Verifier, records: parts.Records, declared: parts.Declared, applied: map[uint64]bool{}}
}

// HasDeclared reports whether the vault syncs a declared file at all.
func (a *DeclaredFirst) HasDeclared() bool { return len(a.declared) > 0 }

// ApplyDeclared applies the declared files of the page. ApplyPage passes over them after.
func (a *DeclaredFirst) ApplyDeclared(ctx context.Context, page []*note.StoredRevision) error {
	declared, _ := a.splitPage(page)
	if err := a.pages.ApplyPage(ctx, declared); err != nil {
		return err
	}
	for _, stored := range declared {
		a.applied[stored.Seq] = true
	}
	return nil
}

// ApplyPage applies the declared files of the page and then its notes, each in the order of the page.
func (a *DeclaredFirst) ApplyPage(ctx context.Context, page []*note.StoredRevision) error {
	declared, others := a.splitPage(page)
	return a.pages.ApplyPage(ctx, append(declared, others...))
}

func (a *DeclaredFirst) splitPage(page []*note.StoredRevision) (declared, others []*note.StoredRevision) {
	for _, stored := range page {
		switch {
		case stored != nil && a.applied[stored.Seq]:
		case a.isDeclaredFile(stored):
			declared = append(declared, stored)
		default:
			others = append(others, stored)
		}
	}
	return declared, others
}

func (a *DeclaredFirst) isDeclaredFile(stored *note.StoredRevision) bool {
	if stored == nil || stored.Revision == nil {
		return false
	}
	if stored.Revision.IsDeleted {
		record, isKnown := a.records.Get(stored.Revision.FileID)
		return isKnown && transfer.IsInternal(record.Path)
	}
	meta, err := a.verifier.Check(stored)
	return err == nil && transfer.IsInternal(meta.Path)
}
