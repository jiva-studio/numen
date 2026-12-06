package text_test

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/markup"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/text"
)

// The markup goes into the window as innerHTML, so a chapter that tries to run code there must come out
// with no element, attribute or address that can.
func TestReadNodesDrawsNothingAHostileChapterRuns(t *testing.T) {
	chapters := map[string]string{
		"a script":             `<p>a<script>alert(1)</script>b</p>`,
		"an event handler":     `<p onclick="alert(1)"><img src="p.png" onerror="alert(1)" alt="x"/>a</p>`,
		"a script address":     `<p><a href="javascript:alert(1)">a</a><a href=" JaVaScRiPt:alert(1)">b</a><a href="vbscript:x">c</a></p>`,
		"a data document":      `<p><a href="data:text/html,<script>alert(1)</script>">a</a><img src="data:text/html;base64,PHNjcmlwdD4="/></p>`,
		"a rooted scheme":      `<p><a href="/javascript:alert(1)">a</a><img src="/javascript:alert(1)"/></p>`,
		"an escaped scheme":    `<p><a href="javascript%3Aalert(1)">a</a><img src="javascript%3Aalert(1)"/></p>`,
		"a frame":              `<p><iframe src="javascript:alert(1)" srcdoc="<script>alert(1)</script>">a</iframe></p>`,
		"an object":            `<p><object data="x.swf"><embed src="x.swf"/></object><form action="javascript:alert(1)"><button formaction="javascript:alert(1)">a</button></form></p>`,
		"an svg script":        `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(1)</script><a xlink:href="javascript:alert(1)" xmlns:xlink="http://www.w3.org/1999/xlink"><text>a</text></a></svg>`,
		"a style":              `<style>p{background:url(https://evil.example/x)}</style><p style="background:url(https://evil.example/x)">a</p>`,
		"a base and a meta":    `<base href="javascript:alert(1)"/><meta http-equiv="refresh" content="0;url=javascript:alert(1)"/><p>a</p>`,
		"a template":           `<template><img src="x" onerror="alert(1)"/></template><p>a</p>`,
		"a broken quote":       `<p title='"><img src=x onerror=alert(1)>'>a</p>`,
		"a math link":          `<math><mi xlink:href="javascript:alert(1)">a</mi></math>`,
		"a noscript":           `<noscript><p title="</noscript><img src=x onerror=alert(1)>">a</p></noscript>`,
		"a link with a target": `<p><a href="https://example.com/" target="_top" rel="opener">a</a></p>`,
	}
	for name, body := range chapters {
		for _, doc := range []string{"chapter.xhtml", "EPUB/text/chapter.xhtml"} {
			t.Run(name+" in "+doc, func(t *testing.T) {
				raw := []byte(`<html><head><title>T</title></head><body>` + body + `</body></html>`)
				drawn := (&markup.Markup{Nodes: text.ReadNodes(doc, raw), Length: len(raw)}).HTML()
				for _, problem := range findRunnableParts(t, drawn) {
					t.Errorf("%s\n%s", problem, drawn)
				}
			})
		}
	}
}

func findRunnableParts(t *testing.T, drawn string) []string {
	t.Helper()
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(drawn), body)
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			problems = append(problems, checkElement(n)...)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	for _, n := range nodes {
		visit(n)
	}
	return problems
}

func checkElement(n *html.Node) []string {
	var problems []string
	if n.Namespace != "" || slices.Contains([]string{"script", "style", "iframe", "object", "embed", "form", "button", "base", "meta", "template", "noscript", "svg", "math"}, n.Data) {
		problems = append(problems, "the element "+n.Namespace+" "+n.Data+" is drawn")
	}
	for _, a := range n.Attr {
		name := strings.ToLower(a.Key)
		if a.Namespace != "" || !slices.Contains([]string{"id", "dir", "lang", "title", "href", "src", "alt", "width", "height", "data-offset"}, name) {
			problems = append(problems, "the attribute "+name+" is drawn on "+n.Data)
			continue
		}
		if (name == "href" || name == "src") && !isSafeAddress(name, a.Val) {
			problems = append(problems, "the address "+a.Val+" is drawn on "+n.Data)
		}
	}
	return problems
}

func isSafeAddress(name, address string) bool {
	scheme, _, hasScheme := strings.Cut(strings.ToLower(strings.Join(strings.Fields(address), "")), ":")
	if !hasScheme || strings.ContainsAny(scheme, "/#?") {
		return true
	}
	if name == "src" {
		return scheme == "data" && strings.HasPrefix(strings.ToLower(address), "data:image/")
	}
	return slices.Contains([]string{"http", "https", "mailto", "tel"}, scheme)
}
