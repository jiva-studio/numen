package main

import (
	"strings"
	"testing"
)

func getValidOptions() options {
	return options{
		url:            "https://github.com/org",
		name:           "linux-set",
		clientID:       "cid",
		keyFile:        "/tmp/key.pem",
		installationID: 42,
		image:          "golden-vm",
		guestOS:        "posix",
		runnerDir:      "/opt/runner",
		sshKey:         "/tmp/id",
	}
}

func TestOptionsValidate(t *testing.T) {
	if err := getValidOptions().validate(); err != nil {
		t.Fatalf("valid posix options failed: %v", err)
	}

	macOpts := getValidOptions()
	macOpts.guestOS = "macos"
	macOpts.image = ""
	macOpts.imagePrefix = "mac-"
	if err := macOpts.validate(); err != nil {
		t.Fatalf("valid macos options failed: %v", err)
	}

	winOpts := getValidOptions()
	winOpts.guestOS = "windows"
	winOpts.guestHome = `C:\Users\admin`
	if err := winOpts.validate(); err != nil {
		t.Fatalf("valid windows options failed: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*options)
		want   string
	}{
		{"missing url", func(o *options) { o.url = "" }, "-url"},
		{"missing name", func(o *options) { o.name = "" }, "-name"},
		{"missing client id", func(o *options) { o.clientID = "" }, "-app-client-id"},
		{"missing key file", func(o *options) { o.keyFile = "" }, "-app-private-key-file"},
		{"missing ssh key", func(o *options) { o.sshKey = "" }, "-ssh-key"},
		{"missing runner dir", func(o *options) { o.runnerDir = "" }, "-runner-dir"},
		{"missing installation id", func(o *options) { o.installationID = 0 }, "-app-installation-id"},
		{"neither image nor prefix", func(o *options) { o.image = ""; o.imagePrefix = "" }, "-image"},
		{"both image and prefix", func(o *options) { o.image = "a"; o.imagePrefix = "b" }, "-image"},
		{"invalid guest os", func(o *options) { o.guestOS = "freebsd" }, "-guest-os"},
		{"windows without guest home", func(o *options) { o.guestOS = "windows"; o.guestHome = "" }, "-guest-home"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := getValidOptions()
			tc.mutate(&o)
			err := o.validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("validate() = %v, want error containing %q", err, tc.want)
			}
		})
	}
}
