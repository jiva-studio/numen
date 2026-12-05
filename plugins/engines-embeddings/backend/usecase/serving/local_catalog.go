package serving

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// Catalog is the ports.ModelCatalog of the profiles on disk, with the overrides of the environment.
type Catalog struct {
	source      ports.ProfileSource
	env         ports.Environment
	report      func(what string, err error)
	profiles    *model.Profiles
	profilesErr error
	info        model.ModelInfo
	local       model.LocalModel
	err         error
	key         string
}

// NewCatalog returns the catalog of the profiles the source reads, with the overrides of env. report
// receives each profile file the source skipped.
func NewCatalog(source ports.ProfileSource, env ports.Environment, report func(what string, err error)) *Catalog {
	var none model.ModelInfo
	var noLocal model.LocalModel
	return &Catalog{
		source: source, env: env, report: report, profiles: nil, profilesErr: nil,
		info: none, local: noLocal, err: nil, key: "",
	}
}

// Reload reads the profiles again.
func (c *Catalog) Reload() {
	// gomutants:disable-next-line STATEMENT_REMOVE reason="embedded shipped profiles json is valid"
	c.profiles, c.profilesErr = c.source.Load(func(file string, err error) {
		c.report("embeddings: skipped the model profile "+file, err)
	})
}

// Choose resolves the model of name, the one the environment names or the default when name is empty, and
// reports whether the model to open changed.
func (c *Catalog) Choose(name string) bool {
	info, local, err := c.resolve(name)
	if c.profilesErr != nil {
		err = c.profilesErr
	}
	c.err = err
	if err == nil {
		c.info, c.local = info, local
	}
	key := getLocalKey(info, local, err)
	if key == c.key {
		return false
	}
	c.key = key
	return true
}

// GetModel returns the model last resolved.
func (c *Catalog) GetModel() (model.ModelInfo, model.LocalModel) {
	return c.info, c.local
}

// GetError returns the error of the last choice.
func (c *Catalog) GetError() error {
	return c.err
}

func (c *Catalog) resolve(name string) (model.ModelInfo, model.LocalModel, error) {
	overrides := c.env.GetOverrides()
	if name == "" {
		name = overrides.Model
	}
	if name == "" {
		name = model.DefaultModel
	}
	profile, err := c.profiles.GetLocal(name)
	if err != nil {
		return model.ModelInfo{}, model.LocalModel{}, err
	}
	info, local := model.NewConfig(profile)
	overrides.ApplyToInfo(&info)
	overrides.ApplyToLocal(&local)
	return info, local, nil
}

func getLocalKey(info model.ModelInfo, local model.LocalModel, err error) string {
	if err != nil {
		return "error"
	}
	return strings.Join([]string{
		info.Name, strconv.Itoa(info.Dimensions), strconv.Itoa(info.MaxTokens), info.Pooling,
		info.Handling.Hash(info.MaxTokens), strings.Join(info.Handling.ExtraInputs, ","),
		local.Name, local.Dir, local.File, local.Revision, joinFiles(local.Sums), joinFiles(local.Dependencies),
	}, "|")
}

func joinFiles(files map[string]string) string {
	entries := make([]string, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		entries = append(entries, name+"="+files[name])
	}
	return strings.Join(entries, ",")
}
