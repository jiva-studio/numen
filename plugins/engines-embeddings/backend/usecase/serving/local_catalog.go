package serving

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// modelCatalog resolves the local model the settings name from the model profiles.
type modelCatalog interface {
	// reload reads the profiles again.
	reload()
	// choose resolves the model of name, the one the environment names or the default when name is
	// empty, and reports whether the model to open changed.
	choose(name string) (isChanged bool)
	// getModel returns the model last resolved.
	getModel() (model.ModelInfo, model.LocalModel)
	// getError returns the error of the last choice.
	getError() error
}

// catalog is the modelCatalog of the profiles on disk, with the overrides of the environment.
type catalog struct {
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

func newCatalog(source ports.ProfileSource, env ports.Environment, report func(what string, err error)) *catalog {
	var none model.ModelInfo
	var noLocal model.LocalModel
	return &catalog{
		source: source, env: env, report: report, profiles: nil, profilesErr: nil,
		info: none, local: noLocal, err: nil, key: "",
	}
}

func (c *catalog) reload() {
	// gomutants:disable-next-line STATEMENT_REMOVE reason="embedded shipped profiles json is valid"
	c.profiles, c.profilesErr = c.source.Load(func(file string, err error) {
		c.report("embeddings: skipped the model profile "+file, err)
	})
}

func (c *catalog) choose(name string) bool {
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

func (c *catalog) getModel() (model.ModelInfo, model.LocalModel) {
	return c.info, c.local
}

func (c *catalog) getError() error {
	return c.err
}

func (c *catalog) resolve(name string) (model.ModelInfo, model.LocalModel, error) {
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
