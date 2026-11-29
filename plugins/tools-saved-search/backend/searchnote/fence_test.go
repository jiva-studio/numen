package searchnote

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func readNote(raw string) (Definition, []Problem) {
	return Read(domain.FileStat{Path: "Harbor/Storms.md"}, []byte(raw))
}

func TestReadAllowsThreeSpaceIndentAndRejectsFourSpaceIndent(t *testing.T) {
	threeSpaces := "---\ntype: search\n---\n   ```numen-query\nwords(\"gale\")\n   ```\n"
	definition, problems := readNote(threeSpaces)
	if len(problems) != 0 || definition.Query != `words("gale")` {
		t.Errorf("three-space indent: definition = %+v, problems = %+v, want query", definition, problems)
	}

	fourSpaces := "---\ntype: search\n---\n    ```numen-query\nwords(\"gale\")\n    ```\n"
	_, problems = readNote(fourSpaces)
	if len(problems) != 1 || problems[0].Message != "the note has no numen-query block" {
		t.Errorf("four-space indent: problems = %+v, want missing block", problems)
	}
}

func TestReadHandlesBodyWithoutTrailingNewline(t *testing.T) {
	raw := "---\ntype: search\n---\n```numen-query\nwords(\"gale\")\n```"

	definition, problems := readNote(raw)

	if len(problems) != 0 || definition.Query != `words("gale")` {
		t.Errorf("definition = %+v, problems = %+v, want query without trailing newline", definition, problems)
	}
}

func TestReadRejectsNonFenceMarksAndShortFences(t *testing.T) {
	cases := map[string]string{
		"three dashes":  "---\ntype: search\n---\n---numen-query\nwords(\"gale\")\n---\n",
		"two backticks": "---\ntype: search\n---\n``numen-query\nwords(\"gale\")\n``\n",
		"single char":   "---\ntype: search\n---\nx\n`\n```numen-query\nwords(\"gale\")\n```\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			definition, problems := readNote(raw)
			if name == "single char" {
				if len(problems) != 0 || definition.Query != `words("gale")` {
					t.Errorf("definition = %+v, problems = %+v, want query after single-char prose", definition, problems)
				}
				return
			}
			if len(problems) != 1 || problems[0].Message != "the note has no numen-query block" {
				t.Errorf("problems = %+v, want missing block", problems)
			}
		})
	}
}

func TestReadHandlesBackticksInInfoStrings(t *testing.T) {
	backtickInfo := "---\ntype: search\n---\n```bad`info\n```numen-query\nwords(\"gale\")\n```\n"
	definition, problems := readNote(backtickInfo)
	if len(problems) != 0 || definition.Query != `words("gale")` {
		t.Errorf("backtick info: definition = %+v, problems = %+v, want query after rejected backtick fence", definition, problems)
	}

	tildeInfo := "---\ntype: search\n---\n~~~bad`info\n```numen-query\nwords(\"gale\")\n```\n~~~\n"
	_, problems = readNote(tildeInfo)
	if len(problems) != 1 || problems[0].Message != "the note has no numen-query block" {
		t.Errorf("tilde info: problems = %+v, want query inside tilde fence ignored", problems)
	}
}

func TestReadRequiresMatchingClosingMarkAndEmptyClosingInfo(t *testing.T) {
	raw := "---\ntype: search\n---\n~~~~numen-query\nwords(\"gale\")\n````\n~~~~not-closing\nwords(\"tide\")\n~~~~\n"

	definition, problems := readNote(raw)

	want := "words(\"gale\")\n````\n~~~~not-closing\nwords(\"tide\")"
	if len(problems) != 0 || definition.Query != want {
		t.Errorf("definition = %+v, problems = %+v, want %q", definition, problems, want)
	}
}

func TestReadFenceReturnsZeroStructWhenRejected(t *testing.T) {
	for _, text := range []string{"    ```numen-query", "", "plain", "``numen-query", "```a`b"} {
		got, ok := readFence(text)
		if ok || got != (fence{}) {
			t.Errorf("readFence(%q) = (%+v, %v), want zero fence and false", text, got, ok)
		}
	}
}

func TestFindBlocksUnclosedClosingLine(t *testing.T) {
	blocks := findBlocks(splitLines("```numen-query\nwords(\"gale\")\n"))
	if len(blocks) != 1 || blocks[0].isClosed || blocks[0].closing != (line{}) {
		t.Errorf("blocks = %+v, want one unclosed block with zero closing line", blocks)
	}
}
