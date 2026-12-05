package profilefiles

import (
	"bytes"
	_ "embed" // profiles.json ships inside the plugin
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
)

//go:embed profiles.json
var embeddedProfiles []byte

type record struct {
	ID        string            `json:"id"`
	Aliases   []string          `json:"aliases,omitempty"`
	Title     string            `json:"title"`
	Tier      string            `json:"tier,omitempty"`
	SizeMB    int               `json:"sizeMB,omitempty"`
	MaxTokens int               `json:"maxTokens"`
	OnnxFile  string            `json:"onnxFile"`
	Revision  string            `json:"revision,omitempty"`
	SHA256    map[string]string `json:"sha256,omitempty"`

	Dependencies map[string]string `json:"dependencies,omitempty"`
}

// File is a profile file the person keeps, with the path it was read from.
type File struct {
	Path string
	Data []byte
}

// ReadProfiles parses a profile file: an array of profiles, or one profile. A field the profile does
// not know is an error.
func ReadProfiles(data []byte) ([]profile.Profile, error) {
	raw, err := splitProfiles(data)
	if err != nil {
		return nil, err
	}
	out := make([]profile.Profile, 0, len(raw))
	for _, one := range raw {
		var stored record
		if err := decodeStrict(one, &stored); err != nil {
			return nil, err
		}
		out = append(out, profile.Profile(stored))
	}
	return out, nil
}

func splitProfiles(data []byte) ([]json.RawMessage, error) {
	text := bytes.TrimSpace(data)
	if !bytes.HasPrefix(text, []byte("[")) {
		return []json.RawMessage{text}, nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(text, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func decodeStrict(data []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

// GetShippedProfiles returns the table that ships with the plugin.
func GetShippedProfiles() (*profile.Profiles, error) {
	table := profile.NewProfiles()
	list, err := ReadProfiles(embeddedProfiles)
	if err != nil {
		return table, fmt.Errorf("profiles.json: %w", err)
	}
	for _, p := range list {
		if err := p.Validate(); err != nil {
			return table, fmt.Errorf("profiles.json: %w", err)
		}
		table.Put(p)
	}
	return table, nil
}

// WithUserProfiles returns the table with the profiles of the files merged over it by id or alias, in
// the order of the files. dir is the folder the files come from. A field a file leaves out keeps the
// value of the table. A file that is not JSON, names an unknown field or holds a profile that cannot run
// is passed to report and skipped whole. The table itself does not change.
func WithUserProfiles(table *profile.Profiles, dir string, files []File, report func(file string, err error)) *profile.Profiles {
	out := table.WithFolder(dir)
	for _, file := range files {
		merged, err := readUserFile(out, file.Data)
		if err != nil {
			report(file.Path, err)
			continue
		}
		for _, p := range merged {
			out.Put(p)
		}
	}
	return out
}

func readUserFile(table *profile.Profiles, data []byte) ([]profile.Profile, error) {
	raw, err := splitProfiles(data)
	if err != nil {
		return nil, err
	}
	out := make([]profile.Profile, 0, len(raw))
	for _, one := range raw {
		p, err := mergeEntry(table, one)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func mergeEntry(table *profile.Profiles, entry json.RawMessage) (profile.Profile, error) {
	var head struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(entry, &head); err != nil {
		return profile.Profile{}, err
	}
	base, _ := table.Find(head.ID)
	stored := record(base)
	if err := decodeStrict(entry, &stored); err != nil {
		return profile.Profile{}, err
	}
	p := profile.Profile(stored)
	if base.ID != "" {
		p.ID = base.ID
		profile.DropStalePins(&p, base, profile.PinFlags{
			Dependencies: bytes.Contains(entry, []byte(`"dependencies"`)),
			SHA256:       bytes.Contains(entry, []byte(`"sha256"`)),
			Revision:     bytes.Contains(entry, []byte(`"revision"`)),
		})
	}
	return p, p.Validate()
}
