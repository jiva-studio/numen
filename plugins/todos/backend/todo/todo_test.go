package todo

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// shown is the part of a task a case states; the other fields are checked by the cases about them.
type shown struct {
	Line   int
	Status Status
	Raw    string
	Text   string
}

func show(tasks []Task) []shown {
	out := make([]shown, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, shown{Line: task.Line, Status: task.Status, Raw: task.Raw, Text: task.Text})
	}
	return out
}

func lines(text ...string) []byte { return []byte(strings.Join(text, "\n")) }

func parse(t *testing.T, raw []byte) []Task {
	t.Helper()
	tasks, err := ParseNote(raw)
	if err != nil {
		t.Fatalf("ParseNote: %v", err)
	}
	return tasks
}

func TestParseNoteReadsWhichLinesAreTasks(t *testing.T) {
	cases := []struct {
		name string
		note []byte
		want []shown
	}{
		{
			name: "a line with a dash and an empty box is an open task",
			note: lines("- [ ] buy milk"),
			want: []shown{{1, StatusOpen, "- [ ] buy milk", "buy milk"}},
		},
		{
			name: "star, plus, dot and parenthesis markers make tasks",
			note: lines("* [ ] a", "+ [ ] b", "1. [ ] c", "20) [ ] d"),
			want: []shown{
				{1, StatusOpen, "* [ ] a", "a"},
				{2, StatusOpen, "+ [ ] b", "b"},
				{3, StatusOpen, "1. [ ] c", "c"},
				{4, StatusOpen, "20) [ ] d", "d"},
			},
		},
		{
			name: "x and X are done and any other character is another status",
			note: lines("- [x] a", "- [X] b", "- [-] c", "- [/] d", "- [ ] e"),
			want: []shown{
				{1, StatusDone, "- [x] a", "a"},
				{2, StatusDone, "- [X] b", "b"},
				{3, StatusOther, "- [-] c", "c"},
				{4, StatusOther, "- [/] d", "d"},
				{5, StatusOpen, "- [ ] e", "e"},
			},
		},
		{
			name: "a box with no marker, no space, no character, two characters or no text is not a task",
			note: lines("[ ] a", "-[ ] b", "- [] c", "- [ab] d", "- [ ]", "- [ ]   ", "- [ ]e", "word - [ ] f", "1.[ ] g"),
			want: []shown{},
		},
		{
			name: "a line in a backtick fence or a tilde fence is not a task",
			note: lines("```", "- [ ] hidden", "```", "~~~", "- [ ] hidden too", "~~~", "- [ ] shown"),
			want: []shown{{7, StatusOpen, "- [ ] shown", "shown"}},
		},
		{
			name: "a line in an HTML comment is not a task, on one line or over several",
			note: lines("<!--", "- [ ] hidden", "-->", "<!-- - [ ] hidden too -->", "- [ ] shown"),
			want: []shown{{5, StatusOpen, "- [ ] shown", "shown"}},
		},
		{
			name: "a line in the frontmatter is not a task and the line numbers count it",
			note: lines("---", "summary: |", "  - [ ] hidden", "---", "- [ ] shown"),
			want: []shown{{5, StatusOpen, "- [ ] shown", "shown"}},
		},
		{
			name: "a task in a quote or a callout is found with its prefix in the raw line",
			note: lines("> - [ ] quoted", "> [!todo]", "> - [ ] in a callout", ">> - [ ] twice quoted"),
			want: []shown{
				{1, StatusOpen, "> - [ ] quoted", "quoted"},
				{3, StatusOpen, "> - [ ] in a callout", "in a callout"},
				{4, StatusOpen, ">> - [ ] twice quoted", "twice quoted"},
			},
		},
		{
			name: "a text with no list open and four spaces of indentation is a code block",
			note: lines("a paragraph", "", "    - [ ] code"),
			want: []shown{},
		},
		{
			name: "a line indented by four spaces below an open list item is a task",
			note: lines("- an item", "    - [ ] sub"),
			want: []shown{{2, StatusOpen, "    - [ ] sub", "sub"}},
		},
		{
			name: "a line without a final line break is a task",
			note: []byte("- [ ] last"),
			want: []shown{{1, StatusOpen, "- [ ] last", "last"}},
		},
		{
			name: "a line is not changed when it holds unknown words and pairs",
			note: lines("- [ ] x #tag https://a.example/c ^abc owner:me"),
			want: []shown{{1, StatusOpen, "- [ ] x #tag https://a.example/c ^abc owner:me", "x #tag https://a.example/c ^abc owner:me"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := show(parse(t, tc.note))
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("tasks = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseNoteFindsATaskAtAnyDepth(t *testing.T) {
	tasks := parse(t, lines(
		"- [ ] top",
		" - [ ] one space",
		"  - [ ] child",
		"    - [ ] grandchild",
		"      - [ ] great",
		"\t- [ ] tabbed",
		"\t - [ ] tab and space",
		"  \t- [ ] spaces and tab",
	))

	wantDepths := []int{0, 0, 1, 2, 3, 2, 2, 3}
	if len(tasks) != len(wantDepths) {
		t.Fatalf("got %d tasks, want %d", len(tasks), len(wantDepths))
	}
	for i, depth := range wantDepths {
		if tasks[i].Depth != depth {
			t.Errorf("line %d depth = %d, want %d", i+1, tasks[i].Depth, depth)
		}
	}
}

func TestParseNoteCountsLinesOfTheFileWhateverTheLineEnding(t *testing.T) {
	text := []string{"---", "title: Plan", "---", "", "- [ ] first", "- [x] second"}
	unix := parse(t, []byte(strings.Join(text, "\n")))
	windows := parse(t, []byte(strings.Join(text, "\r\n")))

	if got := show(unix); !reflect.DeepEqual(got, []shown{{5, StatusOpen, "- [ ] first", "first"}, {6, StatusDone, "- [x] second", "second"}}) {
		t.Errorf("LF note: tasks = %+v", got)
	}
	if !reflect.DeepEqual(show(unix), show(windows)) {
		t.Errorf("CRLF note: tasks = %+v, want the tasks of the LF note %+v", show(windows), show(unix))
	}
}

func TestParseNoteCountsLinesAfterAByteOrderMark(t *testing.T) {
	tasks := parse(t, []byte("\xef\xbb\xbf---\ntitle: x\n---\n- [ ] a"))

	if got := show(tasks); !reflect.DeepEqual(got, []shown{{4, StatusOpen, "- [ ] a", "a"}}) {
		t.Errorf("tasks = %+v", got)
	}
}

func TestParseNoteRefusesANoteWhoseFrontmatterIsNeverClosed(t *testing.T) {
	tasks, err := ParseNote(lines("---", "title: x", "- [ ] a"))

	if !errors.Is(err, ErrUnreadable) {
		t.Errorf("error = %v, want ErrUnreadable", err)
	}
	if len(tasks) != 0 {
		t.Errorf("tasks = %+v, want none", tasks)
	}
}

func TestParseNoteRefusesANoteWhoseFrontmatterIsNotAMapping(t *testing.T) {
	_, err := ParseNote(lines("---", "title: [unclosed", "---", "- [ ] a"))

	if !errors.Is(err, ErrUnreadable) {
		t.Errorf("error = %v, want ErrUnreadable", err)
	}
}

// fields is the part of a task the cases about fields state.
type fields struct {
	Text       string
	Priority   string
	Due        string
	DoneOn     string
	Recurrence string
	Projects   []string
	Contexts   []string
	Issues     []Issue
}

func readFields(t *testing.T, line string) fields {
	t.Helper()
	tasks := parse(t, []byte(line))
	if len(tasks) != 1 {
		t.Fatalf("%q: got %d tasks, want 1", line, len(tasks))
	}
	task := tasks[0]
	return fields{
		Text: task.Text, Priority: task.Priority, Due: task.Due, DoneOn: task.DoneOn, Recurrence: task.Recurrence,
		Projects: task.Projects, Contexts: task.Contexts, Issues: task.Issues,
	}
}

func TestParseNoteReadsFieldsInAnyOrderAndInTheMiddleOfTheText(t *testing.T) {
	cases := []struct {
		line string
		want fields
	}{
		{
			"- [ ] write report due:2026-11-20 +work @desk pri:B",
			fields{Text: "write report", Priority: "B", Due: "2026-11-20", Projects: []string{"work"}, Contexts: []string{"desk"}},
		},
		{
			"- [ ] @desk pri:B +work due:2026-11-20 write report",
			fields{Text: "write report", Priority: "B", Due: "2026-11-20", Projects: []string{"work"}, Contexts: []string{"desk"}},
		},
		{"- [ ] call due:2026-11-20 mom", fields{Text: "call mom", Due: "2026-11-20"}},
		{"- [x] file taxes done:2026-11-14", fields{Text: "file taxes", DoneOn: "2026-11-14"}},
		{"- [ ] water plants rec:1w", fields{Text: "water plants", Recurrence: "rec:1w"}},
		{"- [ ] pay rent rec:!2m due:2026-12-01", fields{Text: "pay rent", Recurrence: "rec:!2m", Due: "2026-12-01"}},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			if got := readFields(t, tc.line); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("fields = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseNoteReadsThePriorityOfALeadingLetterAndOfAField(t *testing.T) {
	cases := []struct {
		line     string
		priority string
		text     string
	}{
		{"- [ ] (A) first", "A", "first"},
		{"- [ ] second pri:C", "C", "second"},
		{"- [ ] (A) both pri:B", "A", "both"},
		{"- [ ] later (B) in the text", "", "later (B) in the text"},
		{"- [ ] (a) lower case", "", "(a) lower case"},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			got := readFields(t, tc.line)
			if got.Priority != tc.priority || got.Text != tc.text {
				t.Errorf("priority = %q, text = %q, want %q and %q", got.Priority, got.Text, tc.priority, tc.text)
			}
		})
	}
}

func TestParseNoteReadsProjectsAndContextsOnceAndNotAnEmailAddress(t *testing.T) {
	got := readFields(t, "- [ ] mail bob@host.example +home +errands +home @phone @phone")

	if !reflect.DeepEqual(got.Projects, []string{"home", "errands"}) || !reflect.DeepEqual(got.Contexts, []string{"phone"}) {
		t.Errorf("projects = %v, contexts = %v", got.Projects, got.Contexts)
	}
	if got.Text != "mail bob@host.example" {
		t.Errorf("text = %q", got.Text)
	}
}

func TestParseNoteReadsNoFieldInsideCodeALinkOrAWikilink(t *testing.T) {
	cases := []string{
		"- [ ] see `due:2026-11-20` for the date",
		"- [ ] see [[note due:2026-11-20]] for the date",
		"- [ ] see [the page](https://a.example/p?due:2026-11-20) for the date",
		"- [ ] see [due:2026-11-20](https://a.example/p) for the date",
	}
	for _, line := range cases {
		t.Run(line, func(t *testing.T) {
			got := readFields(t, line)
			if got.Due != "" || len(got.Issues) != 0 {
				t.Errorf("due = %q, issues = %v, want none", got.Due, got.Issues)
			}
			if want := strings.TrimPrefix(line, "- [ ] "); got.Text != want {
				t.Errorf("text = %q, want %q", got.Text, want)
			}
		})
	}
}

func TestParseNoteKeepsAnImpossibleOrMalformedFieldAsTextWithAnIssue(t *testing.T) {
	cases := []struct {
		line  string
		issue Issue
		text  string
	}{
		{"- [ ] pay due:2026-02-30", IssueInvalidDue, "pay due:2026-02-30"},
		{"- [ ] pay due:2027-02-29", IssueInvalidDue, "pay due:2027-02-29"},
		{"- [ ] pay due:2026-13-01", IssueInvalidDue, "pay due:2026-13-01"},
		{"- [x] pay done:2026-04-31", IssueInvalidDone, "pay done:2026-04-31"},
		{"- [ ] pay rec:2x", IssueInvalidRecurrence, "pay rec:2x"},
		{"- [ ] pay rec:0d", IssueInvalidRecurrence, "pay rec:0d"},
		{"- [ ] pay rec:1000d", IssueInvalidRecurrence, "pay rec:1000d"},
		{"- [ ] pay rec:!w", IssueInvalidRecurrence, "pay rec:!w"},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			got := readFields(t, tc.line)
			if !reflect.DeepEqual(got.Issues, []Issue{tc.issue}) {
				t.Errorf("issues = %v, want %v", got.Issues, tc.issue)
			}
			if got.Due != "" || got.DoneOn != "" || got.Recurrence != "" {
				t.Errorf("due = %q, doneOn = %q, recurrence = %q, want none", got.Due, got.DoneOn, got.Recurrence)
			}
			if got.Text != tc.text {
				t.Errorf("text = %q, want %q", got.Text, tc.text)
			}
		})
	}
}

func TestParseNoteReadsALeapDay(t *testing.T) {
	got := readFields(t, "- [ ] leap due:2028-02-29")

	if got.Due != "2028-02-29" || len(got.Issues) != 0 {
		t.Errorf("due = %q, issues = %v", got.Due, got.Issues)
	}
}

func TestParseNoteCountsOnlyTheFirstOccurrenceOfAField(t *testing.T) {
	got := readFields(t, "- [ ] x due:2026-11-20 due:2026-11-25")

	if got.Due != "2026-11-20" || got.Text != "x due:2026-11-25" {
		t.Errorf("due = %q, text = %q", got.Due, got.Text)
	}
}

func TestParseNoteKeepsTheRawLineUnchanged(t *testing.T) {
	line := "  >  - [ ]   (A)  keep   due:2026-11-20  spacing ^id-1"
	tasks := parse(t, []byte("> intro\n"+line+"\r\n"))

	if len(tasks) != 1 || tasks[0].Raw != line {
		t.Errorf("tasks = %+v, want one with raw %q", tasks, line)
	}
}

func TestParseNoteReadsTheSameTasksTwice(t *testing.T) {
	note := lines("---", "k: v", "---", "- [ ] a due:2026-11-20 +p @c", "- [x] b done:2026-11-14")

	if first, second := parse(t, note), parse(t, note); !reflect.DeepEqual(first, second) {
		t.Errorf("first = %+v, second = %+v", first, second)
	}
}

// A body made of plain task lines gives one task for each line, whatever the words are.
func FuzzParseNoteFindsEveryPlainTaskLine(f *testing.F) {
	f.Add(uint8(3), "milk eggs")
	f.Add(uint8(1), "a")
	f.Add(uint8(40), "x y z")
	f.Fuzz(func(t *testing.T, count uint8, words string) {
		word := strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' {
				return r
			}
			return -1
		}, words)
		if word == "" {
			return
		}
		var body []string
		for n := range int(count) {
			body = append(body, "- [ ] "+word+strings.Repeat("x", n%3))
		}
		tasks, err := ParseNote([]byte(strings.Join(body, "\n")))
		if err != nil {
			t.Fatal(err)
		}
		if len(tasks) != len(body) {
			t.Fatalf("got %d tasks, want %d", len(tasks), len(body))
		}
		for n, task := range tasks {
			if task.Line != n+1 || task.Raw != body[n] {
				t.Fatalf("task %d = line %d raw %q, want line %d raw %q", n, task.Line, task.Raw, n+1, body[n])
			}
		}
	})
}

// Any bytes give tasks whose line and raw text agree with the note, in the order of the lines.
func FuzzParseNoteReturnsTasksThatMatchTheirLines(f *testing.F) {
	f.Add([]byte("- [ ] a due:2026-02-30 rec:!1w +p @c (A)\n```\n- [x] b\n```\n> - [-] c\r\n"))
	f.Add([]byte("---\nk: v\n---\n<!-- - [ ] a -->\n- [ ] b"))
	f.Add([]byte("- [ ] a\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		tasks, err := ParseNote(raw)
		if err != nil {
			return
		}
		fileLines := strings.Split(string(raw), "\n")
		previous := 0
		for _, task := range tasks {
			if task.Line <= previous || task.Line > len(fileLines) {
				t.Fatalf("line %d out of order or out of range (%d lines)", task.Line, len(fileLines))
			}
			previous = task.Line
			if want := strings.TrimSuffix(fileLines[task.Line-1], "\r"); task.Raw != want {
				t.Fatalf("raw = %q, want the line %q", task.Raw, want)
			}
			if task.Text != strings.TrimSpace(task.Text) || task.Text == "" && task.Raw == "" {
				t.Fatalf("text = %q", task.Text)
			}
		}
	})
}

func proseLines(tasks []Task) []int {
	out := make([]int, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, task.ProseLine)
	}
	return out
}

func TestParseNoteCountsTheProseLineBelowTheFrontmatter(t *testing.T) {
	text := []string{"---", "title: Plan", "tags: [a]", "---", "", "intro", "- [ ] first", "- [x] second"}
	for name, raw := range map[string][]byte{
		"LF":   []byte(strings.Join(text, "\n")),
		"CRLF": []byte(strings.Join(text, "\r\n")),
		"BOM":  []byte("\xef\xbb\xbf" + strings.Join(text, "\n")),
	} {
		tasks := parse(t, raw)
		if got := proseLines(tasks); !reflect.DeepEqual(got, []int{3, 4}) {
			t.Errorf("%s note: prose lines = %v, want [3 4] for file lines %v", name, got, []int{tasks[0].Line, tasks[1].Line})
		}
		if tasks[0].Line != 7 || tasks[1].Line != 8 {
			t.Errorf("%s note: file lines = %d %d, want 7 8", name, tasks[0].Line, tasks[1].Line)
		}
	}
}

func TestParseNoteCountsTheProseLineAsTheLineOfANoteWithoutFrontmatter(t *testing.T) {
	tasks := parse(t, lines("intro", "- [ ] first", "- [ ] second"))

	if got := proseLines(tasks); !reflect.DeepEqual(got, []int{2, 3}) {
		t.Errorf("prose lines = %v, want the file lines [2 3]", got)
	}
}

func TestFrontmatterLinesCountsTheLinesAboveTheProse(t *testing.T) {
	cases := map[string]struct {
		raw  []byte
		want int
	}{
		"three lines":  {lines("---", "a: b", "---", "- [ ] x"), 3},
		"none":         {lines("- [ ] x"), 0},
		"byte order":   {[]byte("\xef\xbb\xbf---\na: b\n---\nx"), 3},
		"windows ends": {[]byte("---\r\na: b\r\n---\r\nx"), 3},
	}
	for name, tc := range cases {
		got, err := CountFrontmatterLines(tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("%s: FrontmatterLines = %d, %v, want %d", name, got, err, tc.want)
		}
	}
	if got, err := CountFrontmatterLines(lines("---", "a: b")); got != 0 || !errors.Is(err, ErrUnreadable) {
		t.Errorf("unclosed frontmatter: got %d, error = %v, want 0 and ErrUnreadable", got, err)
	}
	if got, err := CountFrontmatterLines(lines("---", "a: [unclosed", "---", "- [ ] x")); got != 0 || !errors.Is(err, ErrUnreadable) {
		t.Errorf("malformed frontmatter: got %d, error = %v, want 0 and ErrUnreadable", got, err)
	} else if unwrapped, ok := err.(interface{ Unwrap() []error }); !ok || len(unwrapped.Unwrap()) != 2 {
		t.Errorf("malformed frontmatter error %v does not wrap both ErrUnreadable and the parser error", err)
	}
}

func TestParseNoteHandlesByteOrderMarkPlacement(t *testing.T) {
	t.Run("BOM on first line without frontmatter is stripped for parsing and kept in Raw", func(t *testing.T) {
		raw := []byte("\xef\xbb\xbf- [ ] first")
		tasks := parse(t, raw)
		want := []shown{{1, StatusOpen, "\xef\xbb\xbf- [ ] first", "first"}}
		if got := show(tasks); !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %+v, want %+v", got, want)
		}
	})

	t.Run("BOM on a later line without frontmatter is not stripped", func(t *testing.T) {
		tasks := parse(t, []byte("intro\n\xef\xbb\xbf- [ ] second"))
		if len(tasks) != 0 {
			t.Errorf("tasks = %+v, want none", tasks)
		}
	})

	t.Run("BOM on first body line after frontmatter is not stripped", func(t *testing.T) {
		tasks := parse(t, []byte("---\nk: v\n---\n\xef\xbb\xbf- [ ] after"))
		if len(tasks) != 0 {
			t.Errorf("tasks = %+v, want none", tasks)
		}
	})
}

func TestParseNoteHandlesIndentationAndListContinuationBoundaries(t *testing.T) {
	cases := []struct {
		name string
		note []byte
		want []shown
	}{
		{
			name: "three spaces without an open list is still a task",
			note: lines("   - [ ] three spaces"),
			want: []shown{{1, StatusOpen, "   - [ ] three spaces", "three spaces"}},
		},
		{
			name: "a tab without an open list is a code block",
			note: lines("\t- [ ] tabbed code"),
			want: []shown{},
		},
		{
			name: "a blank line inside a list keeps the list open",
			note: lines("- an item", "", "    - [ ] sub"),
			want: []shown{{3, StatusOpen, "    - [ ] sub", "sub"}},
		},
		{
			name: "an unindented non-list line closes the list",
			note: lines("- an item", "paragraph", "    - [ ] code"),
			want: []shown{},
		},
		{
			name: "a one-space indented continuation keeps the list open",
			note: lines("- an item", " continuation", "    - [ ] sub"),
			want: []shown{{3, StatusOpen, "    - [ ] sub", "sub"}},
		},
		{
			name: "an HTML comment inside a list keeps the list open",
			note: lines("- an item", "<!-- comment -->", "    - [ ] sub"),
			want: []shown{{3, StatusOpen, "    - [ ] sub", "sub"}},
		},
		{
			name: "tab after checkbox separates task text",
			note: lines("- [ ]\tbuy milk"),
			want: []shown{{1, StatusOpen, "- [ ]\tbuy milk", "buy milk"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := show(parse(t, tc.note))
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("tasks = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseNoteHandlesNumberedAndMalformedMarkers(t *testing.T) {
	valid := lines("0. [ ] zero", "9. [ ] nine", "123456789. [ ] max digits")
	wantValid := []shown{
		{1, StatusOpen, "0. [ ] zero", "zero"},
		{2, StatusOpen, "9. [ ] nine", "nine"},
		{3, StatusOpen, "123456789. [ ] max digits", "max digits"},
	}
	if got := show(parse(t, valid)); !reflect.DeepEqual(got, wantValid) {
		t.Errorf("valid numbered markers = %+v, want %+v", got, wantValid)
	}

	invalid := lines(
		"1234567890. [ ] ten digits",
		"a1. [ ] letter prefix",
		"/. [ ] before zero",
		":. [ ] after nine",
		"123",
		"1 [ ] no punct",
		"1- [ ] wrong punct",
		"- [",
		"- []] text",
	)
	if got := parse(t, invalid); len(got) != 0 {
		t.Errorf("invalid markers = %+v, want none", got)
	}
}

func TestParseHelpersHandleDirectEdgeCases(t *testing.T) {
	if width, rest := splitIndent("   "); width != 3 || rest != "" {
		t.Errorf("splitIndent(spaces) = %d, %q, want 3, \"\"", width, rest)
	}
	if width, rest := splitIndent("\t  x"); width != 6 || rest != "x" {
		t.Errorf("splitIndent(tab+spaces) = %d, %q, want 6, \"x\"", width, rest)
	}
	if got := getMarkerLength(""); got != 0 {
		t.Errorf("getMarkerLength(empty) = %d, want 0", got)
	}
	if got := getMarkerLength(" [ ] x"); got != 0 {
		t.Errorf("getMarkerLength(leading space) = %d, want 0", got)
	}
	task, ok := readTask("[ ] buy milk", "- [ ] buy milk", 5, 2)
	if !ok || task.Line != 5 || task.ProseLine != 0 || task.Depth != 1 {
		t.Errorf("readTask = %+v, %v", task, ok)
	}
}

func TestParseNoteHandlesFieldBoundariesAndDuplicates(t *testing.T) {
	t.Run("tab-separated tokens and consecutive spaces", func(t *testing.T) {
		got := readFields(t, "- [ ] buy\tdue:2026-11-20  milk")
		if got.Due != "2026-11-20" || got.Text != "buy milk" {
			t.Errorf("fields = %+v, want due 2026-11-20 and text \"buy milk\"", got)
		}
	})

	t.Run("bare plus and at stay as text while single-char names are parsed", func(t *testing.T) {
		got := readFields(t, "- [ ] + @ +a @b")
		if got.Text != "+ @" || !reflect.DeepEqual(got.Projects, []string{"a"}) || !reflect.DeepEqual(got.Contexts, []string{"b"}) {
			t.Errorf("fields = %+v", got)
		}
	})

	t.Run("leading priority boundaries", func(t *testing.T) {
		cases := []struct {
			line     string
			priority string
			text     string
		}{
			{"- [ ] (A) min letter", "A", "min letter"},
			{"- [ ] (Z) max letter", "Z", "max letter"},
			{"- [ ] (@) before A", "", "(@) before A"},
			{"- [ ] ([) after Z", "", "([) after Z"},
			{"- [ ] (AB) too long", "", "(AB) too long"},
			{"- [ ] [A) wrong open", "", "[A) wrong open"},
			{"- [ ] (A] wrong close", "", "(A] wrong close"},
		}
		for _, tc := range cases {
			got := readFields(t, tc.line)
			if got.Priority != tc.priority || got.Text != tc.text {
				t.Errorf("%q: priority=%q text=%q, want %q %q", tc.line, got.Priority, got.Text, tc.priority, tc.text)
			}
		}
	})

	t.Run("priority field duplicates and invalid values", func(t *testing.T) {
		dup := readFields(t, "- [ ] task pri:A pri:B")
		if dup.Priority != "A" || dup.Text != "task pri:B" || len(dup.Issues) != 0 {
			t.Errorf("duplicate pri: = %+v", dup)
		}
		zPri := readFields(t, "- [ ] task pri:Z")
		if zPri.Priority != "Z" || zPri.Text != "task" || len(zPri.Issues) != 0 {
			t.Errorf("pri:Z = %+v", zPri)
		}
		for _, line := range []string{
			"- [ ] task pri:",
			"- [ ] task pri:AB",
			"- [ ] task pri:a",
			"- [ ] task pri:@",
			"- [ ] task pri:[",
		} {
			got := readFields(t, line)
			if got.Priority != "" || !reflect.DeepEqual(got.Issues, []Issue{IssueInvalidPriority}) {
				t.Errorf("%q: priority=%q issues=%v, want empty and [invalidPriority]", line, got.Priority, got.Issues)
			}
			if want := strings.TrimPrefix(line, "- [ ] "); got.Text != want {
				t.Errorf("%q: text=%q, want %q", line, got.Text, want)
			}
		}
	})

	t.Run("recurrence boundaries, duplicates, and invalid forms", func(t *testing.T) {
		dup := readFields(t, "- [ ] task rec:1w rec:2d")
		if dup.Recurrence != "rec:1w" || dup.Text != "task rec:2d" || len(dup.Issues) != 0 {
			t.Errorf("duplicate rec: = %+v", dup)
		}
		for _, tc := range []struct {
			line string
			want string
		}{
			{"- [ ] task rec:1d", "rec:1d"},
			{"- [ ] task rec:999d", "rec:999d"},
			{"- [ ] task rec:1y", "rec:1y"},
		} {
			got := readFields(t, tc.line)
			if got.Recurrence != tc.want || len(got.Issues) != 0 {
				t.Errorf("%q: rec=%q issues=%v, want %q", tc.line, got.Recurrence, got.Issues, tc.want)
			}
		}
		for _, line := range []string{
			"- [ ] task rec:",
			"- [ ] task rec:d",
			"- [ ] task rec:+1d",
			"- [ ] task rec:-1d",
			"- [ ] task rec:1ad",
			"- [ ] task rec:99999999999999999999d",
		} {
			got := readFields(t, line)
			if got.Recurrence != "" || !reflect.DeepEqual(got.Issues, []Issue{IssueInvalidRecurrence}) {
				t.Errorf("%q: rec=%q issues=%v, want empty and [invalidRecurrence]", line, got.Recurrence, got.Issues)
			}
		}
	})
}

func TestParseNoteMasksSpansWithInteriorFieldsAndUnclosedDelimiters(t *testing.T) {
	t.Run("fields inside spans are ignored while fields after spans are read", func(t *testing.T) {
		cases := []struct {
			line    string
			wantDue string
		}{
			{"- [ ] `x due:2026-11-20 y` due:2026-12-01", "2026-12-01"},
			{"- [ ] see ``a ` b ``` c due:2026-11-20 d`` due:2026-12-01", "2026-12-01"},
			{"- [ ] [[a due:2026-11-20 b]] due:2026-12-01", "2026-12-01"},
			{"- [ ] [a due:2026-11-20 b](https://a.example) due:2026-12-01", "2026-12-01"},
		}
		for _, tc := range cases {
			got := readFields(t, tc.line)
			if got.Due != tc.wantDue || len(got.Issues) != 0 {
				t.Errorf("%q: due=%q issues=%v, want %q", tc.line, got.Due, got.Issues, tc.wantDue)
			}
		}
	})

	t.Run("unclosed or broken spans do not mask following fields", func(t *testing.T) {
		cases := []string{
			"- [ ] see `unclosed due:2026-11-20",
			"- [ ] see [[unclosed due:2026-11-20",
			"- [ ] see [unclosed due:2026-11-20",
			"- [ ] see [not a link] due:2026-11-20",
			"- [ ] see [no close](url due:2026-11-20",
		}
		for _, line := range cases {
			got := readFields(t, line)
			if got.Due != "2026-11-20" {
				t.Errorf("%q: due=%q, want 2026-11-20", line, got.Due)
			}
		}
	})

	t.Run("bracket at end of line does not panic", func(t *testing.T) {
		got := readFields(t, "- [ ] due:2026-11-20 [end]")
		if got.Due != "2026-11-20" || got.Text != "[end]" {
			t.Errorf("fields = %+v", got)
		}
	})
}

func TestLineFieldHelpersExactBoundaries(t *testing.T) {
	if got := splitTokens(" a  b\tc"); !reflect.DeepEqual(got, []token{
		{text: "a", start: 1},
		{text: "b", start: 4},
		{text: "c", start: 6},
	}) {
		t.Errorf("splitTokens = %+v", got)
	}
	if got := splitTokens("   "); len(got) != 0 {
		t.Errorf("splitTokens(spaces) = %+v, want empty", got)
	}

	if got := findCodeEnd("``a`b```c``d", 0); got != 11 {
		t.Errorf("findCodeEnd(nested) = %d, want 11", got)
	}
	if got := findCodeEnd("`unclosed", 0); got != 0 {
		t.Errorf("findCodeEnd(unclosed) = %d, want 0", got)
	}
	if got := findCodeEnd("x`a`", 1); got != 4 {
		t.Errorf("findCodeEnd(offset 1) = %d, want 4", got)
	}
	if got := findCodeEnd("x`a", 1); got != 1 {
		t.Errorf("findCodeEnd(unclosed offset 1) = %d, want 1", got)
	}

	if got := linkEnd("x[a](b)c", 1); got != 7 {
		t.Errorf("linkEnd(valid) = %d, want 7", got)
	}
	if got := linkEnd("x[a]", 1); got != 1 {
		t.Errorf("linkEnd(ends at bracket) = %d, want 1", got)
	}
	if got := linkEnd("x[a] b", 1); got != 1 {
		t.Errorf("linkEnd(space after bracket) = %d, want 1", got)
	}
	if got := linkEnd("x[a](b", 1); got != 1 {
		t.Errorf("linkEnd(unclosed paren) = %d, want 1", got)
	}
	if got := linkEnd("x[a", 1); got != 1 {
		t.Errorf("linkEnd(unclosed bracket) = %d, want 1", got)
	}

	if got := findSpanEnd("x[[a]]y", 1); got != 6 {
		t.Errorf("findSpanEnd(wikilink) = %d, want 6", got)
	}
	if got := findSpanEnd("x[[a", 1); got != 1 {
		t.Errorf("findSpanEnd(unclosed wikilink) = %d, want 1", got)
	}
	if got := findSpanEnd("x[a](b)", 1); got != 7 {
		t.Errorf("findSpanEnd(link) = %d, want 7", got)
	}
	if got := findSpanEnd("xyz", 1); got != 1 {
		t.Errorf("findSpanEnd(plain) = %d, want 1", got)
	}

	masked := maskSpans("`a`b")
	wantMasked := []bool{true, true, true, false, false}
	if !reflect.DeepEqual(masked, wantMasked) {
		t.Errorf("maskSpans = %v, want %v", masked, wantMasked)
	}
}

func TestTaskIsSameComparesEveryField(t *testing.T) {
	base := Task{Path: "a.md", Line: 3, Text: "x", Projects: []string{"p"}, Issues: []Issue{IssueInvalidDue}}
	same := base
	same.Contexts = []string{}
	if !base.IsSame(same) {
		t.Error("tasks with the same fields and an empty list for a missing one differ")
	}
	for name, change := range map[string]func(*Task){
		"line":     func(c *Task) { c.Line = 4 },
		"text":     func(c *Task) { c.Text = "y" },
		"projects": func(c *Task) { c.Projects = []string{"q"} },
		"issues":   func(c *Task) { c.Issues = nil },
		"depth":    func(c *Task) { c.Depth = 1 },
	} {
		other := base
		change(&other)
		if base.IsSame(other) {
			t.Errorf("tasks that differ in %s are the same", name)
		}
	}
}
