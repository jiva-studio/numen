package server

import (
	"flag"
	"os"
	"testing"
)

func setArgs(t *testing.T, args ...string) {
	t.Helper()
	previousFlags, previousArgs := flag.CommandLine, os.Args
	t.Cleanup(func() { flag.CommandLine, os.Args = previousFlags, previousArgs })
	flag.CommandLine = flag.NewFlagSet("test", flag.ContinueOnError)
	os.Args = append([]string{"test"}, args...)
}

func TestParseDefaultFlags_ReadsThePortOfTheFlagOrTheEnvironment(t *testing.T) {
	for name, tc := range map[string]struct {
		args        []string
		environment string
		isParsed    bool
		want        int
	}{
		"the flag":                            {args: []string{"-port=6123"}, want: 6123},
		"no flag and no variable":             {want: 0},
		"the variable, with the flags parsed": {environment: "7234", isParsed: true, want: 7234},
	} {
		t.Run(name, func(t *testing.T) {
			setArgs(t, tc.args...)
			t.Setenv("NUMEN_PLUGIN_PORT", tc.environment)
			if tc.isParsed {
				if err := flag.CommandLine.Parse(nil); err != nil {
					t.Fatal(err)
				}
			}

			if got := parseDefaultFlags(); got != tc.want {
				t.Errorf("parseDefaultFlags() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestReadEnvPort_ReturnsZeroForAValueThatIsNoPort(t *testing.T) {
	for _, value := range []string{"not-a-number", "99999999999999999999"} {
		t.Setenv("NUMEN_PLUGIN_PORT", value)
		if got := readEnvPort(); got != 0 {
			t.Errorf("readEnvPort() with %q = %d, want 0", value, got)
		}
	}
}

func TestReadFlagPort_ReturnsZeroForATextFlagOutOfRange(t *testing.T) {
	setArgs(t, "-port=99999999999999999999")
	flag.CommandLine.String("port", "", "port as text")

	if got := readFlagPort(); got != 0 {
		t.Errorf("readFlagPort() = %d, want 0", got)
	}
}
