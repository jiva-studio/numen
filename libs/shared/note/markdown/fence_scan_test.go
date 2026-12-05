package markdown

import (
	"reflect"
	"strings"
	"testing"
)

func getFenceScanBodies() map[string]string {
	return map[string]string{
		"plain":        "# One\n\ntext [[A]]\n\n## Two [[B]]\n",
		"fenced":       "# One\n```\n# Not\n[[Hidden]]\n```\n## Two [[B]]\n",
		"tilde":        "~~~\n# Not\n[[Hidden]]\n~~~\n# Yes [[C]]\n",
		"unterminated": "# One\n```go\n# Not\n[[Hidden]]\n## Not either\n",
		"indented":     "# One\n   ```\n# Not\n[[Hidden]]\n   ```\n## Two [[B]]\n",
		"in a list":    "- item\n  ```\n  # Not\n  [[Hidden]]\n  ```\n- item [[D]]\n\n# After\n",
		"lazy item":    "- Example:\ncontinued paragraph\n\n    ```\n    [[Hidden]]\n    ```\n\n# After [[G]]\n",
		"setext item":  "- Heading\n  ===\nOutside paragraph\n\n    ```\n\n# After [[H]]\n",
		"dashed item":  "- Heading\n  ---\nOutside paragraph\n\n    ```\n\n# After [[H]]\n",
		"short dashes": "- Heading\n  --\nOutside paragraph\n\n    ```\n\n# After [[H]]\n",
		"mixed marks":  "```\n~~~\n# Not\n[[Hidden]]\n~~~\n```\n# After [[E]]\n",
		"empty":        "",
		"no newline":   "# Only [[F]]",
	}
}

func TestFenceDetectionIsTheSameForCRLFAndLF(t *testing.T) {
	for name, lf := range getFenceScanBodies() {
		t.Run(name, func(t *testing.T) {
			crlf := strings.ReplaceAll(lf, "\n", "\r\n")

			lfHeadings, crlfHeadings := findHeadings([]byte(lf)), findHeadings([]byte(crlf))
			if len(lfHeadings) != len(crlfHeadings) {
				t.Fatalf("LF has %d headings, CRLF has %d", len(lfHeadings), len(crlfHeadings))
			}
			for i := range lfHeadings {
				if lfHeadings[i].Text != crlfHeadings[i].Text ||
					lfHeadings[i].Level != crlfHeadings[i].Level ||
					lfHeadings[i].Line != crlfHeadings[i].Line {
					t.Errorf("heading %d differs: %+v and %+v", i, lfHeadings[i], crlfHeadings[i])
				}
			}
			if got, want := getBodyLinks([]byte(crlf)), getBodyLinks([]byte(lf)); !reflect.DeepEqual(got, want) {
				t.Errorf("CRLF links %v, LF links %v", got, want)
			}
		})
	}
}

func TestHeadingsAndLinksSkipWhatAFenceContains(t *testing.T) {
	cases := []struct {
		body     string
		headings []string
		links    []string
	}{
		{getFenceScanBodies()["fenced"], []string{"One", "Two [[B]]"}, []string{"name://B"}},
		{getFenceScanBodies()["tilde"], []string{"Yes [[C]]"}, []string{"name://C"}},
		{getFenceScanBodies()["unterminated"], []string{"One"}, nil},
		{getFenceScanBodies()["indented"], []string{"One", "Two [[B]]"}, []string{"name://B"}},
		{getFenceScanBodies()["in a list"], []string{"After"}, []string{"name://D"}},
		{getFenceScanBodies()["lazy item"], []string{"After [[G]]"}, []string{"name://G"}},
		{getFenceScanBodies()["setext item"], []string{"After [[H]]"}, []string{"name://H"}},
		{getFenceScanBodies()["dashed item"], []string{"After [[H]]"}, []string{"name://H"}},
		{getFenceScanBodies()["short dashes"], []string{"After [[H]]"}, []string{"name://H"}},
		{getFenceScanBodies()["mixed marks"], []string{"After [[E]]"}, []string{"name://E"}},
		{getFenceScanBodies()["no newline"], []string{"Only [[F]]"}, []string{"name://F"}},
	}
	for _, c := range cases {
		var gotHeadings, gotLinks []string
		for _, h := range findHeadings([]byte(c.body)) {
			gotHeadings = append(gotHeadings, h.Text)
		}
		for _, l := range getBodyLinks([]byte(c.body)) {
			gotLinks = append(gotLinks, l.Target.String())
		}
		if !reflect.DeepEqual(gotHeadings, c.headings) {
			t.Errorf("%q: headings %v, want %v", c.body, gotHeadings, c.headings)
		}
		if !reflect.DeepEqual(gotLinks, c.links) {
			t.Errorf("%q: links %v, want %v", c.body, gotLinks, c.links)
		}
	}
}

func isInsideAfter(body string) bool {
	var f Fence
	for line := range strings.Lines(body) {
		f.IsCrossedBy(strings.TrimSuffix(line, "\n"))
	}
	return f.IsInside()
}

// The item's content starts at column 5, so the backticks at column 7 open a fence
// only while the item is open: a lazy line keeps it, a block start ends it, and the
// backticks then stand in an indented code block. The kinds follow CommonMark
// 0.31.2 and agree with cmark 0.31.2.
func TestALineAfterAListParagraphEndsTheItemOnlyWhenItStartsABlock(t *testing.T) {
	cases := map[string]bool{
		"# Heading": false, "###### Heading": false, "#": false,
		"```\n```": false, "~~~ go\n~~~": false,
		"> quote": false, "   > quote": false,
		"***": false, "---": false, "_ _ _": false,
		"<pre>": false, "<script src=\"a.js\">": false, "<style": false, "<TEXTAREA>": false,
		"<!-- note -->": false, "<?php": false, "<!DOCTYPE html>": false, "<![CDATA[": false,
		"<div>": false, "</div>": false, "<div/>": false, "<Table class=\"x\">": false, "<search>": false, "<h6>": false,
		"- next": false, "* next": false, "+ next": false, "1. next": false, "2. next": false, "3) next": false,
		"-": false, "1.": false,
		"continued paragraph": true, "#hashtag": true, "####### seven": true,
		"<span>": true, "</span>": true, "<source>": true, "<a href=\"x\">": true, "<divx>": true, "<prex>": true,
		"</pre>": true, "<! no letter": true, "<": true,
		"    # indented": true, "    ```": true, "    - indented": true,
		"-not a marker": true, "2.next": true,
	}
	for line, want := range cases {
		t.Run(line, func(t *testing.T) {
			body := "-    item\n" + line + "\n\n       ```\n"
			if got := isInsideAfter(body); got != want {
				t.Errorf("after %q the fence is open: %v, want %v", line, got, want)
			}
		})
	}
}

// A list item that is ordered from another number than 1, or empty, does not
// interrupt a paragraph of its own container, so it opens no item there.
func TestAListItemThatCannotInterruptAParagraphOpensNoItem(t *testing.T) {
	cases := map[string]bool{
		"top level, second number":     isInsideAfter("text\n2. item\n\n      ```\n"),
		"top level, empty":             isInsideAfter("text\n1.\n\n     ```\n"),
		"inside an item, second":       isInsideAfter("- item\n  2. next\n\n      ```\n"),
		"inside an item, empty":        isInsideAfter("- item\n  1.\n\n      ```\n"),
		"inside an item, empty bullet": isInsideAfter("- item\n  *\n\n      ```\n"),
	}
	for name, isInside := range cases {
		if isInside {
			t.Errorf("%s: the backticks opened a fence of an item that does not exist", name)
		}
	}
}

// A heading indented four columns past the outer item cannot interrupt the inner
// item's paragraph, so it is a lazy line and the inner item stays open.
func TestAnIndentedLineAfterANestedListParagraphIsLazy(t *testing.T) {
	if !isInsideAfter("- 1.    item\n      # not a heading\n\n          ```\n") {
		t.Error("the inner item closed at a lazy line")
	}
}
