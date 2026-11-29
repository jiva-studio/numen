package main

import "testing"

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
