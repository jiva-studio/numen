package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type Guest interface {
	StartRunner(ctx context.Context, backend Backend, instance Instance, jitConfig string) error
	IsRunnerDone(ctx context.Context, backend Backend, instance Instance) (bool, error)
	ReadRunnerLog(ctx context.Context, backend Backend, instance Instance) string
}

type WindowsGuest struct {
	RunnerDir string
	Home      string
	User      string
}

const windowsTask = "numen-runner"

func (g WindowsGuest) getLauncherScript() string {
	return fmt.Sprintf(`$env:ACTIONS_RUNNER_INPUT_JITCONFIG = (Get-Content -Raw '%[1]s\jit.txt').Trim()
Remove-Item -Force '%[1]s\jit.txt'
Set-Location '%[2]s'
& '%[2]s\run.cmd'
`, g.Home, g.RunnerDir)
}

func (g WindowsGuest) StartRunner(ctx context.Context, backend Backend, instance Instance, jitConfig string) error {
	steps := []struct{ script, stdin string }{
		{fmt.Sprintf(`$input | Set-Content -NoNewline -Path '%s\jit.txt'`, g.Home), jitConfig},
		{fmt.Sprintf(`$input | Set-Content -Path '%s\start-runner.ps1'`, g.Home), g.getLauncherScript()},
		{fmt.Sprintf(`schtasks /create /tn %s /tr "powershell -NoProfile -ExecutionPolicy Bypass -File %s\start-runner.ps1" /sc once /st 00:00 /ru %s /it /rl highest /f`, windowsTask, g.Home, g.User), ""},
		{fmt.Sprintf(`schtasks /run /tn %s`, windowsTask), ""},
	}
	for _, step := range steps {
		if out, err := backend.RunCommand(ctx, instance, step.script, step.stdin); err != nil {
			return fmt.Errorf("start the runner: %w: %s", err, strings.TrimSpace(out))
		}
	}
	return nil
}

func (g WindowsGuest) IsRunnerDone(ctx context.Context, backend Backend, instance Instance) (bool, error) {
	out, err := backend.RunCommand(ctx, instance, fmt.Sprintf(`schtasks /query /tn %s /v /fo list`, windowsTask), "")
	if err != nil {
		return false, err
	}
	return hasTaskFinished(out), nil
}

const taskNeverRan = "267011"

func hasTaskFinished(listing string) bool {
	var status, lastResult string
	for line := range strings.SplitSeq(listing, "\n") {
		if value, found := strings.CutPrefix(strings.TrimSpace(line), "Status:"); found {
			status = strings.TrimSpace(value)
		}
		if value, found := strings.CutPrefix(strings.TrimSpace(line), "Last Result:"); found {
			lastResult = strings.TrimSpace(value)
		}
	}
	return status == "Ready" && lastResult != "" && lastResult != taskNeverRan
}

type PosixGuest struct {
	RunnerDir string
	InSession bool
}

func (g PosixGuest) StartRunner(ctx context.Context, backend Backend, instance Instance, jitConfig string) error {
	if g.InSession {
		wait := `for i in $(seq 1 90); do [ "$(stat -f %Su /dev/console)" = "$(id -un)" ] && exit 0; sleep 2; done; exit 1`
		if out, err := backend.RunCommand(ctx, instance, wait, ""); err != nil {
			return fmt.Errorf("wait for the user to sign in: %w: %s", err, strings.TrimSpace(out))
		}
	}
	launch := fmt.Sprintf(`export ACTIONS_RUNNER_INPUT_JITCONFIG=$(cat /tmp/jit.txt); rm -f /tmp/jit.txt; cd %s && ./run.sh; touch /tmp/runner-done`, g.RunnerDir)
	background := "nohup sh -c " + quoteShellText(launch) + " > /tmp/runner.log 2>&1 &"
	script := "cat > /tmp/jit.txt; " + background
	if g.InSession {
		script = "cat > /tmp/jit.txt; sudo launchctl asuser \"$(id -u)\" sudo -u \"$(id -un)\" -H sh -c " + quoteShellText(background)
	}
	if out, err := backend.RunCommand(ctx, instance, script, jitConfig); err != nil {
		return fmt.Errorf("start the runner: %w: %s", err, strings.TrimSpace(out))
	}
	return nil
}

func quoteShellText(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func (g PosixGuest) IsRunnerDone(ctx context.Context, backend Backend, instance Instance) (bool, error) {
	_, err := backend.RunCommand(ctx, instance, "test -f /tmp/runner-done", "")
	return err == nil, nil
}

func waitForRunnerEnd(ctx context.Context, guest Guest, backend Backend, instance Instance, limit time.Duration) error {
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for limited.Err() == nil {
		select {
		case <-limited.Done():
			continue
		case <-time.After(5 * time.Second):
		}
		done, err := guest.IsRunnerDone(limited, backend, instance)
		if err == nil && done {
			return nil
		}
	}
	return fmt.Errorf("the runner did not end in %s", limit)
}

func (g WindowsGuest) ReadRunnerLog(ctx context.Context, backend Backend, instance Instance) string {
	latest := fmt.Sprintf(`Get-ChildItem '%s\_diag\Runner_*.log' -ErrorAction SilentlyContinue | Sort-Object LastWriteTime | Select-Object -Last 1 | Get-Content -Tail 20`, g.RunnerDir)
	script := latest + fmt.Sprintf(`; schtasks /query /tn %s /v /fo list | Select-String 'Last Result|Status'`, windowsTask)
	out, err := backend.RunCommand(ctx, instance, script, "")
	return getLogText(out, err)
}

func (g PosixGuest) ReadRunnerLog(ctx context.Context, backend Backend, instance Instance) string {
	out, err := backend.RunCommand(ctx, instance, "tail -n 20 /tmp/runner.log; ls "+g.RunnerDir+"/_diag 2>/dev/null | tail -3", "")
	return getLogText(out, err)
}

func getLogText(out string, err error) string {
	if err != nil {
		out += "\nthe log could not be read: " + err.Error()
	}
	return strings.TrimSpace(out)
}
