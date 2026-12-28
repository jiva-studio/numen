package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// DefaultModel is the local model a plugin runs when the settings name none.
const DefaultModel = "Xenova/multilingual-e5-small"

// MaxChunkTokens is the most tokens of a text a local model reads, whatever its profile allows.
const MaxChunkTokens = 512

// ProfilesFolder is the folder, inside the data directory of the plugin, where the owner puts
// profile files of their own.
const ProfilesFolder = "profiles"

// InputPositionIDs is the extra input a profile asks the model to be given.
const InputPositionIDs = "position_ids"

// ErrNoProfile is returned for a model id that no profile lists.
var ErrNoProfile = errors.New("no profile for the model")

// NoProfileError is the failure to find a profile of Model: Folder is where the owner adds one, and Models are the ids
// that have one.
type NoProfileError struct {
	Model  string
	Folder string
	Models []string
}

// Error returns the text that names the model, the folder and the models that have a profile.
func (e NoProfileError) Error() string {
	return fmt.Sprintf("%s %q: add a profile for it as a .json file in %s, or choose one of %s",
		ErrNoProfile, e.Model, e.Folder, strings.Join(e.Models, ", "))
}

// Unwrap returns ErrNoProfile.
func (e NoProfileError) Unwrap() error { return ErrNoProfile }

// Profile holds everything about an embedding model that a person, not the model file, decides:
// how its output becomes a vector, what is put in front of a text, and where the files are. A shipped
// profile names in Dependencies the id under which the manifest declares each file of the repository;
// a profile of the owner pins its files by Revision and SHA256.
type Profile struct {
	ID             string
	Aliases        []string
	Title          string
	Tier           string
	SizeMB         int
	Dimensions     int
	MaxTokens      int
	Pooling        string
	Normalize      *bool
	QueryPrefix    string
	DocumentPrefix string
	OnnxFile       string
	Revision       string
	SHA256         map[string]string
	Dependencies   map[string]string
	ExtraInputs    []string
	FloorHint      float64
	Tokenizer      string
}

// IsNormalized reports whether the vectors of the model are scaled to unit length.
func (p Profile) IsNormalized() bool {
	return p.Normalize == nil || *p.Normalize
}

// GetTokens returns the most tokens of a text the plugin gives the model.
func (p Profile) GetTokens() int {
	return min(p.MaxTokens, MaxChunkTokens)
}

// GetModelFile returns the name of the model file inside the onnx folder of the repository.
func (p Profile) GetModelFile() string {
	return strings.TrimPrefix(p.OnnxFile, ModelFolder+"/")
}

// GetOptionTitle returns the name the settings list the model under.
func (p Profile) GetOptionTitle() string {
	return fmt.Sprintf("%s (%s, %d MB)", p.Title, p.Tier, p.SizeMB)
}

// GetOptionDetail returns the line the settings show under the name.
func (p Profile) GetOptionDetail() string {
	return fmt.Sprintf("%d dims · Hugging Face", p.Dimensions)
}

// InputFormat is what is done to a text before the model reads it and to the output after. It decides
// which vector a text gets, so it is part of the recipe. Tokenizer is the version of the tokenizer the
// plugin reads the text with: empty for a connection, the mock model and a BPE tokenizer.
type InputFormat struct {
	QueryPrefix    string
	DocumentPrefix string
	File           string
	Normalize      bool
	ExtraInputs    []string
	Tokenizer      string
}

// Role is what a text is embedded for.
type Role int

// The roles of a text.
const (
	RoleDocument Role = iota
	RoleQuery
)

// Apply puts the prefix of the role in front of each text.
func (h InputFormat) Apply(role Role, texts []string) []string {
	prefix := h.DocumentPrefix
	if role == RoleQuery {
		prefix = h.QueryPrefix
	}
	if prefix == "" {
		return texts
	}
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = prefix + text
	}
	return out
}

// Hash returns a short value that changes with the prefixes, the model file, the token limit, the
// normalization and the tokenizer version, and with nothing else. A handling without a tokenizer version
// hashes as it did before the version joined the hash, so its recipe stays.
func (h InputFormat) Hash(maxTokens int) string {
	parts := []string{h.QueryPrefix, h.DocumentPrefix, h.File, strconv.Itoa(maxTokens), strconv.FormatBool(h.Normalize)}
	if h.Tokenizer != "" {
		parts = append(parts, h.Tokenizer)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:handlingHashLength]
}

const handlingHashLength = 8

func (p Profile) GetHandling() InputFormat {
	return InputFormat{
		QueryPrefix:    p.QueryPrefix,
		DocumentPrefix: p.DocumentPrefix,
		File:           p.GetModelFile(),
		Normalize:      p.IsNormalized(),
		ExtraInputs:    p.ExtraInputs,
		Tokenizer:      p.GetTokenizerVersion(),
	}
}

// Validate returns an error when the profile cannot run a model.
func (p Profile) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("a profile needs an id")
	}
	if p.Dimensions <= 0 {
		return fmt.Errorf("%s: dims must be positive", p.ID)
	}
	if p.MaxTokens <= 0 {
		return fmt.Errorf("%s: maxTokens must be positive", p.ID)
	}
	if !isPooling(p.Pooling) {
		return fmt.Errorf("%s: pooling %q is none of mean, cls, last, output", p.ID, p.Pooling)
	}
	if p.FloorHint < 0 || p.FloorHint >= 1 {
		return fmt.Errorf("%s: floorHint %v is outside [0, 1)", p.ID, p.FloorHint)
	}
	for _, input := range p.ExtraInputs {
		if input != InputPositionIDs {
			return fmt.Errorf("%s: extraInputs %q is not supported, only %s", p.ID, input, InputPositionIDs)
		}
	}
	if p.OnnxFile == "" {
		return fmt.Errorf("%s: a local model needs onnxFile", p.ID)
	}
	return checkTokenizerKind(p)
}

func isPooling(name string) bool {
	switch name {
	case PoolMean, PoolCLS, PoolLast, PoolOutput:
		return true
	}
	return false
}

// Profiles is the table of model profiles: the shipped ones and the owner's.
type Profiles struct {
	order    []string
	byID     map[string]Profile
	byName   map[string]string
	userHome string
}

// NewProfiles returns a table with no profile.
func NewProfiles() *Profiles {
	return &Profiles{order: nil, byID: map[string]Profile{}, byName: map[string]string{}, userHome: ""}
}

// Find returns the profile of a model by its id or alias, ignoring case, and false for a model no
// profile lists.
func (t *Profiles) Find(name string) (Profile, bool) {
	p, ok := t.byID[t.byName[strings.ToLower(name)]]
	return cloneProfile(p), ok
}

// Put adds the profile to the table, or replaces the one with its id. The aliases of the profile
// name it too.
func (t *Profiles) Put(p Profile) {
	if _, ok := t.byID[p.ID]; !ok {
		t.order = append(t.order, p.ID)
	}
	t.byID[p.ID] = p
	t.byName[strings.ToLower(p.ID)] = p.ID
	for _, alias := range p.Aliases {
		t.byName[strings.ToLower(alias)] = p.ID
	}
}

// WithFolder returns a copy of the table that names dir as the folder of the owner's profile files.
func (t *Profiles) WithFolder(dir string) *Profiles {
	out := &Profiles{order: slices.Clone(t.order), byID: map[string]Profile{}, byName: map[string]string{}, userHome: dir}
	maps.Copy(out.byID, t.byID)
	maps.Copy(out.byName, t.byName)
	return out
}

// PinFlags tells which of the pins of a profile a file of the owner names.
type PinFlags struct {
	Dependencies bool
	SHA256       bool
	Revision     bool
}

// DropStalePins clears the pins that p, merged over base, no longer fits: the files of the shipped
// profile belong to another revision or another model file.
func DropStalePins(p *Profile, base Profile, named PinFlags) {
	if !named.Dependencies && (named.SHA256 || named.Revision) {
		p.Dependencies = nil
	}
	if p.OnnxFile == base.OnnxFile {
		return
	}
	if !named.Dependencies {
		p.Dependencies = nil
	}
	if named.SHA256 {
		return
	}
	p.SHA256 = nil
	if !named.Revision {
		p.Revision = ""
	}
}

func cloneProfile(p Profile) Profile {
	p.Aliases = slices.Clone(p.Aliases)
	p.ExtraInputs = slices.Clone(p.ExtraInputs)
	if p.SHA256 != nil {
		sums := make(map[string]string, len(p.SHA256))
		maps.Copy(sums, p.SHA256)
		p.SHA256 = sums
	}
	p.Dependencies = maps.Clone(p.Dependencies)
	return p
}

// GetLocal returns the profile of a model run on this machine. A model that no profile lists is a
// NoProfileError.
func (t *Profiles) GetLocal(id string) (Profile, error) {
	p, ok := t.byID[t.byName[strings.ToLower(strings.TrimSpace(id))]]
	if !ok {
		return Profile{}, NoProfileError{Model: id, Folder: t.getUserFolder(), Models: slices.Clone(t.order)}
	}
	return cloneProfile(p), nil
}

// IsLocal reports whether the table lists the id as a model run on this machine.
func (t *Profiles) IsLocal(id string) bool {
	_, ok := t.byID[t.byName[strings.ToLower(strings.TrimSpace(id))]]
	return ok
}

func (t *Profiles) getUserFolder() string {
	if t.userHome == "" {
		return "the " + ProfilesFolder + " folder of the plugin data directory"
	}
	return t.userHome
}

// GetCurated returns the profiles the settings list, in table order.
func (t *Profiles) GetCurated() []Profile {
	var out []Profile
	for _, id := range t.order {
		if p := t.byID[id]; p.Tier != "" {
			out = append(out, cloneProfile(p))
		}
	}
	return out
}

// IsZero reports whether the handling changes nothing.
func (h InputFormat) IsZero() bool {
	return h.QueryPrefix == "" && h.DocumentPrefix == "" && h.File == "" && !h.Normalize && len(h.ExtraInputs) == 0 &&
		h.Tokenizer == ""
}
