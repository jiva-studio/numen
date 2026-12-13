package main

import (
	"slices"
	"testing"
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
		{"time.Sleep", goTest("\t\"testing\"\n\t\"time\"", "\ttime.Sleep(50 * time.Millisecond)"), []int{9}},
		{"time.Sleep under another name", goTest("\t\"testing\"\n\tclock \"time\"", "\tclock.Sleep(clock.Second)"), []int{9}},
		{"time.Sleep in a helper", "package shop\n\nimport \"time\"\n\nfunc wait() { time.Sleep(time.Second) }\n", []int{5}},
		{"a bare receive from time.After", goTest("\t\"testing\"\n\t\"time\"", "\t<-time.After(time.Second)\n\tif true { <-time.After(time.Second) }"), []int{9, 10}},
		{"a bare receive after a label", goTest("\t\"testing\"\n\t\"time\"", "wait:\n\t<-time.After(time.Second)\n\tgoto wait"), []int{10}},
		{"the failure timeout of a select", goTest("\t\"testing\"\n\t\"time\"", "\tselect {\n\tcase <-done:\n\tcase <-time.After(5 * time.Second):\n\t\tt.Fatal(\"the basket was never paid\")\n\t}"), []int{}},
		{"a received value", goTest("\t\"testing\"\n\t\"time\"", "\tfired := <-time.After(time.Second)\n\t_ = fired"), []int{}},
		{"a bubble and a sleep after it", goTest("\t\"testing\"\n\t\"testing/synctest\"\n\t\"time\"", "\tsynctest.Test(t, func(t *testing.T) {\n\t\ttime.Sleep(time.Hour)\n\t\tsynctest.Wait()\n\t})\n\ttime.Sleep(time.Second)"), []int{14}},
		{"a bubble under another name", goTest("\t\"testing\"\n\tbubble \"testing/synctest\"\n\t\"time\"", "\tbubble.Run(func() { time.Sleep(time.Hour) })"), []int{}},
		{"a function value given to a bubble", goTest("\t\"testing\"\n\t\"testing/synctest\"\n\t\"time\"", "\twait := func(t *testing.T) { time.Sleep(time.Hour) }\n\tsynctest.Test(t, wait)"), []int{10}},
		{"synctest of another package", goTest("\t\"testing\"\n\t\"time\"\n\t\"example.com/shop/testsupport/synctest\"", "\tsynctest.Test(t, func(t *testing.T) {\n\t\ttime.Sleep(time.Hour)\n\t})"), []int{11}},
		{"comments and strings", goTest("\t\"testing\"\n\t\"time\"", "\t// time.Sleep(time.Second) waits too long\n\tsource := `time.Sleep(time.Second) )`\n\tnote := \"time.Sleep(1)\"\n\t_, _ = source, note"), []int{}},
		{"a variable that covers the package", goTest("\t\"testing\"\n\t\"time\"", "\ttime := struct{ Sleep func(int) }{}\n\ttime.Sleep(1)"), []int{}},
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
