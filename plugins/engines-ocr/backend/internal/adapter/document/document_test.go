package document_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/wasm"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/document"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
	"github.com/tetratelabs/wazero"
)

// cacheEnv names the folder the tests of this package compile PDFium into once.
const cacheEnv = "NUMEN_TEST_WASM_CACHE"

// TestMain gives every reader of the tests one folder to cache the compiled PDFium in, because each
// reader compiles it again otherwise and a run under the race detector takes minutes for each.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "numen-ocr-wasm-")
	if err != nil {
		os.Exit(1)
	}
	if err := os.Setenv(cacheEnv, dir); err != nil {
		os.Exit(1)
	}
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil && code == 0 {
		code = 1
	}
	os.Exit(code)
}

func newCompilation(t *testing.T) wazero.CompilationCache {
	t.Helper()
	compilation := wasm.NewCompilationCache(os.Getenv(cacheEnv))
	t.Cleanup(func() {
		if err := compilation.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	return compilation
}

func newReader(t *testing.T) *document.Reader {
	t.Helper()
	reader := document.NewReader()
	reader.SetCompilationCache(newCompilation(t))
	return reader
}

func open(t *testing.T, path string, raw []byte) recognition.Document {
	t.Helper()
	doc, err := newReader(t).Open(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeAndCheck(t, doc) })
	return doc
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestScannedPDFHasNoTextLayer(t *testing.T) {
	doc := open(t, "books/scan.pdf", readFixture(t, "scan.pdf"))

	if doc.GetPageCount() != 2 || doc.HasTextLayer() {
		t.Fatalf("pages %d, text layer %v; want two pages and no layer", doc.GetPageCount(), doc.HasTextLayer())
	}
	page, err := doc.RenderPage(1, 72)
	if err != nil {
		t.Fatal(err)
	}
	if size := page.Bounds().Size(); size.X != 200 || size.Y != 200 {
		t.Errorf("a page of 200 points drawn at 72 DPI is %v", size)
	}
	if _, err := doc.RenderPage(2, 72); err == nil {
		t.Error("a page past the last was drawn")
	}
}

func TestPreparedReaderOpensPDF(t *testing.T) {
	reader := newReader(t)
	for range 2 {
		reader.Prepare(func(err error) { t.Error(err) })
	}
	doc, err := reader.Open("books/scan.pdf", readFixture(t, "scan.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeAndCheck(t, doc) })
	if doc.GetPageCount() != 2 {
		t.Fatalf("pages %d, want 2", doc.GetPageCount())
	}
}

func TestPDFWithTextHasTextLayer(t *testing.T) {
	if doc := open(t, "books/tiny.PDF", readFixture(t, "tiny.pdf")); !doc.HasTextLayer() {
		t.Error("a PDF that carries text has no layer")
	}
}

func TestImageIsOnePage(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	doc := open(t, "scans/receipt.png", raw.Bytes())

	page, err := doc.RenderPage(0, 300)
	if err != nil || doc.GetPageCount() != 1 || doc.HasTextLayer() || page.Bounds().Dx() != 30 {
		t.Fatalf("pages %d, layer %v, page %v (%v)", doc.GetPageCount(), doc.HasTextLayer(), page, err)
	}
	if _, err := doc.RenderPage(1, 300); err == nil {
		t.Error("a second page of an image was drawn")
	}
}

func TestOpenRejectsInvalidBytes(t *testing.T) {
	reader := newReader(t)
	for path, raw := range map[string][]byte{
		"a.pdf": []byte("INVALID_PDF_HEADER"), "b.pdf": nil, "c.png": []byte("not an image"),
	} {
		_, err := reader.Open(path, raw)
		if !errors.Is(err, document.ErrUnreadable) {
			t.Errorf("%s opened with %v", path, err)
		}
		if path == "b.pdf" && (err == nil || !bytes.Contains([]byte(err.Error()), []byte("the file is empty"))) {
			t.Errorf("empty pdf error = %v, want 'the file is empty'", err)
		}
		if path == "c.png" && !errors.Is(err, image.ErrFormat) {
			t.Errorf("invalid image error = %v, want image.ErrFormat", err)
		}
	}
}

// declareImageSize returns a PNG of one pixel whose header declares width × height pixels.
func declareImageSize(t *testing.T, width, height uint32) []byte {
	t.Helper()
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	out := raw.Bytes()
	const chunk = 8 + 4 // the PNG signature, then the length of the header chunk
	binary.BigEndian.PutUint32(out[chunk+4:], width)
	binary.BigEndian.PutUint32(out[chunk+8:], height)
	binary.BigEndian.PutUint32(out[chunk+4+13:], crc32.ChecksumIEEE(out[chunk:chunk+4+13]))
	return out
}

func TestOpenRefusesAnImageOverThePixelLimit(t *testing.T) {
	reader := newReader(t)
	raw := declareImageSize(t, 60000, 60000)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := reader.Open("scans/poster.png", raw)
	runtime.ReadMemStats(&after)

	if !errors.Is(err, document.ErrUnreadable) {
		t.Errorf("a PNG declaring 60000 x 60000 pixels opened with %v, want ErrUnreadable", err)
	}
	const allowed = 64 << 20
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > allowed {
		t.Errorf("opening a PNG of %d bytes declaring 60000 x 60000 pixels allocated %d MB, want at most %d MB",
			len(raw), allocated>>20, allowed>>20)
	}
}

// pdfOfOnePage returns a PDF whose one blank page is side × side points.
func pdfOfOnePage(side int) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] >>", side, side),
	}
	var out strings.Builder
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(objects))
	for number, body := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", number+1, body)
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, table)
	return []byte(out.String())
}

func TestRenderPageShrinksOrRefusesAPageOverThePixelLimit(t *testing.T) {
	const allowed = 128 << 20
	for _, side := range []int{3000, 14400} {
		t.Run(fmt.Sprint(side), func(t *testing.T) {
			doc := open(t, "books/atlas.pdf", pdfOfOnePage(side))

			page, err := doc.RenderPage(0, 300)
			if err != nil {
				if !errors.Is(err, document.ErrUnreadable) {
					t.Fatalf("a page of %d points at 300 DPI failed with %v, want ErrUnreadable or a smaller drawing", side, err)
				}
				return
			}
			if size := page.Bounds().Size(); size.X*size.Y > allowed {
				t.Errorf("a page of %d points at 300 DPI was drawn as %v, want at most %d pixels", side, size, allowed)
			}
		})
	}
}

func closeAndCheck(tb testing.TB, c io.Closer) {
	tb.Helper()
	if err := c.Close(); err != nil {
		tb.Errorf("close: %v", err)
	}
}
