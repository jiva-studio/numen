package epub_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
)

// The fixture is a book with everything wrong with it that a real book has: a
// document with three opening body tags, a manifest naming a file the archive
// does not hold, a spine naming an item nothing declares, and a navigation
// control file whose one entry is the cover.
const (
	coverDoc  = "OEBPS/cover.xhtml"
	firstDoc  = "OEBPS/first.xhtml"
	secondDoc = "OEBPS/second.xhtml"
)

func TestTheSpineIsTheReadingOrder(t *testing.T) {
	raw := tinyBook(t, nil)
	book := read(t, raw)

	want := []string{coverDoc, firstDoc, secondDoc}
	var got []string
	for _, doc := range book.Documents {
		got = append(got, doc.Path)
	}
	if !slices.Equal(got, want) {
		t.Errorf("documents = %v, want %v", got, want)
	}

	// The spine, not the archive order, defines the reading order.
	if archived := archiveOrder(t, raw); slices.Equal(intersect(archived, want), want) {
		t.Fatalf("the fixture archives the documents in reading order (%v), so this test cannot fail", archived)
	}

	for _, word := range []string{"Cover", "Alpha", "Delta"} {
		if !strings.Contains(book.Text, word) {
			t.Fatalf("%q is missing from the text", word)
		}
	}
	if !(strings.Index(book.Text, "Cover") < strings.Index(book.Text, "Alpha") &&
		strings.Index(book.Text, "Alpha") < strings.Index(book.Text, "Delta")) {
		t.Errorf("the text is not in spine order:\n%s", book.Text)
	}

	for i, doc := range book.Documents {
		if doc.Offset+doc.Length > len(book.Text) {
			t.Errorf("document %d runs past the text", i)
		}
		if i > 0 && book.Documents[i-1].Offset >= doc.Offset {
			t.Errorf("document %d does not begin after the one before it", i)
		}
	}
}

func TestMalformedMarkupIsRead(t *testing.T) {
	book := read(t, tinyBook(t, nil))

	// One paragraph per body tag, and the last one closes nothing.
	for _, word := range []string{"Alpha", "Beta", "Gamma"} {
		if !strings.Contains(book.Text, word) {
			t.Errorf("%q is missing: the second and third body tags were not read", word)
		}
	}
}

func TestWhatIsNotTextOfTheBook(t *testing.T) {
	book := read(t, tinyBook(t, nil))

	if strings.Contains(book.Text, "forbidden") {
		t.Errorf("a script or a stylesheet reached the text:\n%s", book.Text)
	}
	if strings.Contains(book.Text, "Second") {
		t.Errorf("the title element of a document reached the text:\n%s", book.Text)
	}
}

func TestADocumentTheArchiveDoesNotHoldIsSkipped(t *testing.T) {
	book := read(t, tinyBook(t, nil))

	for _, doc := range book.Documents {
		if strings.Contains(doc.Path, "gone") {
			t.Errorf("a document the archive does not hold was kept: %s", doc.Path)
		}
	}
	if len(book.Documents) != 3 {
		t.Errorf("documents = %d, want the three the archive holds", len(book.Documents))
	}
}

func TestTheTitleDoesNotDependOnThePrefix(t *testing.T) {
	// The fixture writes its title in the Dublin Core namespace under a prefix
	// of its own invention.
	if got := read(t, tinyBook(t, nil)).Title; got != "A Tiny Book" {
		t.Errorf("title = %q", got)
	}
}

func TestStructureFallsThroughTheTiers(t *testing.T) {
	plainFiles := map[string]string{
		firstDoc:  "variant/plain.xhtml",
		secondDoc: "variant/plain.xhtml",
	}
	chapters := map[string]string{"OEBPS/toc.ncx": "variant/chapters.ncx"}
	navigation := map[string]string{
		"OEBPS/content.opf": "variant/nav.opf",
		"OEBPS/nav.xhtml":   "variant/nav.xhtml",
	}

	for _, c := range []struct {
		name    string
		replace map[string]string
		want    epub.Structure
		parts   []string
	}{{
		name:    "a control file that names the parts answers",
		replace: chapters,
		want:    epub.FromNavigation,
		parts:   []string{"Of the Beginning", "Alpha", "Of the Middle"},
	}, {
		name:    "an EPUB 3 navigation document answers when the control file names only the cover",
		replace: navigation,
		want:    epub.FromNavigation,
		parts:   []string{"Of the Beginning", "Of the Middle"},
	}, {
		name:    "headings answer when no navigation document does",
		replace: nil,
		want:    epub.FromHeadings,
		parts:   []string{"Of the Beginning", "Of the Middle"},
	}, {
		name:    "a book that names nothing is a book",
		replace: plainFiles,
		want:    epub.FromNothing,
		parts:   nil,
	}} {
		t.Run(c.name, func(t *testing.T) {
			book := read(t, tinyBook(t, c.replace))

			if book.Tier != c.want {
				t.Errorf("structure = %q, want %q (parts: %v)", book.Tier, c.want, titles(book))
			}
			if got := titles(book); !slices.Equal(got, c.parts) {
				t.Errorf("parts = %v, want %v", got, c.parts)
			}
			for _, part := range book.Parts {
				if !strings.HasPrefix(book.Text[part.Offset:], part.Title) {
					t.Errorf("part %q does not begin at its offset %d: %q",
						part.Title, part.Offset, excerpt(book.Text, part.Offset))
				}
			}
		})
	}
}

func TestHeadingsAreReadAtAnyLevel(t *testing.T) {
	book := read(t, tinyBook(t, nil))

	// The fixture heads its sections with h4. The heading level is preserved as
	// authored and does not decide whether the heading counts.
	for _, part := range book.Parts {
		if part.Level != 4 {
			t.Errorf("part %q is at level %d, want the level the markup wrote", part.Title, part.Level)
		}
	}
}

func TestPrintedPages(t *testing.T) {
	t.Run("from the markup", func(t *testing.T) {
		book := read(t, tinyBook(t, nil))

		if len(book.Pages) != 1 || book.Pages[0].Label != "42" {
			t.Fatalf("pages = %v, want the one the markup marks", book.Pages)
		}
		pos := strings.Index(book.Text, "Epsilon")
		if got := book.Locate(pos).Page; got != "42" {
			t.Errorf("page at Epsilon = %q, want 42", got)
		}
		if got := book.Locate(strings.Index(book.Text, "Alpha")).Page; got != "" {
			t.Errorf("page before the first page break = %q, want none", got)
		}
	})

	t.Run("from the page list", func(t *testing.T) {
		book := read(t, tinyBook(t, map[string]string{"OEBPS/toc.ncx": "variant/chapters.ncx"}))

		// The page list names the page by its value, not by the decoration
		// around it.
		if len(book.Pages) != 1 || book.Pages[0].Label != "7" {
			t.Fatalf("pages = %v, want the one the page list names", book.Pages)
		}
	})

	t.Run("a book with none", func(t *testing.T) {
		book := read(t, tinyBook(t, map[string]string{secondDoc: "variant/plain.xhtml"}))

		if len(book.Pages) != 0 {
			t.Errorf("pages = %v, want none", book.Pages)
		}
	})
}

func TestReadReadsABookWithAPageBreakAfterAPreformattedBlank(t *testing.T) {
	raw := testsupport.CreateZipEpub(t, map[string][]byte{
		"EPUB/package.opf": []byte(`<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="id" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Verses</dc:title><dc:identifier id="id">verses</dc:identifier></metadata>
  <manifest><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="c1"/></spine>
</package>`),
		"EPUB/c1.xhtml": []byte("<html><body><pre>First verse\n <span epub:type=\"pagebreak\"><br/></span></pre></body></html>"),
	})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Read panicked: %v", r)
		}
	}()

	book := read(t, raw)

	if book.Text != "First verse\n" {
		t.Errorf("text = %q, want the preformatted verse", book.Text)
	}
}

func TestLocate(t *testing.T) {
	book := read(t, tinyBook(t, nil))
	pos := func(word string) int {
		t.Helper()
		i := strings.Index(book.Text, word)
		if i < 0 {
			t.Fatalf("%q is not in the text", word)
		}
		return i
	}

	for _, c := range []struct {
		name     string
		offset   int
		document string
		part     string
		page     string
	}{
		{name: "the first byte of the book", offset: 0, document: coverDoc},
		{name: "before the first heading", offset: pos("Cover"), document: coverDoc},
		{name: "inside the first section", offset: pos("Gamma"), document: firstDoc, part: "Of the Beginning"},
		{name: "inside the second section", offset: pos("Delta"), document: secondDoc, part: "Of the Middle"},
		{name: "after the page break", offset: pos("Epsilon"), document: secondDoc, part: "Of the Middle", page: "42"},
		{name: "the last byte", offset: len(book.Text) - 1, document: secondDoc, part: "Of the Middle", page: "42"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := book.Locate(c.offset)
			if got.Document != c.document {
				t.Errorf("document = %q, want %q", got.Document, c.document)
			}
			if got.Part != c.part {
				t.Errorf("part = %q, want %q", got.Part, c.part)
			}
			if got.Page != c.page {
				t.Errorf("page = %q, want %q", got.Page, c.page)
			}
			if got.Part != "" && got.PartOffset > c.offset {
				t.Errorf("part offset %d is after the offset asked about", got.PartOffset)
			}
		})
	}
}

func TestTheSameBytesGiveTheSameText(t *testing.T) {
	// A chunk keeps an offset and not the text, so a second reading of the same
	// file has to agree with the first.
	raw := tinyBook(t, nil)
	first, second := read(t, raw), read(t, raw)

	if first.Text != second.Text {
		t.Error("the text differs between two reads")
	}
	if !slices.Equal(first.Documents, second.Documents) {
		t.Errorf("documents differ: %v and %v", first.Documents, second.Documents)
	}
	if !slices.Equal(first.Parts, second.Parts) {
		t.Errorf("parts differ: %v and %v", first.Parts, second.Parts)
	}
}

func TestWhatIsNotABook(t *testing.T) {
	for _, c := range []struct {
		name string
		raw  []byte
		want error
	}{{
		name: "not an archive",
		raw:  []byte("PK, and then a lie about what follows"),
		want: epub.ErrNotArchive,
	}, {
		name: "no container",
		raw:  tinyBook(t, nil, "META-INF/container.xml"),
		want: epub.ErrNoContainer,
	}, {
		name: "the package document is not in the archive",
		raw:  tinyBook(t, nil, "OEBPS/content.opf"),
		want: epub.ErrNoPackage,
	}, {
		name: "the package document does not parse",
		raw:  tinyBook(t, map[string]string{"OEBPS/content.opf": "variant/garbage.opf"}),
		want: epub.ErrNoPackage,
	}} {
		t.Run(c.name, func(t *testing.T) {
			book, err := epub.Read(c.raw)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if book != nil {
				t.Errorf("a book was returned with an error")
			}
		})
	}
}

func read(t *testing.T, raw []byte) *epub.Book {
	t.Helper()
	book, err := epub.Read(raw)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return book
}

func titles(book *epub.Book) []string {
	var out []string
	for _, part := range book.Parts {
		out = append(out, part.Title)
	}
	return out
}

func excerpt(text string, pos int) string {
	end := min(pos+40, len(text))
	return text[pos:end]
}

func tinyBook(tb testing.TB, replace map[string]string, omit ...string) []byte {
	tb.Helper()
	parts := tinyParts(tb)
	for item, from := range replace {
		raw, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(from)))
		if err != nil {
			tb.Fatalf("read the fixture: %v", err)
		}
		parts[item] = raw
	}
	for _, entry := range omit {
		delete(parts, entry)
	}
	return buildReversedArchive(tb, parts)
}

func tinyParts(tb testing.TB) map[string][]byte {
	tb.Helper()
	return partsIn(tb, filepath.Join("testdata", "tiny"))
}

func partsIn(tb testing.TB, root string) map[string][]byte {
	tb.Helper()

	parts := map[string][]byte{}
	fixture := os.DirFS(root)
	err := fs.WalkDir(fixture, ".", func(pos string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(fixture, pos)
		if err != nil {
			return err
		}
		parts[pos] = raw
		return nil
	})
	if err != nil {
		tb.Fatalf("read the fixture: %v", err)
	}
	return parts
}

func buildReversedArchive(tb testing.TB, parts map[string][]byte) []byte {
	tb.Helper()
	names := slices.Sorted(maps.Keys(parts))
	slices.Reverse(names)
	if i := slices.Index(names, "mimetype"); i >= 0 {
		names = append([]string{"mimetype"}, slices.Delete(names, i, i+1)...)
	}

	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for _, name := range names {
		method := zip.Deflate
		if name == "mimetype" {
			method = zip.Store
		}
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			tb.Fatalf("write the archive: %v", err)
		}
		if _, err := entry.Write(parts[name]); err != nil {
			tb.Fatalf("write the archive: %v", err)
		}
	}
	if err := archive.Close(); err != nil {
		tb.Fatalf("write the archive: %v", err)
	}
	return out.Bytes()
}

func archiveOrder(t *testing.T, raw []byte) []string {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open the archive: %v", err)
	}
	var names []string
	for _, f := range archive.File {
		names = append(names, f.Name)
	}
	return names
}

func intersect(names, wanted []string) []string {
	var out []string
	for _, name := range names {
		if slices.Contains(wanted, name) {
			out = append(out, name)
		}
	}
	return out
}

// An archive declares the sizes of its entries, and the declarations are not
// trusted. A few hundred kilobytes of zeros expand to the maximum the format
// allows, and reading that without a bound terminates the process.
func TestADocumentLargerThanAChapterIsLeftUnread(t *testing.T) {
	book := read(t, buildArchive(t, map[string][]byte{
		"mimetype": []byte("application/epub+zip"),
		"META-INF/container.xml": []byte(`<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
			<rootfiles><rootfile full-path="content.opf" media-type="application/oebps-package+xml"/></rootfiles>
		</container>`),
		"content.opf": []byte(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
			<metadata><dc:title xmlns:dc="http://purl.org/dc/elements/1.1/">Bomb</dc:title></metadata>
			<manifest>
				<item id="a" href="swollen.xhtml" media-type="application/xhtml+xml"/>
				<item id="b" href="ordinary.xhtml" media-type="application/xhtml+xml"/>
			</manifest>
			<spine><itemref idref="a"/><itemref idref="b"/></spine>
		</package>`),
		// Larger than any chapter, and a few hundred kilobytes on disk.
		"swollen.xhtml":  []byte("<html><body><p>" + strings.Repeat("a", 20<<20) + "</p></body></html>"),
		"ordinary.xhtml": []byte("<html><body><p>a chapter of ordinary size</p></body></html>"),
	}))

	if !strings.Contains(book.Text, "ordinary size") {
		t.Error("the chapter beside it was not read")
	}
	if strings.Contains(book.Text, strings.Repeat("a", 1000)) {
		t.Error("the swollen document was read")
	}
}

func buildArchive(t *testing.T, parts map[string][]byte) []byte {
	t.Helper()

	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for _, name := range slices.Sorted(maps.Keys(parts)) {
		method := zip.Deflate
		if name == "mimetype" {
			method = zip.Store
		}
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(parts[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestHowABookIsLaidOut(t *testing.T) {
	t.Run("a book that says nothing", func(t *testing.T) {
		book := read(t, tinyBook(t, nil))

		if book.Layout != epub.Reflowable {
			t.Errorf("layout = %q, want a book that reflows", book.Layout)
		}
		if book.Direction != epub.DefaultDirection {
			t.Errorf("direction = %q, want none", book.Direction)
		}
		for _, doc := range book.Documents {
			if !doc.IsLinear || doc.Layout != epub.Reflowable {
				t.Errorf("%s is linear=%v layout=%q", doc.Path, doc.IsLinear, doc.Layout)
			}
		}
	})

	t.Run("a book laid out once and read right to left", func(t *testing.T) {
		book := read(t, buildSpineArchive(t, laidOutOpf, map[string]string{
			"OEBPS/one.xhtml": `<html><body><p>Iota.</p></body></html>`,
			"OEBPS/two.xhtml": `<html><body><p>Kappa is the note at the back.</p></body></html>`,
		}))

		if book.Layout != epub.PrePaginated {
			t.Errorf("layout = %q, want the pages the book was laid out as", book.Layout)
		}
		if book.Direction != epub.RightToLeft {
			t.Errorf("direction = %q, want right to left", book.Direction)
		}
		if len(book.Documents) != 2 {
			t.Fatalf("documents = %d, want the two the spine names", len(book.Documents))
		}
		if got := book.Documents[0]; !got.IsLinear || got.Layout != epub.PrePaginated {
			t.Errorf("the first document is linear=%v layout=%q", got.IsLinear, got.Layout)
		}
		// The itemref overrides the book: this document is not part of the linear
		// reading order.
		if got := book.Documents[1]; got.IsLinear || got.Layout != epub.Reflowable {
			t.Errorf("the second document is linear=%v layout=%q", got.IsLinear, got.Layout)
		}
		// A document set apart from the reading order is text of the book all
		// the same: a chunk of it keeps its offset, and where it is drawn is the
		// reader's to decide.
		if !strings.Contains(book.Text, "Kappa") {
			t.Errorf("the text of the non-linear document is missing:\n%s", book.Text)
		}
	})
}

const laidOutOpf = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>Laid Out</dc:title>
    <meta property="rendition:layout">pre-paginated</meta>
  </metadata>
  <manifest>
    <item id="a" href="one.xhtml" media-type="application/xhtml+xml"/>
    <item id="b" href="two.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine page-progression-direction="rtl">
    <itemref idref="a"/>
    <itemref idref="b" linear="no" properties="rendition:layout-reflowable"/>
  </spine>
</package>`

// META-INF/encryption.xml names the entries of the archive that are ciphertext,
// and what it names is what decides. A book whose fonts were scrambled by the
// shop that sold it reads; a book whose chapters were is not read at all,
// because what comes out of a locked chapter is not the book and would be
// indexed and searched as though it were.
func TestAnEncryptedBook(t *testing.T) {
	for _, c := range []struct {
		name    string
		locked  string
		want    error
		reading string
	}{{
		name:    "only the fonts are scrambled",
		locked:  "OEBPS/fonts/serif.otf",
		reading: "Lambda",
	}, {
		name:   "a document of the spine is ciphertext",
		locked: "OEBPS/one.xhtml",
		want:   epub.ErrEncrypted,
	}} {
		t.Run(c.name, func(t *testing.T) {
			raw := buildSpineArchive(t, laidOutOpf, map[string]string{
				"OEBPS/one.xhtml": `<html><body><p>Lambda.</p></body></html>`,
				"OEBPS/two.xhtml": `<html><body><p>Mu.</p></body></html>`,
				"META-INF/encryption.xml": `<?xml version="1.0"?>
					<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
					  <EncryptedData xmlns="http://www.w3.org/2001/04/xmlenc#">
					    <EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/>
					    <CipherData><CipherReference URI="` + c.locked + `"/></CipherData>
					  </EncryptedData>
					</encryption>`,
			})

			book, err := epub.Read(raw)
			if c.want != nil {
				if !errors.Is(err, c.want) {
					t.Fatalf("err = %v, want %v", err, c.want)
				}
				if book != nil {
					t.Error("a book was returned with an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if !strings.Contains(book.Text, c.reading) {
				t.Errorf("the book was not read:\n%s", book.Text)
			}
		})
	}
}

func buildSpineArchive(t *testing.T, opf string, files map[string]string) []byte {
	t.Helper()
	parts := map[string][]byte{
		"mimetype": []byte("application/epub+zip"),
		"META-INF/container.xml": []byte(`<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
			<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
		</container>`),
		"OEBPS/content.opf": []byte(opf),
	}
	for item, raw := range files {
		parts[item] = []byte(raw)
	}
	return buildArchive(t, parts)
}
