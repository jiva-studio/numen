package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	timeImports   = "\t\"testing\"\n\t\"time\""
	bubbleImports = "\t\"testing\"\n\t\"testing/synctest\"\n\t\"time\""
)

func goTest(imports, body string) string {
	return "package shop_test\n\nimport (\n" + imports + "\n)\n\nfunc TestBasket(t *testing.T) {\n" + body + "\n}\n"
}

func getLines(t *testing.T, src string) []int {
	t.Helper()
	found, err := Check("basket_test.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	lines := []int{}
	for _, one := range found {
		lines = append(lines, one.Line)
	}
	return lines
}

func TestCheck(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []int
	}{
		{"time.Sleep", goTest(timeImports, "\ttime.Sleep(50 * time.Millisecond)"), []int{9}},
		{"time.Sleep under another name", goTest("\t\"testing\"\n\tclock \"time\"", "\tclock.Sleep(clock.Second)"), []int{9}},
		{"time.Sleep in a helper", "package shop\n\nimport \"time\"\n\nfunc wait() { time.Sleep(time.Second) }\n", []int{5}},
		{"time.Sleep with one type error", "package shop\n\nimport \"time\"\n\nfunc wait() { time.Sleep(1) }\n", []int{5}},
		{"a bare receive from time.After", goTest(timeImports, "\t<-time.After(time.Second)\n\tif true { <-time.After(time.Second) }"), []int{9, 10}},
		{"a bare receive after a label", goTest(timeImports, "wait:\n\t<-time.After(time.Second)\n\tgoto wait"), []int{10}},
		{"the failure timeout of a select", goTest(timeImports, "\tselect {\n\tcase <-done:\n"+
			"\tcase <-time.After(5 * time.Second):\n\t\tt.Fatal(\"the basket was never paid\")\n\t}"), []int{}},
		{"a bare receive from a channel", goTest(timeImports, "\tdone := make(chan struct{})\n\tclose(done)\n\t<-done"), []int{}},
		{"a call of a local function", goTest(timeImports, "\twait := func() {}\n\twait()"), []int{}},
		{"a method of a returned value", goTest(timeImports, "\tt.Context().Done()"), []int{}},
		{"a unary expression that is no receive", goTest(timeImports, "\t-time.After(time.Second)"), []int{}},
		{"a bare receive in the body of a select case", goTest(timeImports, "\tselect {\n\tcase <-done:\n"+
			"\t\t<-time.After(time.Second)\n\t}"), []int{11}},
		{"a received value", goTest(timeImports, "\tfired := <-time.After(time.Second)\n\t_ = fired"), []int{}},
		{"a bubble and a sleep after it", goTest(bubbleImports, "\tsynctest.Test(t, func(t *testing.T) {\n\t\ttime.Sleep(time.Hour)\n"+
			"\t\tsynctest.Wait()\n\t})\n\ttime.Sleep(time.Second)"), []int{14}},
		{"a bubble under another name", goTest("\t\"testing\"\n\tbubble \"testing/synctest\"\n\t\"time\"", "\tbubble.Run(func() { time.Sleep(time.Hour) })"), []int{}},
		{"a test function made outside the bubble", goTest(bubbleImports, "\tsynctest.Test(t, func() func(*testing.T) {\n"+
			"\t\ttime.Sleep(time.Second)\n\t\treturn nil\n\t}())"), []int{11}},
		{"a test function made inside the bubble", goTest(bubbleImports, "\tsynctest.Test(t, func(t *testing.T) {\n"+
			"\t\tsynctest.Test(t, func() func(*testing.T) {\n\t\t\ttime.Sleep(time.Second)\n\t\t\treturn nil\n\t\t}())\n\t})"), []int{}},
		{"a function value given to a bubble", goTest(bubbleImports, "\twait := func(t *testing.T) { time.Sleep(time.Hour) }\n\tsynctest.Test(t, wait)"), []int{10}},
		{"synctest of another package", goTest("\t\"testing\"\n\t\"time\"\n\t\"example.com/shop/testsupport/synctest\"",
			"\tsynctest.Test(t, func(t *testing.T) {\n\t\ttime.Sleep(time.Hour)\n\t})"), []int{11}},
		{"comments and strings", goTest(timeImports, "\t// time.Sleep(time.Second) waits too long\n"+
			"\tsource := `time.Sleep(time.Second) )`\n\tnote := \"time.Sleep(1)\"\n\t_, _ = source, note"), []int{}},
		{"a variable that covers the package", goTest(timeImports, "\ttime := struct{ Sleep func(int) }{}\n\ttime.Sleep(1)"), []int{}},
		{"no import of time", goTest("\t\"testing\"", "\tclock.Sleep(1)"), []int{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := getLines(t, tc.src); !slices.Equal(got, tc.want) {
				t.Fatalf("lines = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheckReturnsTheParseError(t *testing.T) {
	if _, err := Check("basket_test.go", []byte("package shop\n\nfunc {")); err == nil {
		t.Fatal("err = nil, want the parse error")
	}
}

func writeTest(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "basket_test.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMainPassesCleanTests(t *testing.T) {
	clean := writeTest(t, goTest(timeImports, "\tt.Log(time.Second)"))
	stdin, err := os.CreateTemp(t.TempDir(), "paths")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.WriteString("  " + clean + "  \n" + filepath.Join(filepath.Dir(clean), "basket.go") + "\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.CreateTemp(t.TempDir(), "report")
	if err != nil {
		t.Fatal(err)
	}
	originalStdin, originalStdout := os.Stdin, os.Stdout
	t.Cleanup(func() { os.Stdin, os.Stdout = originalStdin, originalStdout })
	os.Stdin, os.Stdout = stdin, stdout
	main()
	report, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 0 {
		t.Fatalf("report = %q, want none", report)
	}
}

// runMain runs main in a child process of the test binary, with the paths on its standard input.
func runMain(t *testing.T, test string, paths ...string) (stdout, stderr string, code int) {
	t.Helper()
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+test+"$")
	command.Env = append(os.Environ(), "NO_SLEEP_RUN_MAIN=1")
	command.Stdin = strings.NewReader(strings.Join(paths, "\n") + "\n")
	var out, errs bytes.Buffer
	command.Stdout, command.Stderr = &out, &errs
	err := command.Run()
	if exit, isExit := errors.AsType[*exec.ExitError](err); isExit {
		return out.String(), errs.String(), exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.String(), errs.String(), 0
}

func TestMainReportsATimedWait(t *testing.T) {
	if os.Getenv("NO_SLEEP_RUN_MAIN") == "1" {
		main()
		return
	}
	clean := writeTest(t, goTest(timeImports, "\tt.Log(time.Second)"))
	sleeping := writeTest(t, goTest(timeImports, "\tt.Log(\"paid\")\n\t<-time.After(time.Second)"))
	notTest := filepath.Join(filepath.Dir(sleeping), "basket.go")
	stdout, stderr, code := runMain(t, "TestMainReportsATimedWait", notTest, clean, sleeping)
	want := sleeping + ":10: " + message + "\n"
	if code != 1 || stdout != want {
		t.Fatalf("exit %d, stdout %q (stderr %q), want exit 1, stdout %q", code, stdout, stderr, want)
	}
}

func TestMainFailsOnAMissingTest(t *testing.T) {
	if os.Getenv("NO_SLEEP_RUN_MAIN") == "1" {
		main()
		return
	}
	missing := filepath.Join(t.TempDir(), "basket_test.go")
	_, readErr := os.ReadFile(missing)
	if readErr == nil {
		t.Fatalf("%s exists", missing)
	}
	stdout, stderr, code := runMain(t, "TestMainFailsOnAMissingTest", missing)
	want := missing + ": " + readErr.Error() + "\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Fatalf("exit %d, stdout %q, stderr %q, want exit 2, stderr %q", code, stdout, stderr, want)
	}
}

func TestMainFailsOnATestThatDoesNotParse(t *testing.T) {
	if os.Getenv("NO_SLEEP_RUN_MAIN") == "1" {
		main()
		return
	}
	broken := writeTest(t, "package shop\n\nfunc {")
	sleeping := writeTest(t, goTest(timeImports, "\ttime.Sleep(time.Second)"))
	stdout, stderr, code := runMain(t, "TestMainFailsOnATestThatDoesNotParse", broken, sleeping)
	if code != 2 || stdout != "" || !strings.HasPrefix(stderr, broken+": ") {
		t.Fatalf("exit %d, stdout %q, stderr %q, want exit 2 and the error of %s", code, stdout, stderr, broken)
	}
}

func TestMainFailsWhenTheReportCannotBeWritten(t *testing.T) {
	if os.Getenv("NO_SLEEP_RUN_MAIN") == "1" {
		closed, err := os.CreateTemp(t.TempDir(), "report")
		if err != nil {
			t.Fatal(err)
		}
		if err := closed.Close(); err != nil {
			t.Fatal(err)
		}
		os.Stdout = closed
		main()
		return
	}
	clean := writeTest(t, goTest(timeImports, "\tt.Log(time.Second)"))
	_, stderr, code := runMain(t, "TestMainFailsWhenTheReportCannotBeWritten", clean)
	if code != 2 {
		t.Fatalf("exit %d (stderr %q), want exit 2", code, stderr)
	}
}
