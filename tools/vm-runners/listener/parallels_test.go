package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeMACDropsLeadingZeros(t *testing.T) {
	if got, want := normalizeMAC("001C42C67309"), "0:1c:42:c6:73:9"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestFindAddressInTableMatchesTheMAC(t *testing.T) {
	table := "? (10.211.55.33) at 0:1c:42:f:1:50 on bridge101 ifscope [bridge]\n" +
		"? (10.211.55.34) at 0:1c:42:c6:73:9 on bridge101 ifscope [bridge]\n"
	if got, want := findAddressInTable(table, "0:1c:42:c6:73:9"), "10.211.55.34"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := findAddressInTable(table, "0:1c:42:0:0:1"); got != "" {
		t.Errorf("an unknown address was found: %q", got)
	}
}

func TestRenameInConfigChangesOnlyTheNameOfTheMachine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.pvs")
	if err := os.WriteFile(path, []byte("<VmUuid>{1}</VmUuid>\n<VmName>golden</VmName>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameInConfig(path, "golden", "numen-job-x--1"); err != nil {
		t.Fatal(err)
	}
	config, _ := os.ReadFile(path)
	if !strings.Contains(string(config), "<VmName>numen-job-x--1</VmName>") || !strings.Contains(string(config), "{1}") {
		t.Errorf("unexpected config: %s", config)
	}
	if err := renameInConfig(path, "other", "y"); err == nil {
		t.Error("a config of another machine was changed")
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
	config, _ := os.ReadFile(path)
	if !strings.Contains(string(config), "<VmName>c &amp; d</VmName>") {
		t.Errorf("unexpected config: %s", config)
	}
}
