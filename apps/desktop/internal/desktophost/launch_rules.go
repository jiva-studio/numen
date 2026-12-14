package desktophost

import (
	"fmt"
	"io"
	"strings"

	"github.com/jiva-studio/numen/apps/desktop/internal/launchenv"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

// ApplyLaunchRules sets the environment the launch rules give for this system: the built-in rules,
// with launch.rules of the settings file over them. It runs before the webview and any plugin
// start, and writes to out the id of each rule that applied with the names of its variables, never
// their values. Rules of the file that cannot be read are reported and left out.
func ApplyLaunchRules(cfg container.Config, appName string, out io.Writer) {
	var report strings.Builder
	applyLaunchRules(cfg, appName, &report)
	if _, err := io.WriteString(out, report.String()); err != nil {
		return
	}
}

func applyLaunchRules(cfg container.Config, appName string, report *strings.Builder) {
	builtin, err := launchenv.ReadBuiltinRules()
	if err != nil {
		fmt.Fprintln(report, appName+":", err)
		return
	}
	rules := builtin
	if own := readOwnLaunchRules(cfg); own != nil {
		parsed, err := launchenv.ParseRules(own)
		if err != nil {
			fmt.Fprintln(report, appName+": numen.json launch.rules:", err)
		} else {
			rules = launchenv.MergeRules(builtin, parsed)
		}
	}
	applied, err := launchenv.ApplyRules(rules, launchenv.NewMachine())
	for _, one := range applied {
		fmt.Fprintln(report, describeApplied(appName, one))
	}
	if err != nil {
		fmt.Fprintln(report, appName+":", err)
	}
}

func readOwnLaunchRules(cfg container.Config) []byte {
	path, err := settings.LocateFile(cfg.SettingsPath, cfg.RegistryPath)
	if err != nil {
		return nil
	}
	return settings.ReadLaunchRules(path)
}

func describeApplied(appName string, one launchenv.RuleResult) string {
	line := appName + ": launch rule " + one.ID + " applies"
	if len(one.Set) > 0 {
		line += "; sets " + strings.Join(one.Set, ", ")
	}
	if len(one.Kept) > 0 {
		line += "; keeps " + strings.Join(one.Kept, ", ") + " as the environment has it"
	}
	return line
}
