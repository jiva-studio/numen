package text_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/markup"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/text"
	"golang.org/x/net/html"
)

func TestExtractorTokenizeAndPartsPages(t *testing.T) {
	x := text.NewExtractor()
	doc1 := []byte(`<!DOCTYPE html>
<!-- comment -->
<html>
<head><title>Ignored Title</title><style>body{color:red}</style><script>var x=1;</script></head>
<body>
  <h1 id="ch1">Chapter   1</h1>
  <h2>Sub 2</h2>
  <h3>Sub 3</h3>
  <h4>Sub 4</h4>
  <h5>Sub 5</h5>
  <h6>Sub 6</h6>
  <p>Hello   world<br/>Next line</p>
  <pre>
keep   spaces
</pre>
  <textarea>
inside textarea</textarea>
  <listing>
inside listing</listing>
  <hr/>
  <img src="x.png" epub:type="pagebreak" title=" 1 "/>
  <span role="doc-pagebreak" aria-label=" 2 "></span>
  <span epub:type="pagebreak"> 3 </span>
  <table><tr><th>A</th><td>B</td></tr></table>
  <head>ignored <span>inline</span><p>rescued block</p>
  <p>unclosed paragraph
  </br>
  </div>
</body></html>`)

	d := x.ReadDocument("EPUB/c1.xhtml", doc1)
	if d.Path != "EPUB/c1.xhtml" || d.Offset != 0 || d.Length == 0 {
		t.Fatalf("unexpected document: %+v", d)
	}

	gotText := string(x.GetText())
	for _, want := range []string{"Chapter 1", "Hello world", "Next line", "keep   spaces", "A B", "rescued block", "unclosed paragraph"} {
		if !strings.Contains(gotText, want) {
			t.Errorf("GetText() missing %q in:\n%s", want, gotText)
		}
	}
	if strings.Contains(gotText, "Ignored Title") || strings.Contains(gotText, "color:red") {
		t.Errorf("GetText() should skip head/style/script:\n%s", gotText)
	}

	headings := x.GetHeadings()
	if len(headings) != 6 {
		t.Fatalf("len(headings) = %d, want 6: %+v", len(headings), headings)
	}
	for i, h := range headings {
		if h.Level != i+1 {
			t.Errorf("headings[%d].Level = %d, want %d", i, h.Level, i+1)
		}
	}

	// GetParts resolves anchors, document starts, and drops blank/missing entries.
	parts := x.GetParts([]text.Entry{
		{Title: "   ", Href: "EPUB/c1.xhtml"},
		{Title: "Missing", Href: "EPUB/missing.xhtml"},
		{Title: "Anchored", Href: "EPUB/c1.xhtml#ch1"},
		{Title: "Fallback", Href: "EPUB/c1.xhtml#no-such-id"},
	})
	if len(parts) != 2 || parts[0].Title != "Anchored" || parts[1].Title != "Fallback" {
		t.Fatalf("unexpected parts: %+v", parts)
	}

	// GetPages with no matching entries falls back to inline pagebreaks.
	pages := x.GetPages([]text.Entry{
		{Title: "  ", Href: "EPUB/c1.xhtml"},
		{Title: "99", Href: "EPUB/missing.xhtml"},
	})
	if len(pages) != 3 {
		t.Fatalf("len(pages) = %d, want 3: %+v", len(pages), pages)
	}
	if pages[0].Label != "1" || pages[1].Label != "2" || pages[2].Label != "3" {
		t.Fatalf("unexpected inline pagebreaks: %+v", pages)
	}

	// GetPages with explicit entries overrides inline pagebreaks.
	explicit := x.GetPages([]text.Entry{
		{Title: " iv ", Href: "EPUB/c1.xhtml#ch1"},
	})
	if len(explicit) != 1 || explicit[0].Label != "iv" {
		t.Fatalf("unexpected explicit pages: %+v", explicit)
	}
}

func TestReadNodesMarkupAndAttributes(t *testing.T) {
	raw := []byte(`<!DOCTYPE html>
<!-- comment -->
<html>
<head><title>Skip</title></head>
<body>
  <div id="d1" dir="ltr" lang="en" title="t" onclick="evil()">
    <p>Hello <a href="https://example.com/a">ext</a>
       <a href="javascript:alert(1)">bad</a>
       <a href="#sec1">frag</a>
       <a href="#">emptyfrag</a>
       <a href="c2.xhtml#top">rel</a>
       <a href="mailto:a@b.com">mail</a>
       <a href="custom+1.0-x:foo">unknown</a>
    </p>
    <p>
      <img src="img/pic.png" alt="pic" width="10" height="20"/>
      <img src="data:image/png;base64,AAAA" alt="inline"/>
      <img src="https://evil.example/x.png" alt="remote"/>
    </p>
    <pre>  pre  text  </pre>
    <ol start="2" reversed=""><li>item<br/>two</li></ol>
    <time datetime="2026-01-01">today</time>
    <custom-el>unwrapped text</custom-el>
    <table>
      <colgroup span="2"><col span="1"/></colgroup>
      <caption>Cap</caption>
      <thead><tr><th colspan="1" rowspan="1" scope="col">H</th></tr></thead>
      <tbody><tr><td colspan="1" rowspan="1">D1</td><td>D2</td></tr></tbody>
    </table>
    <table>loose text in table with no cells</table>
    <table>loose before cell<tr><td>Cell</td></tr></table>
  </div>
</body></html>`)

	nodes := text.ReadNodes("EPUB/c1.xhtml", raw)
	if len(nodes) == 0 {
		t.Fatal("ReadNodes returned no nodes")
	}
	m := &markup.Markup{Path: "EPUB/c1.xhtml", Nodes: nodes, Length: 200}
	rendered := m.HTML()
	for _, want := range []string{
		`id="d1"`,
		`href="https://example.com/a"`,
		`href="#sec1"`,
		`href="EPUB/c2.xhtml#top"`,
		`href="mailto:a@b.com"`,
		`src="EPUB/img/pic.png"`,
		`src="data:image/png;base64,AAAA"`,
		`datetime="2026-01-01"`,
		`unwrapped text`,
		`loose text in table with no cells`,
		`loose before cell`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered HTML missing %q:\n%s", want, rendered)
		}
	}
	for _, forbidden := range []string{`onclick`, `javascript:`, `https://evil.example`, `custom+1.0-x:`} {
		if strings.Contains(rendered, forbidden) {
			t.Errorf("rendered HTML should not contain %q:\n%s", forbidden, rendered)
		}
	}
}

func TestReadPlacesAndRunMethods(t *testing.T) {
	// Include a comment splitting two text nodes so Base > 0, plus emoji (surrogate pair = 2 UTF-16 units),
	// plus preformatted text and collapsed spaces.
	raw := []byte(`<html><body>
  <p>Hello <!-- split -->  😀 world</p>
  <pre>a  b</pre>
</body></html>`)

	places := text.ReadPlaces("EPUB/c1.xhtml", raw)
	if len(places.Blocks) == 0 {
		t.Fatal("expected non-empty Blocks")
	}
	if len(places.Runs) < 3 {
		t.Fatalf("expected at least 3 runs, got %d: %+v", len(places.Runs), places.Runs)
	}

	// Second run comes after "Hello " and a comment, so Base == 6.
	second := places.Runs[1]
	if second.Base != 6 {
		t.Fatalf("second.Base = %d, want 6", second.Base)
	}
	if second.Length() == 0 {
		t.Fatal("second.Length() = 0, want > 0")
	}

	// GetCharOffset inside and past the end of the run.
	ch := second.GetCharOffset(second.Start)
	if ch < second.Base {
		t.Fatalf("GetCharOffset(%d) = %d, want >= %d", second.Start, ch, second.Base)
	}
	chEnd := second.GetCharOffset(second.End + 100)
	if chEnd != second.Base+second.Length() {
		t.Fatalf("GetCharOffset past end = %d, want %d", chEnd, second.Base+second.Length())
	}

	// FindOffset inside and past the end of the run.
	off := second.FindOffset(second.Base)
	if off != second.Start {
		t.Fatalf("FindOffset(Base) = %d, want %d", off, second.Start)
	}
	offEnd := second.FindOffset(second.Base + second.Length() + 100)
	if offEnd != second.End {
		t.Fatalf("FindOffset past end = %d, want %d", offEnd, second.End)
	}

	// Preformatted run preserves spaces.
	preRun := places.Runs[len(places.Runs)-1]
	if preRun.GetCharOffset(preRun.Start+2) != preRun.Base+2 {
		t.Fatalf("preRun GetCharOffset(Start+2) = %d, want %d", preRun.GetCharOffset(preRun.Start+2), preRun.Base+2)
	}
}

func TestFindSVGImage(t *testing.T) {
	t.Run("xlink:href archive entry", func(t *testing.T) {
		svg := []byte(`<?xml version="1.0" encoding="ISO-8859-1"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
  <rect width="10" height="10"/>
  <image width="100" height="100" xlink:href="https://remote.example/no.png"/>
  <image width="100" height="100" xlink:href="images/page1.jpg"/>
</svg>`)
		got, ok := text.FindSVGImage("EPUB", svg, func(p string) bool { return p == "EPUB/images/page1.jpg" })
		if !ok || got != "EPUB/images/page1.jpg" {
			t.Fatalf("FindSVGImage = (%q, %v), want (%q, true)", got, ok, "EPUB/images/page1.jpg")
		}
	})

	t.Run("inline data image", func(t *testing.T) {
		svg := []byte(`<svg><image href="data:image/png;base64,AAAA"/></svg>`)
		got, ok := text.FindSVGImage("EPUB", svg, func(string) bool { return false })
		if !ok || got != "data:image/png;base64,AAAA" {
			t.Fatalf("FindSVGImage inline = (%q, %v)", got, ok)
		}
	})

	t.Run("no matching image", func(t *testing.T) {
		svg := []byte(`<svg><image href="missing.png"/></svg>`)
		if got, ok := text.FindSVGImage("EPUB", svg, func(string) bool { return false }); ok || got != "" {
			t.Fatalf("FindSVGImage missing = (%q, %v), want empty/false", got, ok)
		}
	})
}

func TestGetAttribute(t *testing.T) {
	root, err := html.Parse(bytes.NewReader([]byte(`<a HREF="foo.xhtml" epub:type="toc">x</a>`)))
	if err != nil {
		t.Fatal(err)
	}
	var anchor *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			anchor = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if anchor == nil {
		t.Fatal("anchor not found")
	}
	if got := text.GetAttribute(anchor, "href"); got != "foo.xhtml" {
		t.Fatalf("GetAttribute(href) = %q, want %q", got, "foo.xhtml")
	}
	if got := text.GetAttribute(anchor, "missing"); got != "" {
		t.Fatalf("GetAttribute(missing) = %q, want empty", got)
	}
}

func TestReadDocumentKeepsAPageBreakAfterAPreformattedBlank(t *testing.T) {
	for _, c := range []struct {
		name  string
		page  string
		text  string
		pages []text.Page
	}{{
		name:  "an empty page break",
		page:  `<span epub:type="pagebreak"><br/></span>`,
		text:  "x\n",
		pages: nil,
	}, {
		name:  "a page break named by its title",
		page:  `<span epub:type="pagebreak" title="7"><br/></span>`,
		text:  "x\n",
		pages: []text.Page{{Label: "7", Offset: 2}},
	}, {
		name:  "a page break named by its text",
		page:  `<span epub:type="pagebreak"><br/>12</span>`,
		text:  "x\n12\n",
		pages: []text.Page{{Label: "12", Offset: 2}},
	}} {
		t.Run(c.name, func(t *testing.T) {
			x := readDocument(t, "<html><body><pre>x\n "+c.page+"</pre></body></html>")

			if got := string(x.GetText()); got != c.text {
				t.Errorf("text = %q, want %q", got, c.text)
			}
			if got := x.GetPages(nil); !slices.Equal(got, c.pages) {
				t.Errorf("pages = %+v, want %+v at the end of the preformatted text", got, c.pages)
			}
		})
	}
}

func TestReadDocumentKeepsAHeadingAroundAPreformattedPageBreak(t *testing.T) {
	x := readDocument(t, "<html><body><h2><pre>x\n <span epub:type=\"pagebreak\"><br/></span></pre></h2></body></html>")

	want := []text.Part{{Title: "x", Offset: 0, Level: 2}}
	if got := x.GetHeadings(); !slices.Equal(got, want) {
		t.Errorf("headings = %+v, want %+v", got, want)
	}
}

func readDocument(t *testing.T, doc string) *text.Extractor {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("ReadDocument panicked: %v", r)
		}
	}()
	x := text.NewExtractor()
	x.ReadDocument("EPUB/c1.xhtml", []byte(doc))
	return x
}
