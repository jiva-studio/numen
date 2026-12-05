package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Profiles is the table of profiles: the shipped ones and the person's.
type Profiles struct {
	order    []string
	byID     map[string]Profile
	byName   map[string]string
	userHome string
}

// PinFlags tells which of the pins of a profile a file of the person names.
type PinFlags struct {
	Dependencies bool
	SHA256       bool
	Revision     bool
}

// NewProfiles returns a table with no profile.
func NewProfiles() *Profiles {
	return &Profiles{order: nil, byID: map[string]Profile{}, byName: map[string]string{}, userHome: ""}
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

// Find returns the profile of a model by its id or alias, ignoring case, and false for a model no
// profile lists.
func (t *Profiles) Find(name string) (Profile, bool) {
	p, ok := t.byID[t.byName[strings.ToLower(name)]]
	return cloneProfile(p), ok
}

// WithFolder returns a copy of the table that names dir as the folder of the person's profile files.
func (t *Profiles) WithFolder(dir string) *Profiles {
	out := &Profiles{order: slices.Clone(t.order), byID: map[string]Profile{}, byName: map[string]string{}, userHome: dir}
	maps.Copy(out.byID, t.byID)
	maps.Copy(out.byName, t.byName)
	return out
}

// DropStalePins clears the pins of p that no longer fit the files it names, after a file of the person
// changed the profile base into p: the revision and the sums of a file that is not the one of base,
// and the dependencies that a changed pin or file makes out of date. A pin the file names itself stays.
func DropStalePins(p *Profile, base Profile, given PinFlags) {
	if !given.Dependencies && (given.SHA256 || given.Revision) {
		p.Dependencies = nil
	}
	if p.OnnxFile == base.OnnxFile {
		return
	}
	if !given.Dependencies {
		p.Dependencies = nil
	}
	if given.SHA256 {
		return
	}
	p.SHA256 = nil
	if !given.Revision {
		p.Revision = ""
	}
}

func cloneProfile(p Profile) Profile {
	p.Aliases = slices.Clone(p.Aliases)
	p.Dependencies = maps.Clone(p.Dependencies)
	if p.SHA256 != nil {
		sums := make(map[string]string, len(p.SHA256))
		maps.Copy(sums, p.SHA256)
		p.SHA256 = sums
	}
	return p
}

// GetLocal returns the profile of a model by its id or alias, ignoring case; an empty model is
// DefaultModel. A model that no profile lists is an error that wraps ErrNoProfile and names the folder
// of the profile files and the known models.
func (t *Profiles) GetLocal(id string) (Profile, error) {
	name := strings.TrimSpace(id)
	if name == "" {
		name = DefaultModel
	}
	p, ok := t.Find(name)
	if !ok {
		return Profile{}, fmt.Errorf("%w %q: add a profile for it as a .json file in %s, or choose one of %s",
			ErrNoProfile, id, t.getUserFolder(), strings.Join(t.order, ", "))
	}
	return p, nil
}

func (t *Profiles) getUserFolder() string {
	if t.userHome == "" {
		return "the " + ProfilesFolder + " folder of the plugin data directory"
	}
	return t.userHome
}

// GetCurated returns the profiles that have a tier, in table order.
func (t *Profiles) GetCurated() []Profile {
	var out []Profile
	for _, id := range t.order {
		if p := t.byID[id]; p.Tier != "" {
			out = append(out, cloneProfile(p))
		}
	}
	return out
}
