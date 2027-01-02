package manifest

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

// The limits of one topic of the help.
const (
	MaxHelpTitleLength       = 80
	MaxHelpDescriptionLength = 200
	// MaxHelpSize is the largest help file, in bytes.
	MaxHelpSize = 16 << 10
)

// HelpFolder is the folder of a plugin that holds the texts of its help.
const HelpFolder = "help"

const helpExtension = ".md"

// HelpTopic is one topic of the help a plugin brings. No target is every target of the plugin.
type HelpTopic struct {
	ID          string
	Title       string
	Description string
	File        string
	Targets     Targets
}

// HelpTopics keep the order the manifest declares them in.
type HelpTopics []HelpTopic

// Filter returns the topics that break no rule in a plugin of the targets, and one error for each
// rule a topic breaks. Of two topics with the same id and a common target the first stays.
func (h HelpTopics) Filter(plugin Targets) (HelpTopics, []error) {
	var valid HelpTopics
	var issues []error
	for _, topic := range h {
		broken := topic.listIssues(plugin)
		if slices.ContainsFunc(valid, topic.isSameTopic) {
			broken = append(broken, fmt.Errorf("%w: help topic %q is declared twice for a target", ErrInvalidContribution, topic.ID))
		}
		if len(broken) == 0 {
			valid = append(valid, topic)
		}
		issues = append(issues, broken...)
	}
	return valid, issues
}

func (t HelpTopic) isSameTopic(other HelpTopic) bool {
	if t.ID != other.ID {
		return false
	}
	return len(t.Targets) == 0 || len(other.Targets) == 0 || slices.ContainsFunc(t.Targets, other.Targets.CanRunIn)
}

func (t HelpTopic) listIssues(plugin Targets) []error {
	var issues []error
	addIssue := func(format string, args ...any) {
		issues = append(issues, fmt.Errorf("%w: help topic %q: %s", ErrInvalidContribution, t.ID, fmt.Sprintf(format, args...)))
	}
	if !categoryNamePattern.MatchString(t.ID) {
		addIssue("the id is not lowercase words joined by hyphens")
	}
	for _, text := range []struct {
		name, value string
		limit       int
	}{{"title", t.Title, MaxHelpTitleLength}, {"description", t.Description, MaxHelpDescriptionLength}} {
		switch {
		case strings.TrimSpace(text.value) == "":
			addIssue("the %s is empty", text.name)
		case utf8.RuneCountInString(text.value) > text.limit:
			addIssue("the %s is longer than %d characters", text.name, text.limit)
		}
	}
	if err := CheckHelpFile(t.File); err != nil {
		addIssue("%v", err)
	}
	for _, target := range t.Targets {
		if !plugin.CanRunIn(target) {
			addIssue("the plugin has no target %q", target)
		}
	}
	return issues
}

var errHelpFile = errors.New("invalid help file")

// CheckHelpFile reports why a path is not a Markdown file inside the help folder of a plugin.
func CheckHelpFile(file string) error {
	switch {
	case strings.ContainsAny(file, `\`) || strings.ContainsRune(file, 0) || file != path.Clean(file):
		return fmt.Errorf("%w: %q is not a clean slash-separated path", errHelpFile, file)
	case !strings.HasPrefix(file, HelpFolder+"/"):
		return fmt.Errorf("%w: %q is not inside the %s folder", errHelpFile, file, HelpFolder)
	case !strings.HasSuffix(file, helpExtension) || path.Base(file) == helpExtension:
		return fmt.Errorf("%w: %q is not a %s file", errHelpFile, file, helpExtension)
	}
	return nil
}
