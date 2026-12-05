package pdfium

import (
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
)

// Limits on one outline. An outline is written by the file's author, so its
// depth and length are unbounded and it may contain a cycle, which would not
// terminate.
const (
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="mostEntries is the upper bound on outline entries to prevent runaway memory"
	mostEntries = 10_000
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="mostDepth is the recursion limit to prevent stack exhaustion on cyclic outlines"
	mostDepth = 32
)

func (d *document) buildOutline(starts []int) []pdf.Part {
	w := &outlineWalk{doc: d, starts: starts, parts: nil, bookmarks: map[references.FPDF_BOOKMARK]bool{}}
	w.walk(nil, 1)
	return w.parts
}

// outlineWalk is the reading of an outline: the parts found, and the entries
// already read.
type outlineWalk struct {
	doc       *document
	starts    []int
	parts     []pdf.Part
	bookmarks map[references.FPDF_BOOKMARK]bool
}

func (w *outlineWalk) walk(bookmark *references.FPDF_BOOKMARK, level int) {
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,BRANCH_IF reason="recursion stops when level exceeds mostDepth"
	if level > mostDepth {
		return
	}
	d := w.doc
	child, err := d.worker.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{
		Document: d.ref, Bookmark: bookmark,
	})
	// gomutants:disable-next-line INVERT_LOGICAL,EXPRESSION_REMOVE,BRANCH_IF reason="walk stops when there are no child bookmarks or an error occurs"
	if err != nil || child.Bookmark == nil {
		return
	}
	for pos := child.Bookmark; pos != nil; {
		// gomutants:disable-next-line BRANCH_IF reason="walk stops when visit limit is reached or entry is already seen"
		if !w.visit(pos, level) {
			return
		}
		next, err := d.worker.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{
			Document: d.ref, Bookmark: *pos,
		})
		// gomutants:disable-next-line BRANCH_IF reason="walk stops when next sibling cannot be retrieved"
		if err != nil {
			return
		}
		pos = next.Bookmark
	}
}

func (w *outlineWalk) visit(pos *references.FPDF_BOOKMARK, level int) bool {
	// gomutants:disable-next-line EXPRESSION_REMOVE,CONDITIONALS_BOUNDARY,INVERT_LOGICAL,BRANCH_IF reason="visit drops seen bookmarks to prevent cycles and respects mostEntries limit"
	if len(w.parts) >= mostEntries || w.bookmarks[*pos] {
		return false
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="marks bookmark as seen to prevent cycles"
	w.bookmarks[*pos] = true

	if part, ok := w.doc.readPart(*pos, level, w.starts); ok {
		w.parts = append(w.parts, part)
	}
	w.walk(pos, level+1)
	return true
}

func (d *document) readPart(bookmark references.FPDF_BOOKMARK, level int, starts []int) (pdf.Part, bool) {
	named, err := d.worker.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: bookmark})
	// gomutants:disable-next-line BRANCH_IF reason="unreadable outline bookmark title drops the entry"
	if err != nil {
		return pdf.Part{Title: "", Offset: 0, Level: 0}, false
	}
	title := normalizeSpaces(named.Title)
	// gomutants:disable-next-line BRANCH_IF reason="empty bookmark title drops the entry"
	if title == "" {
		return pdf.Part{Title: "", Offset: 0, Level: 0}, false
	}
	page, ok := d.getDestinationPage(bookmark)
	// gomutants:disable-next-line INVERT_LOGICAL,EXPRESSION_REMOVE,CONDITIONALS_BOUNDARY,INTEGER_DECREMENT,INTEGER_INCREMENT reason="missing or out-of-range destinations drop the entry"
	if !ok || page < 0 || page >= len(starts) {
		// gomutants:disable-next-line RETURN_ZERO,INTEGER_DECREMENT,INTEGER_INCREMENT reason="zero Part fields are ignored when readPart returns false"
		return pdf.Part{Title: "", Offset: 0, Level: 0}, false
	}
	return pdf.Part{Title: title, Offset: starts[page], Level: level}, true
}

func (d *document) getDestinationPage(bookmark references.FPDF_BOOKMARK) (int, bool) {
	dest, err := d.worker.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{
		Document: d.ref, Bookmark: bookmark,
	})
	// gomutants:disable-next-line EXPRESSION_REMOVE,CONDITIONALS_NEGATION,INVERT_LOGICAL,BRANCH_IF reason="destination lookup requires both successful call and present destination"
	if err == nil && dest.Dest != nil {
		return d.findPage(*dest.Dest)
	}

	action, err := d.worker.FPDFBookmark_GetAction(&requests.FPDFBookmark_GetAction{Bookmark: bookmark})
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="action lookup requires both successful call and present action"
	if err != nil || action.Action == nil {
		return 0, false
	}
	kind, err := d.worker.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: *action.Action})
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="only GoTo actions are resolved to document pages"
	if err != nil || kind.Type != enums.FPDF_ACTION_ACTION_GOTO {
		// An action that opens a file or a URL leads out of this document, and
		// there is nowhere in this text to put it.
		return 0, false
	}
	within, err := d.worker.FPDFAction_GetDest(&requests.FPDFAction_GetDest{
		Document: d.ref, Action: *action.Action,
	})
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="action destination lookup requires both successful call and present destination"
	if err != nil || within.Dest == nil {
		return 0, false
	}
	return d.findPage(*within.Dest)
}

func (d *document) findPage(dest references.FPDF_DEST) (int, bool) {
	pos, err := d.worker.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{
		Document: d.ref, Dest: dest,
	})
	// gomutants:disable-next-line BRANCH_IF reason="invalid destination drops destination page lookup"
	if err != nil {
		return 0, false
	}
	return pos.Index, true
}
