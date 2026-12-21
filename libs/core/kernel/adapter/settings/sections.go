package settings

import (
	"slices"
	"strings"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// Sections are the sections of the shell whose settings the declaration lists one by one, editor and history: the
// value of each key of a section by the name below it. The declaration gives each its type, its bounds and its
// default. The history section gives sizes in megabytes, the age in days and the merge window in seconds.
type Sections map[string]map[string]any

const (
	editorSection  = "editor"
	historySection = "history"
	megabyte       = 1 << 20
	day            = 24 * time.Hour
)

func getListedSections() []string { return []string{editorSection, historySection} }

// DefaultSections returns the listed sections with the defaults the declaration of the shell gives.
func DefaultSections() Sections {
	s := Sections{}
	for _, section := range getListedSections() {
		s[section] = map[string]any{}
	}
	for _, declared := range readAppDeclaration() {
		section, name, _ := strings.Cut(declared.Key, ".")
		if values, isListed := s[section]; isListed {
			values[name] = declared.Default
		}
	}
	return s
}

func (s Sections) reset(key string) {
	section, name, _ := strings.Cut(key, ".")
	if s == nil || !slices.Contains(getListedSections(), section) {
		return
	}
	if s[section] == nil {
		s[section] = map[string]any{}
	}
	s[section][name] = getAppDefault(key)
}

// GetHistoryLimits converts the megabytes, days and seconds of the history section; a value the section lacks is
// the default of the declaration.
func (s Sections) GetHistoryLimits() historydomain.Limits {
	return historydomain.Limits{
		Size:           int64(s.getHistoryNumber("size") * megabyte),
		Age:            time.Duration(s.getHistoryNumber("days") * float64(day)),
		MergeWindow:    time.Duration(s.getHistoryNumber("mergeSeconds") * float64(time.Second)),
		MaxContentSize: int64(s.getHistoryNumber("maxNoteSize") * megabyte),
	}
}

func (s Sections) getHistoryNumber(name string) float64 {
	if number, isNumber := s[historySection][name].(float64); isNumber {
		return number
	}
	return getAppNumber(historySection + "." + name)
}
