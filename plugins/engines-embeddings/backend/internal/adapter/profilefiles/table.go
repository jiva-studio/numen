package profilefiles

import (
	"bytes"
	_ "embed" // profiles.json ships inside the plugin
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

//go:embed profiles.json
var embeddedProfiles []byte

// decodeProfile reads the keys of one profile, matched without regard to case as encoding/json matches the
// fields of a struct, and returns the names it read in lower case.
func decodeProfile(data []byte, p *model.Profile) (map[string]bool, error) {
	targets := map[string]any{
		"id":             &p.ID,
		"aliases":        &p.Aliases,
		"title":          &p.Title,
		"tier":           &p.Tier,
		"sizemb":         &p.SizeMB,
		"dims":           &p.Dimensions,
		"maxtokens":      &p.MaxTokens,
		"pooling":        &p.Pooling,
		"normalize":      &p.Normalize,
		"queryprefix":    &p.QueryPrefix,
		"documentprefix": &p.DocumentPrefix,
		"onnxfile":       &p.OnnxFile,
		"revision":       &p.Revision,
		"sha256":         &p.SHA256,
		"dependencies":   &p.Dependencies,
		"extrainputs":    &p.ExtraInputs,
		"floorhint":      &p.FloorHint,
		"tokenizer":      &p.Tokenizer,
	}
	var fields map[string]json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&fields); err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(fields))
	for key, raw := range fields {
		name := strings.ToLower(key)
		target, ok := targets[name]
		if !ok {
			return nil, fmt.Errorf("json: unknown field %q", key)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return nil, fmt.Errorf("json: field %q: %w", key, err)
		}
		present[name] = true
	}
	return present, nil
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
		var p model.Profile
		if _, err := decodeProfile(one, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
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
	// gomutants:disable-next-line BRANCH_IF reason="decodeProfile rejects any entry that fails json.Unmarshal"
	if err := json.Unmarshal(entry, &head); err != nil {
		return model.Profile{}, err
	}
	base, _ := table.Find(head.ID)
	p := base
	present, err := decodeProfile(entry, &p)
	if err != nil {
		return model.Profile{}, err
	}
	if base.ID == "" {
		if err := model.CheckTokenizerNamed(p); err != nil {
			return model.Profile{}, err
		}
	} else {
		p.ID = base.ID
		model.DropStalePins(&p, base, model.PinFlags{
			Dependencies: present["dependencies"],
			SHA256:       present["sha256"],
			Revision:     present["revision"],
		})
	}
	return p, p.Validate()
}
