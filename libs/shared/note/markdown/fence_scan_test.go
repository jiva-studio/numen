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
		"code item":    "-     code\nOutside paragraph\n\n    ```\n\n[[Old]]\n",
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
		{getFenceScanBodies()["code item"], nil, []string{"name://Old"}},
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

// Only a paragraph takes a lazy line, so a list item whose block starts with
// anything else ends at the unindented line, and the backticks after it then stand
// in an indented code block. The block starts both on the item's first line and on
// a later line after a blank one. The kinds follow CommonMark 0.31.2 and agree with
// cmark 0.31.2.
func TestALazyLineContinuesOnlyAParagraphAtTheStartOfAListItemBlock(t *testing.T) {
	cases := map[string]bool{
		"text": true, "#hashtag": true, "===": true, "\tcode": true,
		"<span>text": true, "<span> text": true, "<span": true, "<1a>": true,
		"</a b>": true, "<a b=c=d>": true, "<a .b>": true, "<a b=\"c\"d>": true, "<a b=`>": true, "<a b=\">": true,
		"> quote": true, ">quote": true, "> - item": true, "> > quote": true,
		"- nested": true, "1. nested": true, "2. nested": true,
		"    code": false, "     code": false, "": false,
		">": false, "> # heading": false, ">     code": false,
		"-     code": false, "-": false, "1.": false, "- # heading": false,
		"# heading": false, "###### heading": false,
		"***": false, "---": false, "- - -": false, "* * *": false,
		"<div>": false, "<pre>": false, "<!-- c -->": false, "<?php": false, "<!DOCTYPE html>": false, "<![CDATA[": false,
		"<span>": false, "</span>": false, "<span/>": false, "<span>  ": false, "<x-y>": false, "<span class=\"a\" >": false,
		"<a href=\"x\">": false, "<a href='x' b=c d>": false, "<a href=x y>": false, "<A HREF=x>": false, "<a\thref=x>": false,
		"<a href = 'x'>": false, "<a/>": false, "<a />": false, "</a >": false, "<a :b>": false, "<a _b>": false, "<a b c>": false,
		"</pre>": false, "</script>": false, "<pre/>": false,
	}
	for line, want := range cases {
		t.Run(line, func(t *testing.T) {
			bodies := map[string]string{
				"first line": "- " + line + "\nOutside paragraph\n\n    ```\n",
				"later line": "- a\n\n  " + line + "\nOutside paragraph\n\n    ```\n",
			}
			for name, body := range bodies {
				if got := isInsideAfter(body); got != want {
					t.Errorf("%s: after %q the fence is open: %v, want %v", name, line, got, want)
				}
			}
		})
	}
}

func checkLinksOutsideFences(t *testing.T, bodies map[string]string) {
	t.Helper()
	// The links named Hidden stand inside a fenced code block and the links named Shown
	// outside one, as cmark 0.31.2 reads each body.
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			var want, got []string
			for _, l := range getBodyLinks([]byte(body)) {
				got = append(got, l.Target.Value)
			}
			for _, part := range strings.Split(body, "[[Shown")[1:] {
				suffix, _, _ := strings.Cut(part, "]]")
				want = append(want, "Shown"+suffix)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%q: links %v, want %v as cmark 0.31.2 reads the fences", body, got, want)
			}
		})
	}
}

func TestAFenceOfAListItemClosesWhenTheItemCloses(t *testing.T) {
	checkLinksOutsideFences(t, map[string]string{
		"paragraph after a blank line":  "- item\n\n  ```\n  code\n\nAfter [[Shown]]\n",
		"tildes after a blank line":     "- item\n\n  ~~~\n  code\n\nAfter [[Shown]]\n",
		"paragraph":                     "- item\n  ```\n  [[Hidden]]\nAfter [[Shown]]\n",
		"next item":                     "- item\n  ```\n  [[Hidden]]\n- next [[Shown]]\n",
		"heading":                       "- item\n  ```\n  [[Hidden]]\n# After [[Shown]]\n",
		"outer item paragraph":          "- outer\n  - inner\n\n    ```\n    [[Hidden]]\n  [[Shown]]\n",
		"fence marker of the parent":    "- item\n  ```\n  [[Hidden]]\n```\n[[Hidden2]]\n",
		"blank line inside":             "- item\n  ```\n  [[Hidden]]\n\n  [[Hidden2]]\n  ```\n[[Shown]]\n",
		"ordered item":                  "1. item\n   ~~~\n   [[Hidden]]\n[[Shown]]\n",
		"item that starts with a quote": "- > quote\n  ```\n  [[Hidden]]\n[[Shown]]\n",
		"tab indented":                  "- item\n\t```\n\t[[Hidden]]\n[[Shown]]\n",
	})
}

func TestAListItemFirstLineOpensAFenceOrAThematicBreak(t *testing.T) {
	checkLinksOutsideFences(t, map[string]string{
		"backticks":                      "- ```\n  [[Hidden]]\n  ```\n[[Shown]]\n",
		"tildes":                         "- ~~~\n  [[Hidden]]\n  ~~~\n[[Shown]]\n",
		"info string":                    "- ```go\n  [[Hidden]]\n  ```\n[[Shown]]\n",
		"ordered item":                   "1. ```\n   [[Hidden]]\n   ```\n[[Shown]]\n",
		"nested item":                    "- - ```\n    [[Hidden]]\n    ```\n  [[Shown]]\n",
		"four spaces after the marker":   "-    ```\n     [[Hidden]]\n     ```\n[[Shown]]\n",
		"five spaces after the marker":   "-     ```\n  [[Shown]]\n",
		"unclosed":                       "- ```\n  [[Hidden]]\n[[Shown]]\n",
		"blank line inside":              "- ```\n  [[Hidden]]\n\n  [[Hidden2]]\n  ```\n  [[Shown]]\n",
		"backtick in the info string":    "- ``` a`b\n  [[Shown]]\n",
		"dashed break":                   "- - -\n    ```\n[[Shown]]\n",
		"dashed break, indented code":    "- - -\n    ```\n    [[Shown]]\n",
		"starred break":                  "* * *\n    ```\n    [[Shown]]\n",
		"spaced break":                   "-  -  -  -\n    ```\n    [[Shown]]\n",
		"break in an item":               "- * * *\n      ```\n      [[Shown]]\n",
		"fence after a break in an item": "- * * *\n  ```\n  [[Hidden]]\n",
		"two dashes":                     "- -\n    ```\n    [[Hidden]]\n",
	})
}

func TestAnUnindentedLineAfterAListItemHTMLBlockClosesTheItem(t *testing.T) {
	checkLinksOutsideFences(t, map[string]string{
		"comment, link after a blank line":   "- <!--\n  comment\n  -->\nOutside paragraph\n\n    ```\n\n[[Shown]]\n",
		"comment":                            "- <!--\n  comment\n  -->\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"comment closed on the next line":    "- <!--\n  -->\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"comment in a later block":           "- a\n\n  <!--\n  comment\n  -->\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"pre":                                "- <pre>\n  text\n  </pre>\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"script":                             "- <script>\n  text\n  </script>\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"processing instruction":             "- <?php\n  text\n  ?>\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"declaration":                        "- <!DOCTYPE\n  html>\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"CDATA":                              "- <![CDATA[\n  text\n  ]]>\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"div":                                "- <div>\n  text\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"span":                               "- <span>\n  text\nOutside paragraph\n\n    ```\n    [[Shown]]\n",
		"paragraph after a one-line comment": "- <!-- c -->\n  text\nOutside paragraph\n\n    ```\n    [[Hidden]]\n",
		"paragraph after a comment":          "- <!--\n  -->\n  text\nOutside paragraph\n\n    ```\n    [[Hidden]]\n",
		"paragraph after a div":              "- <div>\n  text\n\n  para\nOutside paragraph\n\n    ```\n    [[Hidden]]\n",
	})
}

func TestAFenceInsideABlockQuoteClosesWhenTheQuoteCloses(t *testing.T) {
	checkLinksOutsideFences(t, map[string]string{
		"fence":                         "> ```\n> [[Hidden]]\n> ```\n[[Shown]]\n",
		"tildes":                        "> ~~~\n> [[Hidden]]\n> ~~~\n> [[Shown]]\n",
		"no space after the marker":     ">```\n>[[Hidden]]\n>```\n[[Shown]]\n",
		"tab after the marker":          ">\t```\n>\t[[Hidden]]\n>\t```\n[[Shown]]\n",
		"indented marker":               "   > ```\n   > [[Hidden]]\n   > ```\n[[Shown]]\n",
		"after a quote paragraph":       "> text\n> ```\n> [[Hidden]]\n> ```\n> [[Shown]]\n",
		"nested quote":                  "> > ```\n> > [[Hidden]]\n> > ```\n> [[Shown]]\n",
		"three quotes deep":             "> > > ```\n> > > [[Hidden]]\n> > > ```\n[[Shown]]\n",
		"unclosed, quote ends":          "> ```\n> [[Hidden]]\n[[Shown]]\n",
		"unclosed, blank line":          "> ```\n> [[Hidden]]\n\n[[Shown]]\n",
		"unclosed, inner quote ends":    "> > ```\n> > [[Hidden]]\n> [[Shown]]\n",
		"fence marker of the parent":    "> ```\n> [[Hidden]]\n```\n[[Hidden2]]\n",
		"four spaces after the marker":  ">     ```\n>     [[Shown]]\n",
		"list item in a quote":          "> - item\n>   ```\n>   [[Hidden]]\n>   ```\n> [[Shown]]\n",
		"item first line in a quote":    "> - ```\n>   [[Hidden]]\n>   ```\n> [[Shown]]\n",
		"item in a quote ends":          "> - item\n>   ```\n>   [[Hidden]]\n> [[Shown]]\n",
		"item in a quote, blank line":   "> - item\n>\n>   ```\n>   [[Hidden]]\n>\n>   [[Hidden2]]\n> [[Shown]]\n",
		"quote in an item":              "- > ```\n  > [[Hidden]]\n  > ```\n  [[Shown]]\n",
		"quote in an item ends":         "- > ```\n  > [[Hidden]]\n[[Shown]]\n",
		"quote in an item, lazy marker": "- > ```\n> [[Shown]]\n",
	})
}

func TestAFenceIsClosedByTheMarksThatOpenedIt(t *testing.T) {
	for name, cross := range map[string]func(*Fence, string) bool{
		"text":  (*Fence).IsCrossedBy,
		"bytes": func(f *Fence, line string) bool { return f.IsCrossedByBytes([]byte(line)) },
	} {
		t.Run(name, func(t *testing.T) {
			var f Fence
			if !cross(&f, "```") {
				t.Error("backticks did not open the fence")
			}
			if cross(&f, "~~~") || !f.IsInside() {
				t.Error("tildes closed a fence of backticks")
			}
			if !cross(&f, "```") || f.IsInside() {
				t.Error("backticks did not close the fence")
			}
		})
	}
}
