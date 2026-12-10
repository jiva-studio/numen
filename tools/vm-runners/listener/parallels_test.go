package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalizeMACDropsLeadingZeros(t *testing.T) {
	if got, want := normalizeMAC("001C42C67309"), "0:1c:42:c6:73:9"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got, want := normalizeMAC("001"), "0"; got != want {
		t.Errorf("odd length: got %s, want %s", got, want)
	}
}

func TestFindAddressInTableMatchesTheMAC(t *testing.T) {
	table := "? (10.211.55.1) at\n" +
		"? (10.211.55.99) is 0:1c:42:c6:73:9\n" +
		"? (10.211.55.33) at 0:1c:42:f:1:50 on bridge101 ifscope [bridge]\n" +
		"? (10.211.55.34) at 0:1C:42:C6:73:9\n"
	if got, want := findAddressInTable(table, "0:1c:42:c6:73:9"), "10.211.55.34"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := findAddressInTable(table, "0:1c:42:0:0:1"); got != "" {
		t.Errorf("an unknown address was found: %q", got)
	}
}

func TestRenameInConfigChangesOnlyTheNameOfTheMachine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.pvs")
	if err := os.WriteFile(path, []byte("<VmUuid>{1}</VmUuid>\n<VmName>golden</VmName>\n<VmName>golden</VmName>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameInConfig(path, "golden", "numen-job-x--1"); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(config)
	if strings.Count(text, "<VmName>numen-job-x--1</VmName>") != 1 || strings.Count(text, "<VmName>golden</VmName>") != 1 || !strings.Contains(text, "{1}") {
		t.Errorf("unexpected config: %s", config)
	}
	if err := renameInConfig(path, "other", "y"); err == nil {
		t.Error("a config of another machine was changed")
	}
	missing := filepath.Join(t.TempDir(), "missing.pvs")
	if err := renameInConfig(missing, "golden", "y"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file error = %v, want os.ErrNotExist", err)
	}
}

func TestRenameInConfigEscapesTheNamesAsXml(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.pvs")
	if err := os.WriteFile(path, []byte("<VmName>a &amp; b &lt;1&gt;</VmName>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameInConfig(path, "a & b <1>", "c & d"); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(config), "<VmName>c &amp; d</VmName>") {
		t.Errorf("unexpected config: %s", config)
	}
}

func installFakeBin(t *testing.T, dir, name, script string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func useFakePath(t *testing.T, binDir string) {
	t.Helper()
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestParallelsFindImageSelectsLatestMatchingName(t *testing.T) {
	binDir := t.TempDir()
	installFakeBin(t, binDir, "prlctl", `printf "other-vm\nimg-2025\nimg-2026\nimg-2024\n"`)
	useFakePath(t, binDir)

	p := Parallels{}
	got, err := p.FindImage(t.Context(), "img-")
	if err != nil || got != "img-2026" {
		t.Fatalf("got (%q, %v), want (img-2026, nil)", got, err)
	}

	if _, err := p.FindImage(t.Context(), "missing-"); err == nil {
		t.Error("expected error for missing prefix")
	}

	installFakeBin(t, binDir, "prlctl", `printf "img-2026\n"; exit 1`)
	_, err = p.FindImage(t.Context(), "img-")
	if err == nil {
		t.Fatal("expected error when prlctl fails")
	}
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Errorf("FindImage error = %v, want wrapped *exec.ExitError", err)
	}
}

func TestParallelsReadAddressParsesListOutput(t *testing.T) {
	binDir := t.TempDir()
	useFakePath(t, binDir)
	p := Parallels{}

	installFakeBin(t, binDir, "prlctl", `printf "UUID STATUS IP_ADDR NAME\n{1} running 10.211.55.9 job1\n"`)
	if got := p.readAddress(t.Context(), "job1"); got != "10.211.55.9" {
		t.Errorf("got %q, want 10.211.55.9", got)
	}

	installFakeBin(t, binDir, "prlctl", `printf "UUID STATUS IP_ADDR NAME\n{1} running - job1\n"`)
	if got := p.readAddress(t.Context(), "job1"); got != "" {
		t.Errorf("dash address: got %q, want empty", got)
	}

	installFakeBin(t, binDir, "prlctl", `printf "UUID STATUS IP_ADDR NAME\n{1} running\n"`)
	if got := p.readAddress(t.Context(), "job1"); got != "" {
		t.Errorf("short second line: got %q, want empty", got)
	}

	installFakeBin(t, binDir, "prlctl", `printf "UUID STATUS\n"`)
	if got := p.readAddress(t.Context(), "job1"); got != "" {
		t.Errorf("single line: got %q, want empty", got)
	}

	installFakeBin(t, binDir, "prlctl", `printf "UUID STATUS IP_ADDR NAME\n{1} running 10.211.55.9 job1\n"; exit 1`)
	if got := p.readAddress(t.Context(), "job1"); got != "" {
		t.Errorf("prlctl error: got %q, want empty", got)
	}
}

func TestParallelsRunCommandAndDestroyOperations(t *testing.T) {
	binDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "calls.log")
	installFakeBin(t, binDir, "ssh", `cat; printf "ok"; printf ":err" >&2`)
	installFakeBin(t, binDir, "prlctl", `
if [ "$1" = "list" ]; then
  printf "keep-vm\njob-1\njob-2\n"
  exit 0
fi
printf "%s\n" "$*" >> "`+logFile+`"
`)
	useFakePath(t, binDir)

	p := Parallels{SSHKey: "/tmp/key", SSHUser: "admin"}
	out, err := p.RunCommand(t.Context(), Instance{Name: "job-1", Host: "10.0.0.2"}, "echo hi", "stdin-data:")
	if err != nil || out != "stdin-data:ok:err" {
		t.Fatalf("RunCommand got (%q, %v), want (stdin-data:ok:err, nil)", out, err)
	}

	if err := p.DestroyLeftovers(t.Context(), "job-"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"stop job-1 --kill", "delete job-1", "stop job-2 --kill", "delete job-2"} {
		if !strings.Contains(text, want) {
			t.Errorf("log missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "keep-vm") {
		t.Errorf("destroyed non-matching VM:\n%s", text)
	}

	installFakeBin(t, binDir, "prlctl", `exit 1`)
	if err := p.DestroyLeftovers(t.Context(), "job-"); err == nil {
		t.Error("expected error when prlctl list fails")
	}
}

func TestParallelsCreateInstanceAndCopyOnWriteClone(t *testing.T) {
	binDir := t.TempDir()
	vmRoot := t.TempDir()
	sourceHome := filepath.Join(vmRoot, "golden.pvm")
	if err := os.MkdirAll(sourceHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceHome, "config.pvs"), []byte("<VmName>golden</VmName>\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	installFakeBin(t, binDir, "cp", `mkdir -p "$3" && cat "$2/config.pvs" > "$3/config.pvs"`)
	installFakeBin(t, binDir, "ssh", `printf "job-vm\n"`)
	installFakeBin(t, binDir, "prlctl", `
case "$1:$2" in
  list:-i) printf "Home: `+sourceHome+`/\n" ;;
  list:-a) printf "golden\njob-cow\n" ;;
  list:-f)
    if [ "$3" = "job-timeout" ]; then
      printf "UUID STATUS IP_ADDR NAME\n{1} running - $3\n"
    else
      printf "UUID STATUS IP_ADDR NAME\n{1} running 10.211.55.12 $3\n"
    fi
    ;;
  clone:*|start:*|register:*) exit 0 ;;
  *) exit 1 ;;
esac
`)
	useFakePath(t, binDir)

	pLinked := Parallels{SSHKey: "/tmp/k", SSHUser: "admin", BootWait: time.Second, CopyOnWrite: false}
	inst, err := pLinked.CreateInstance(t.Context(), "golden", "job-linked")
	if err != nil || inst.Name != "job-linked" || inst.Host != "10.211.55.12" {
		t.Fatalf("linked CreateInstance got (%+v, %v)", inst, err)
	}

	pCow := Parallels{SSHKey: "/tmp/k", SSHUser: "admin", BootWait: time.Second, CopyOnWrite: true, Clones: &sync.Mutex{}}
	inst, err = pCow.CreateInstance(t.Context(), "golden", "job-cow")
	if err != nil || inst.Name != "job-cow" || inst.Host != "10.211.55.12" {
		t.Fatalf("cow CreateInstance got (%+v, %v)", inst, err)
	}
	clonedCfg, err := os.ReadFile(filepath.Join(vmRoot, "job-cow.pvm", "config.pvs"))
	if err != nil || !strings.Contains(string(clonedCfg), "<VmName>job-cow</VmName>") {
		t.Errorf("cloned config = %q (%v)", clonedCfg, err)
	}

	// Copy-on-write cleans up target directory when registration is not confirmed.
	if err := pCow.cloneImage(t.Context(), "golden", "job-unregistered"); err == nil {
		t.Error("expected error for unregistered copy")
	}
	if _, err := os.Stat(filepath.Join(vmRoot, "job-unregistered.pvm")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected failed copy directory to be removed, stat err = %v", err)
	}

	// Boot timeout after clone and start succeeds returns the boot-wait error and preserves instance name.
	pBootTimeout := Parallels{SSHKey: "/tmp/k", SSHUser: "admin", BootWait: 50 * time.Millisecond}
	timedOutInst, err := pBootTimeout.CreateInstance(t.Context(), "golden", "job-timeout")
	if err == nil || !strings.Contains(err.Error(), "did not accept a connection") {
		t.Errorf("boot timeout error = %v, want connection timeout error", err)
	}
	if timedOutInst.Name != "job-timeout" {
		t.Errorf("timedOutInst.Name = %q, want job-timeout", timedOutInst.Name)
	}
}

func TestParallelsCreateInstanceAndCloneErrorPaths(t *testing.T) {
	t.Run("linked clone failure stops before start", func(t *testing.T) {
		binDir := t.TempDir()
		logFile := filepath.Join(t.TempDir(), "calls.log")
		installFakeBin(t, binDir, "prlctl", `
printf "%s\n" "$*" >> "`+logFile+`"
if [ "$1" = "clone" ]; then exit 1; fi
exit 0
`)
		useFakePath(t, binDir)

		p := Parallels{BootWait: time.Second, CopyOnWrite: false}
		inst, err := p.CreateInstance(t.Context(), "golden", "job-fail")
		if err == nil || !strings.Contains(err.Error(), "clone golden") {
			t.Fatalf("CreateInstance error = %v, want clone error", err)
		}
		if inst.Name != "job-fail" {
			t.Errorf("inst.Name = %q, want job-fail", inst.Name)
		}
		raw, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "start") {
			t.Errorf("prlctl start was called after clone failure:\n%s", raw)
		}
	})

	t.Run("start failure returns start error", func(t *testing.T) {
		binDir := t.TempDir()
		installFakeBin(t, binDir, "prlctl", `
if [ "$1" = "start" ]; then exit 1; fi
exit 0
`)
		useFakePath(t, binDir)

		p := Parallels{BootWait: time.Second, CopyOnWrite: false}
		inst, err := p.CreateInstance(t.Context(), "golden", "job-start-fail")
		if err == nil || !strings.Contains(err.Error(), "start job-start-fail") {
			t.Fatalf("CreateInstance error = %v, want start error", err)
		}
		if inst.Name != "job-start-fail" {
			t.Errorf("inst.Name = %q, want job-start-fail", inst.Name)
		}
	})

	t.Run("copy-on-write clone propagates readHome, cp, rename, and register errors", func(t *testing.T) {
		binDir := t.TempDir()
		vmRoot := t.TempDir()
		sourceHome := filepath.Join(vmRoot, "golden.pvm")
		if err := os.MkdirAll(sourceHome, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sourceHome, "config.pvs"), []byte("<VmName>golden</VmName>\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		useFakePath(t, binDir)
		p := Parallels{CopyOnWrite: true, Clones: &sync.Mutex{}}

		// 1. readHome fails
		installFakeBin(t, binDir, "prlctl", `exit 1`)
		if err := p.cloneImage(t.Context(), "golden", "job-1"); err == nil {
			t.Error("expected error when readHome fails")
		}

		// 2. cp fails
		installFakeBin(t, binDir, "prlctl", `printf "Home: `+sourceHome+`/\n"`)
		installFakeBin(t, binDir, "cp", `exit 1`)
		if err := p.cloneImage(t.Context(), "golden", "job-2"); err == nil {
			t.Error("expected error when cp fails")
		}

		// 3. renameInConfig fails (copied config does not contain source name)
		installFakeBin(t, binDir, "cp", `mkdir -p "$3" && printf "<VmName>other</VmName>\n" > "$3/config.pvs"`)
		if err := p.cloneImage(t.Context(), "golden", "job-3"); err == nil {
			t.Error("expected error when renameInConfig fails")
		}

		// 4. prlctl register fails
		installFakeBin(t, binDir, "cp", `mkdir -p "$3" && cat "$2/config.pvs" > "$3/config.pvs"`)
		installFakeBin(t, binDir, "prlctl", `
case "$1:$2" in
  list:-i) printf "Home: `+sourceHome+`/\n" ;;
  register:*) exit 1 ;;
  list:-a) printf "golden\njob-4\n" ;;
esac
`)
		if err := p.cloneImage(t.Context(), "golden", "job-4"); err == nil {
			t.Error("expected error when prlctl register fails")
		}
	})
}

func TestReadHomeAndConfirmRegisteredErrors(t *testing.T) {
	binDir := t.TempDir()
	useFakePath(t, binDir)

	installFakeBin(t, binDir, "prlctl", `printf "Name: golden\n"`)
	if _, err := readHome(t.Context(), "golden"); err == nil {
		t.Error("expected error when Home line is missing")
	}
	if err := confirmRegistered(t.Context(), "missing-vm"); err == nil {
		t.Error("expected error when VM is not in list")
	}

	installFakeBin(t, binDir, "prlctl", `printf "Home: /tmp/golden.pvm\ngolden\n"; exit 1`)
	_, err := readHome(t.Context(), "golden")
	if err == nil {
		t.Fatal("expected error when prlctl fails in readHome")
	}
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Errorf("readHome error = %v, want wrapped *exec.ExitError", err)
	}
	err = confirmRegistered(t.Context(), "golden")
	if err == nil {
		t.Fatal("expected error when prlctl fails in confirmRegistered")
	}
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Errorf("confirmRegistered error = %v, want wrapped *exec.ExitError", err)
	}
}
