// Package epub turns the bytes of an EPUB file into the text a book carries and
// the places it names. It is pure: no filesystem, no clock, no database. The
// same bytes give the same text at the same offsets, which is what lets a chunk
// keep an offset and not the text.
//
// A book is read in the order it declares: the container names a package
// document, the package's spine names its documents, and their text is
// concatenated into one stream as far as the bounds a book is read within reach.
// Everything a book names — a navigation entry, a
// heading, a printed page — is an offset into that stream.
//
// # One document is read a second time as the elements it is drawn from, carrying
//
// A book that is empty is still read. An error here means the file is not a
// book at all.
package epub

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/archive"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/container"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/navigation"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/opf"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/text"
)

// A Book is one EPUB file, read.
type Book struct {
	Title string

	Text string

	Documents []Document

	Parts []Part

	Pages []Page

	Tier Structure

	Layout Layout

	Direction Direction

	files      map[string]*zip.File
	documents  map[string]Document
	mediaTypes map[string]string

	spineStep int
	itemSteps []int

	pageBytes int
}

// A Structure is the tier that supplied the book's parts. Each tier is tried
// only when the one before it yields nothing.
type Structure string

const (
	// FromNavigation means the book's own navigation document named its places.
	FromNavigation Structure = "navigation"
	// FromHeadings means the markup carried headings.
	FromHeadings Structure = "headings"
	// FromNothing means the book names no parts. This is an ordinary result.
	FromNothing Structure = "none"
)

// The four ways a file can fail to be a book, and the one way a document of a
// book can fail to be requested.
var (
	ErrNotArchive  = errors.New("epub: not a zip archive")
	ErrNoContainer = container.ErrNoContainer
	ErrNoPackage   = opf.ErrNoPackage
	// ErrEncrypted: a document of the spine is ciphertext, and what would be
	// read out of it is not the book.
	ErrEncrypted = errors.New("epub: a spine document is encrypted")
	// ErrNoDocument: the book was not read from a document of this name.
	ErrNoDocument = errors.New("epub: no such spine document")
	// ErrNoEntry: the archive holds nothing readable under this name.
	ErrNoEntry = errors.New("epub: no such entry")
)

// Read extracts one book from the bytes of an EPUB file.
func Read(raw []byte) (*Book, error) {
	files, pkg, err := openPackage(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}

	extractor := text.NewExtractor()
	book := &Book{
		Title:      pkg.Title,
		Text:       "",
		Documents:  nil,
		Parts:      nil,
		Pages:      nil,
		Tier:       "",
		Layout:     pkg.Layout,
		Direction:  pkg.Direction,
		files:      files,
		documents:  map[string]Document{},
		mediaTypes: map[string]string{},
		spineStep:  pkg.SpineStep,
		itemSteps:  nil,
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="pageBytes is computed and overwritten after extracting text"
		pageBytes: 0,
	}
	remaining := int64(archive.MostPerBook)
	for _, item := range pkg.Spine {
		book.itemSteps = append(book.itemSteps, item.Step)
	}
	for spine, item := range pkg.Spine {
		if remaining <= 0 {
			// gomutants:disable-next-line INVERT_LOOP_CTRL reason="left never grows, so every later document also ends the iteration"
			break
		}
		raw, ok := archive.ReadBounded(files[item.Path], min(int64(archive.MostPerDocument), remaining))
		if !ok {
			// A manifest may name a file the archive does not hold, and one it
			// holds may be larger than a chapter can be.
			continue
		}
		remaining -= int64(len(raw))
		doc := extractor.ReadDocument(item.Path, raw)
		doc.IsLinear, doc.Layout, doc.Spine = item.IsLinear, item.Layout, spine
		book.Documents = append(book.Documents, doc)
		if _, twice := book.documents[doc.Path]; !twice {
			// A spine may read one document twice, and the first standing is the
			// one a name is answered with.
			book.documents[doc.Path] = doc
			book.mediaTypes[doc.Path] = item.MediaType
		}
	}
	book.Text = string(extractor.GetText())
	book.pageBytes = computePageBytes(book.Text)

	named := navigation.ReadParts(files, pkg, extractor)
	switch {
	case len(named) >= navigation.MinimumParts:
		book.Parts, book.Tier = named, FromNavigation
	case len(extractor.GetHeadings()) >= navigation.MinimumParts:
		book.Parts, book.Tier = extractor.GetHeadings(), FromHeadings
	default:
		book.Tier = FromNothing
	}
	sort.SliceStable(book.Parts, func(i, j int) bool {
		return book.Parts[i].Offset < book.Parts[j].Offset
	})

	book.Pages = extractor.GetPages(navigation.ReadPageEntries(files, pkg))
	sort.SliceStable(book.Pages, func(i, j int) bool {
		return book.Pages[i].Offset < book.Pages[j].Offset
	})
	return book, nil
}

// ReadEntry is the bytes of one entry of the archive, which is how a picture a book
// carries is drawn. An entry larger than a document is read at is not there.
//
// What the entry holds is the file's own bytes, and what the manifest calls it
// is not among them.
func (b *Book) ReadEntry(name string) ([]byte, error) {
	return readEntry(b.files, name)
}

func openPackage(r io.ReaderAt, size int64) (map[string]*zip.File, opf.Package, error) {
	reader, err := zip.NewReader(r, size)
	if err != nil {
		return nil, opf.Package{}, fmt.Errorf("%w: %w", ErrNotArchive, err)
	}
	files := archive.CreateIndex(reader)

	opfPath, err := container.ReadPackagePath(files)
	if err != nil {
		return nil, opf.Package{}, err
	}
	pkg, err := opf.Read(files, opfPath)
	if err != nil {
		return nil, opf.Package{}, err
	}
	locked := container.ReadEncryptedPaths(files)
	for _, item := range pkg.Spine {
		if locked[item.Path] {
			return nil, opf.Package{}, fmt.Errorf("%w: %s", ErrEncrypted, item.Path)
		}
	}
	return files, pkg, nil
}

func readEntry(files map[string]*zip.File, name string) ([]byte, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: the archive is not named", ErrNoEntry)
	}
	raw, ok := archive.ReadBounded(files[path.Clean(name)], archive.MostPerDocument)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoEntry, name)
	}
	return raw, nil
}

// An Archive is the index of the entries of one EPUB file, read through a reader that
// stays open. Only the requested entry is read, and any number of goroutines may
// request entries at once while the reader serves concurrent reads.
type Archive struct {
	files      map[string]*zip.File
	mediaTypes map[string]string
}

// OpenArchive indexes the EPUB behind r, of size bytes, and rejects what
// Read rejects.
func OpenArchive(r io.ReaderAt, size int64) (*Archive, error) {
	files, pkg, err := openPackage(r, size)
	if err != nil {
		return nil, err
	}
	return &Archive{files: files, mediaTypes: pkg.MediaTypes}, nil
}

// ReadEntry is the bytes of one entry of the archive, as Book.ReadEntry answers them.
func (a *Archive) ReadEntry(name string) ([]byte, error) {
	return readEntry(a.files, name)
}

// GetMediaType returns what the manifest calls the entry, or "" where the manifest does not name it.
func (a *Archive) GetMediaType(name string) string {
	return a.mediaTypes[path.Clean(name)]
}

// A Location is where an offset in the text falls.
type Location struct {
	Document   string
	Part       string
	PartOffset int
	Page       string
}

// Locate answers where one offset in the book's text is.
func (b *Book) Locate(offset int) Location {
	var loc Location
	if i := findPrecedingIndex(len(b.Documents), offset, func(i int) int { return b.Documents[i].Offset }); i >= 0 {
		loc.Document = b.Documents[i].Path
	}
	if i := findPrecedingIndex(len(b.Parts), offset, func(i int) int { return b.Parts[i].Offset }); i >= 0 {
		loc.Part, loc.PartOffset = b.Parts[i].Title, b.Parts[i].Offset
	}
	if i := findPrecedingIndex(len(b.Pages), offset, func(i int) int { return b.Pages[i].Offset }); i >= 0 {
		loc.Page = b.Pages[i].Label
	}
	return loc
}

func findPrecedingIndex(n, offset int, offsetOf func(int) int) int {
	return sort.Search(n, func(i int) bool { return offsetOf(i) > offset }) - 1
}
