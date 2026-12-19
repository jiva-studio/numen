// Package settingswire reads the settings of Numen Sync, and reports the settings of the sync server address, of the
// sign-in server address and of the epoch root key through a health item when one of them is not valid.
package settingswire

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
)

const (
	// SettingServer is the name of the setting of the sync server address.
	SettingServer = "server"
	// SettingSignInServer is the name of the setting of the address of the server this device signs in to.
	SettingSignInServer = "signInServer"
	// SettingEpochRoot is the name of the setting of the epoch root key.
	SettingEpochRoot = "epochRootKey"

	keyEpochRoot            = "epoch-root"
	keyInsecureServer       = "insecure-server"
	keyInsecureSignInServer = "insecure-sign-in-server"
)

// Settings reports the three settings.
type Settings struct {
	health       *health.Client
	warn         func(message string, err error)
	checkAddress func(address string) error
}

// New returns the settings that report to the health client, which may be nil, and write a failed report through warn.
func New(client *health.Client, warn func(message string, err error), checkAddress func(string) error) *Settings {
	return &Settings{health: client, warn: warn, checkAddress: checkAddress}
}

// ReportEpochRoot reports the error of reading the epoch root key, and clears the report when the error is nil.
func (s *Settings) ReportEpochRoot(ctx context.Context, err error) {
	if s.health == nil {
		return
	}
	if err != nil {
		reportErr := s.health.Report(ctx, health.Item{
			Key: keyEpochRoot, Severity: health.Warning, Text: "The epoch root key of Numen Sync is not 32 bytes of hex",
			Detail: "Restore announcements of the sync server are ignored until the key is fixed.", Action: health.OpenSettings(SettingEpochRoot),
		})
		if reportErr != nil {
			s.warn("the health report of the epoch root key failed", reportErr)
		}
		return
	}
	if clearErr := s.health.Clear(ctx, keyEpochRoot); clearErr != nil {
		s.warn("clearing the health report of the epoch root key failed", clearErr)
	}
}

// ReadServerAddress returns the address of the setting, SettingServer or SettingSignInServer, when it is https or http on
// this computer, and an empty address otherwise, which it reports through the health item of that setting.
func (s *Settings) ReadServerAddress(setting, address string) string {
	if address == "" {
		return ""
	}
	server := getServerNotice(setting)
	if err := s.checkAddress(address); err != nil {
		s.reportInsecureServer(server, address)
		return ""
	}
	s.clearInsecureServer(server)
	return address
}

// serverNotice is the health item of one server address setting: its key, the server it names and the setting.
type serverNotice struct {
	key, server, setting string
}

func getServerNotice(setting string) serverNotice {
	if setting == SettingSignInServer {
		return serverNotice{key: keyInsecureSignInServer, server: "sign-in server", setting: SettingSignInServer}
	}
	return serverNotice{key: keyInsecureServer, server: "sync server", setting: SettingServer}
}

func (s *Settings) reportInsecureServer(server serverNotice, address string) {
	if s.health == nil {
		return
	}
	err := s.health.Report(context.Background(), health.Item{
		Key: server.key, Severity: health.Warning, Text: "Numen Sync is off: the " + server.server + " address is not https",
		Detail: address + " would send your session in clear text. Use an https address, or http on this computer only.",
		Action: health.OpenSettings(server.setting),
	})
	if err != nil {
		s.warn("the health report of the insecure "+server.server+" failed", err)
	}
}

func (s *Settings) clearInsecureServer(server serverNotice) {
	if s.health == nil {
		return
	}
	if err := s.health.Clear(context.Background(), server.key); err != nil {
		s.warn("clearing the health report of the insecure "+server.server+" failed", err)
	}
}
