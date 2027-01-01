package settings_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	domainsettings "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func readFileWith(t *testing.T, body string) settings.File {
	t.Helper()
	file := settings.NewAppDeclaration().CreateDefaultFile()
	if err := json.Unmarshal([]byte(body), &file); err != nil {
		t.Fatal(err)
	}
	return file
}

// Every setting the shell declares is read from the file into force, not only the ones whose
// section the document has a field for.
func TestEverySettingOfTheShellInTheFileIsInForce(t *testing.T) {
	t.Parallel()
	file := readFileWith(t, `{"app":{
		"appearance":{"theme":"mine:sea","mode":"dark","language":"ru","tabsPosition":"bottom","interfaceScale":1.25,"textScale":1.5},
		"naming":{"syncTitleAndFilename":false},
		"editor":{"fontSize":19,"fontFamily":"serif","lineHeight":2,"lineNumbers":true,"highlightActiveLine":true,"softWrap":false},
		"performance":{"profile":"eco","disableDmabufRenderer":true},
		"compute":{"device":"cuda"},
		"search":{"rerankWindow":70,"maxReranked":200,"maxRerankedBytes":2048,"defaultLimit":30,"maxLimit":90,
			"candidatesPerCondition":250,"maxCandidates":900,"maxPathPrefixes":4,"mergeGapBytes":100,"maxQueryBytes":8192},
		"logging":{"level":"debug"},
		"keys":{"credentialsFile":"passphrase"},
		"vaults":{"folder":"/srv/vaults"},
		"history":{"size":200,"days":30,"mergeSeconds":60,"maxNoteSize":4},
		"speech":{"provider":"md.numen.compute","language":"ru"},
		"shortcuts":{"bindings":[{"owner":"app","command":"app:file.open#note","key":"mod+shift+g"}]},
		"launch":{"rules":[{"id":"ubuntu-unprivileged-userns","enabled":false}]}}}`)
	want := map[string]any{
		"appearance.theme":                  "mine:sea",
		"appearance.mode":                   "dark",
		"appearance.language":               "ru",
		"appearance.tabsPosition":           "bottom",
		"appearance.interfaceScale":         1.25,
		"appearance.textScale":              1.5,
		"naming.syncTitleAndFilename":       false,
		"editor.fontSize":                   19.0,
		"editor.fontFamily":                 "serif",
		"editor.lineHeight":                 2.0,
		"editor.lineNumbers":                true,
		"editor.highlightActiveLine":        true,
		"editor.softWrap":                   false,
		"performance.profile":               "eco",
		"compute.device":                    "cuda",
		"performance.disableDmabufRenderer": true,
		"search.rerankWindow":               70.0,
		"search.maxReranked":                200.0,
		"search.maxRerankedBytes":           2048.0,
		"search.defaultLimit":               30.0,
		"search.maxLimit":                   90.0,
		"search.candidatesPerCondition":     250.0,
		"search.maxCandidates":              900.0,
		"search.maxPathPrefixes":            4.0,
		"search.mergeGapBytes":              100.0,
		"search.maxQueryBytes":              8192.0,
		"logging.level":                     "debug",
		"keys.credentialsFile":              "passphrase",
		"vaults.folder":                     "/srv/vaults",
		"history.size":                      200.0,
		"history.days":                      30.0,
		"history.mergeSeconds":              60.0,
		"history.maxNoteSize":               4.0,
		"speech.provider":                   "md.numen.compute",
		"speech.language":                   "ru",
		"shortcuts.bindings":                []any{map[string]any{"owner": "app", "command": "app:file.open#note", "key": "mod+shift+g"}},
		"launch.rules":                      []any{map[string]any{"id": "ubuntu-unprivileged-userns", "enabled": false}},
	}
	for _, declared := range settings.NewAppDeclaration().GetAppDeclaration() {
		path := append([]string{domainsettings.AppOwner}, strings.Split(declared.Key, ".")...)
		if got, _ := settings.NewValues(&file).GetValue(path...); !reflect.DeepEqual(got, want[declared.Key]) {
			t.Errorf("%s in force is %v, the file has %v", declared.Key, got, want[declared.Key])
		}
	}
}

func TestLogLevelReadsApplicationLoggingSetting(t *testing.T) {
	t.Parallel()
	defaultFile := settings.NewAppDeclaration().CreateDefaultFile()
	if got := defaultFile.LogLevel(); got != logs.DefaultLevel {
		t.Fatalf("default LogLevel = %v, want %v", got, logs.DefaultLevel)
	}

	debug := readFileWith(t, `{"app":{"logging":{"level":"debug"},
		"keys":{"credentialsFile":"passphrase"}}}`)
	if got := debug.LogLevel(); got != logs.LevelDebug {
		t.Fatalf("debug LogLevel = %v, want %v", got, logs.LevelDebug)
	}
}
