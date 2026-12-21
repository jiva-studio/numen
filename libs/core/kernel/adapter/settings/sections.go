package settings

import (
	"bytes"
	"encoding/json"
	"maps"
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

func (s *Sections) reset(key string) {
	section, name, _ := strings.Cut(key, ".")
	if slices.Contains(getListedSections(), section) {
		s.getSection(section)[name] = getAppDefault(key)
	}
}

func (s *Sections) merge(app map[string]any) {
	for _, section := range getListedSections() {
		if values, isObject := app[section].(map[string]any); isObject {
			maps.Copy(s.getSection(section), values)
		}
	}
}

func (s *Sections) getSection(section string) map[string]any {
	if *s == nil {
		*s = Sections{}
	}
	if (*s)[section] == nil {
		(*s)[section] = map[string]any{}
	}
	return (*s)[section]
}

// GetHistoryLimits converts the megabytes, days and seconds of the history section; a value the section lacks is
// the default of the declaration.
func (s *Sections) GetHistoryLimits() historydomain.Limits {
	return historydomain.Limits{
		Size:           int64(s.getHistoryNumber("size") * megabyte),
		Age:            time.Duration(s.getHistoryNumber("days") * float64(day)),
		MergeWindow:    time.Duration(s.getHistoryNumber("mergeSeconds") * float64(time.Second)),
		MaxContentSize: int64(s.getHistoryNumber("maxNoteSize") * megabyte),
	}
}

func (s *Sections) getHistoryNumber(name string) float64 {
	if number, isNumber := (*s)[historySection][name].(float64); isNumber {
		return number
	}
	return getAppNumber(historySection + "." + name)
}

// appValue writes the object of the owner app: the fixed sections in the order of appObject, then the listed
// sections.
type appValue struct {
	object   appObject
	sections Sections
}

func (a appValue) MarshalJSON() ([]byte, error) {
	object, err := json.Marshal(a.object)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write(bytes.TrimSuffix(object, []byte(`}`)))
	for _, section := range getListedSections() {
		value, err := json.Marshal(a.sections[section])
		if err != nil {
			return nil, err
		}
		out.WriteString(`,"` + section + `":`)
		out.Write(value)
	}
	out.WriteString(`}`)
	return out.Bytes(), nil
}
