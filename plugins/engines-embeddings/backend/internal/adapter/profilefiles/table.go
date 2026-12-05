package profilefiles

import (
	"bytes"
	_ "embed" // profiles.json ships inside the plugin
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

//go:embed profiles.json
var embeddedProfiles []byte

type record struct {
	ID             string            `json:"id"`
	Aliases        []string          `json:"aliases,omitempty"`
	Title          string            `json:"title"`
	Tier           string            `json:"tier,omitempty"`
	SizeMB         int               `json:"sizeMB,omitempty"`
	Dimensions     int               `json:"dims"`
	MaxTokens      int               `json:"maxTokens"`
	Pooling        string            `json:"pooling"`
	Normalize      *bool             `json:"normalize,omitempty"`
	QueryPrefix    string            `json:"queryPrefix,omitempty"`
	DocumentPrefix string            `json:"documentPrefix,omitempty"`
	OnnxFile       string            `json:"onnxFile,omitempty"`
	Revision       string            `json:"revision,omitempty"`
	SHA256         map[string]string `json:"sha256,omitempty"`
	Dependencies   map[string]string `json:"dependencies,omitempty"`
	ExtraInputs    []string          `json:"extraInputs,omitempty"`
	FloorHint      float64           `json:"floorHint,omitempty"`
	Tokenizer      string            `json:"tokenizer"`
}

// File is a profile file the owner keeps, with the path it was read from.
type File struct {
	Path string
	Data []byte
}

// ReadProfiles parses a profile file: an array of profiles, or one profile. A field the profile does
// not know is an error.
func ReadProfiles(data []byte) ([]model.Profile, error) {
	raw, err := splitProfiles(data)
	if err != nil {
		return nil, err
	}
	out := make([]model.Profile, 0, len(raw))
	for _, one := range raw {
		var stored record
		if err := decodeStrict(one, &stored); err != nil {
			return nil, err
		}
		out = append(out, model.Profile(stored))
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
func GetShippedProfiles() (*model.Profiles, error) {
	table := model.NewProfiles()
	list, err := ReadProfiles(embeddedProfiles)
	if err != nil {
		return table, fmt.Errorf("profiles.json: %w", err)
	}
	for _, p := range list {
		if err := errors.Join(p.Validate(), model.CheckTokenizerNamed(p)); err != nil {
			return table, fmt.Errorf("profiles.json: %w", err)
		}
		table.Put(p)
	}
	return table, nil
}

// WithUserProfiles returns the table with the profiles of the files merged over it by id, in the
// order of the files. dir is the folder the files come from. A field a file leaves out keeps the
// shipped value. A file that is not JSON, names an unknown field or holds a profile that cannot run is
// passed to report and skipped whole. The table itself does not change.
func WithUserProfiles(table *model.Profiles, dir string, files []File, report func(file string, err error)) *model.Profiles {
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

func readUserFile(table *model.Profiles, data []byte) ([]model.Profile, error) {
	raw, err := splitProfiles(data)
	if err != nil {
		return nil, err
	}
	out := make([]model.Profile, 0, len(raw))
	for _, one := range raw {
		p, err := mergeEntry(table, one)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func mergeEntry(table *model.Profiles, entry json.RawMessage) (model.Profile, error) {
	var head struct {
		ID string `json:"id"`
	}
	// gomutants:disable-next-line BRANCH_IF reason="decodeStrict rejects any entry that fails json.Unmarshal"
	if err := json.Unmarshal(entry, &head); err != nil {
		return model.Profile{}, err
	}
	base, _ := table.Find(head.ID)
	stored := record(base)
	if err := decodeStrict(entry, &stored); err != nil {
		return model.Profile{}, err
	}
	p := model.Profile(stored)
	if base.ID == "" {
		if err := model.CheckTokenizerNamed(p); err != nil {
			return model.Profile{}, err
		}
	} else {
		p.ID = base.ID
		model.DropStalePins(&p, base, model.PinFlags{
			Dependencies: bytes.Contains(entry, []byte(`"dependencies"`)),
			SHA256:       bytes.Contains(entry, []byte(`"sha256"`)),
			Revision:     bytes.Contains(entry, []byte(`"revision"`)),
		})
	}
	return p, p.Validate()
}
