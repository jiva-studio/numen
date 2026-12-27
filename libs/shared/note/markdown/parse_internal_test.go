package markdown

import "testing"

func TestSplitFrontmatterReturnsTheWholeTextWithoutAClosedBlock(t *testing.T) {
	for name, text := range map[string]string{
		"one line without a break": "no-newline",
		"no delimiter":             "plain\nworld",
		"no closing delimiter":     "---\na: 1\nunterminated",
	} {
		t.Run(name, func(t *testing.T) {
			if fm, body, ok := splitFrontmatter([]byte(text)); ok || fm != nil || string(body) != text {
				t.Errorf("splitFrontmatter(%q) = %q, %q, %v", text, fm, body, ok)
			}
		})
	}
}

func TestSplitFrontmatterReadsABlankLineAsTheBlock(t *testing.T) {
	if fm, body, ok := splitFrontmatter([]byte("---\n\n---\nbody")); !ok || string(fm) != "\n" || string(body) != "body" {
		t.Errorf("splitFrontmatter = %q, %q, %v", fm, body, ok)
	}
}

func TestAFrontmatterDelimiterIsThreeDashes(t *testing.T) {
	for _, line := range []string{"x--", "-x-", "--x", "--", "----"} {
		if isFrontmatterDelimiter([]byte(line)) {
			t.Errorf("isFrontmatterDelimiter(%q) = true", line)
		}
	}
	if !isFrontmatterDelimiter([]byte("---")) {
		t.Error("isFrontmatterDelimiter(---) = false")
	}
}

func TestFindHeadingsReturnsTheLineAndTheOffset(t *testing.T) {
	hs := findHeadings([]byte("# One\n# Two"))
	if len(hs) != 2 || hs[0].Line != 0 || hs[1].Line != 1 || hs[1].Offset != 6 {
		t.Errorf("findHeadings = %+v", hs)
	}
}

func TestParseHeadingRejectsALineThatIsNoHeading(t *testing.T) {
	for _, line := range []string{"", "plain", "#", "###", "####### Seven", "#NoSpace", "#a ", "# ", "#   \t  "} {
		if level, heading, ok := parseHeading(line); ok || level != 0 || heading != "" {
			t.Errorf("parseHeading(%q) = %d, %q, %v, want 0, empty and false", line, level, heading, ok)
		}
	}
}

func TestParseHeadingReadsTheLevelAndTheText(t *testing.T) {
	for _, c := range []struct {
		line  string
		level int
		want  string
	}{
		{"###### Six", 6, "Six"},
		{"#\tTab", 1, "Tab"},
		{"# x", 1, "x"},
	} {
		if level, heading, ok := parseHeading(c.line); !ok || level != c.level || heading != c.want {
			t.Errorf("parseHeading(%q) = %d, %q, %v, want %d, %q", c.line, level, heading, ok, c.level, c.want)
		}
	}
}

func TestTrimClosingMarksRemovesTheMarksAfterASpace(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"Title ## ", "Title"},
		{"###", "#"},
	} {
		if got := trimClosingMarks(c.text); got != c.want {
			t.Errorf("trimClosingMarks(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}
