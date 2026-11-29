package main

import (
	"strings"
	"testing"
)

func TestGetTargetCount(t *testing.T) {
	cases := []struct{ assigned, running, max, want int }{
		{0, 0, 2, 0},
		{1, 0, 2, 1},
		{5, 0, 2, 2},
		{5, 2, 2, 0},
		{1, 3, 2, 0},
		{3, 1, 4, 2},
	}
	for _, c := range cases {
		if got := getTargetCount(c.assigned, c.running, c.max); got != c.want {
			t.Errorf("assigned %d running %d max %d: got %d, want %d", c.assigned, c.running, c.max, got, c.want)
		}
	}
}

func TestWindowsLauncherReadsAndRemovesTheConfiguration(t *testing.T) {
	script := WindowsGuest{RunnerDir: `C:\actions-runner`, Home: `C:\Users\admin`, User: "admin"}.getLauncherScript()
	for _, want := range []string{
		`ACTIONS_RUNNER_INPUT_JITCONFIG`,
		`Remove-Item -Force 'C:\Users\admin\jit.txt'`,
		`& 'C:\actions-runner\run.cmd'`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("the launcher lacks %q:\n%s", want, script)
		}
	}
}
