// Package manifest is the model of a plugin's manifest.json: the sections a plugin declares, the
// rules within each section and what a plugin requires of the application.
//
// The package reads no file and no JSON; manifestjson decodes the file into this model and checks the
// rules between sections.
package manifest

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	// PermissionVaultRead allows reading files from the active vault.
	PermissionVaultRead = "vault:read"

	// PermissionVaultWrite allows modifying files in the active vault.
	PermissionVaultWrite = "vault:write"

	// PermissionVaultManage allows adding, renaming, removing and opening the vaults of the
	// installation.
	PermissionVaultManage = "vault:manage"

	// PermissionLinkOpen allows a plugin to open external links in the system browser. It does not
	// restrict network requests: a plugin is trusted code, and permissions are consent and API hygiene.
	PermissionLinkOpen = "link:open"

	// PermissionIndexRead allows reading the search index of a vault: its note titles, the stored
	// vectors of its chunks, and the state of its embedding.
	PermissionIndexRead = "index:read"

	// PermissionSearchPolicy allows reading and setting the floor that a search by meaning applies.
	PermissionSearchPolicy = "search:policy"

	// PermissionWindowFocus allows focusing the window of the vault on a note or a file, and reading
	// the tabs it has open.
	PermissionWindowFocus = "window:focus"

	// PermissionPluginsRead allows reading which plugins run, since when, how long each has been idle,
	// when the host stops it for idleness, and its worst health item.
	PermissionPluginsRead = "plugins:read"

	// PermissionLogsRead allows reading and watching the structured log entries of the application,
	// the database, the windows and the plugins.
	PermissionLogsRead = "logs:read"

	// PermissionIdentity allows asking the host to sign with the key of this device, under the id of the plugin,
	// and reading what is public of the identity of this device. The plugin never holds a secret key.
	PermissionIdentity = "identity"

	// PermissionIdentityLink allows carrying the link of a new device, the revoke of a device and the restore of an identity between the core and the
	// sync server: the relay channel, the sealed messages of a link, the chain to publish and the chain to adopt, and the restore of an identity: the pending restore, the signature of the recovery key and its completion. The
	// plugin never sees the QR text or the confirmation code.
	PermissionIdentityLink = "identity:link"

	// PermissionDependencyFetch allows asking the host to download a file from an https address the plugin
	// names, with a checksum or without, into the folder of downloaded dependencies shared by all plugins. It
	// does not restrict network requests of the plugin itself.
	PermissionDependencyFetch = "dependency:fetch"

	// PermissionConnectionsUse is the start of the permission connections:use:<operation>, which allows
	// calling the operation through every connection that serves it, and listing those connections and the
	// values of their row fields. No setting of rows of the plugin lists the operation.
	PermissionConnectionsUse = "connections:use:"
)

// ProtocolVersion is the plugin protocol version of this host. A test of manifestjson keeps it equal to
// the version of the protocol library.
const ProtocolVersion = 1

// ListPluginPermissions returns every permission a manifest may declare, in its canonical spelling, besides the
// permissions connections:use:<operation>.
func ListPluginPermissions() []string {
	return []string{
		PermissionVaultRead, PermissionVaultWrite, PermissionVaultManage, PermissionLinkOpen,
		PermissionIndexRead, PermissionSearchPolicy, PermissionWindowFocus, PermissionPluginsRead,
		PermissionLogsRead, PermissionIdentity, PermissionIdentityLink, PermissionDependencyFetch,
	}
}

// FormatConnectionsUse returns the permission to call the operation through every connection that serves it.
func FormatConnectionsUse(operation string) string {
	return PermissionConnectionsUse + operation
}

// ParseConnectionsUse returns the operation a permission connections:use:<operation> names, and false for
// any other permission.
func ParseConnectionsUse(permission string) (string, bool) {
	operation, isFound := strings.CutPrefix(permission, PermissionConnectionsUse)
	return operation, isFound && connectionOperationPattern.MatchString(operation)
}

// ActivationEventIndexChanged is the event the host emits when indexing changed the index of a vault.
const ActivationEventIndexChanged = "onIndexChanged"

// ActivationEventFilesChanged is the event the host emits when the index wrote changes into the file change
// feed of a vault.
const ActivationEventFilesChanged = "onFilesChanged"

// ListPluginActivationEvents returns every activation event pattern a manifest may declare.
func ListPluginActivationEvents() []string {
	return []string{ActivationEventIndexChanged, ActivationEventFilesChanged}
}

// ListPluginCapabilities returns every capability a manifest may declare: the capabilities the host resolves
// a plugin by.
func ListPluginCapabilities() []string {
	return []string{
		"files.provider",
		"search.source",
		"tools",
		"vault.provider",
	}
}

var (
	ErrEmptyID      = errors.New("plugin id cannot be empty")
	ErrEmptyName    = errors.New("plugin name cannot be empty")
	ErrEmptyVersion = errors.New("plugin version cannot be empty")
	ErrInvalidID    = errors.New(
		"plugin id must be reverse-DNS: two or more dot-separated segments of letters, digits, _ or - (e.g. org.example.sample)",
	)
	ErrUnsupportedProtocol    = errors.New("unsupported plugin protocol")
	ErrEmptySettingTitle      = errors.New("setting title cannot be empty")
	ErrInvalidBackend         = errors.New("invalid backend")
	ErrInvalidPermission      = errors.New("invalid permission")
	ErrInvalidCapability      = errors.New("invalid capability")
	ErrInvalidActivationEvent = errors.New("invalid activation event")
	ErrEmptySettingKey        = errors.New("setting key cannot be empty")
	ErrInvalidSettingKey      = errors.New("invalid setting key")
	ErrDuplicateSettingKey    = errors.New("duplicate setting key")
	ErrInvalidSettingType     = errors.New("invalid setting type")
	ErrEnumMissingOptions     = errors.New("enum setting must define options")
	ErrRangeInvalidBounds     = errors.New("range min cannot exceed max")
	ErrReservedSettingKey     = errors.New("the setting key is kept by the host")
	ErrInvalidSetting         = errors.New("invalid setting")
	ErrLongSettingDescription = errors.New("setting description is longer than one line")
	ErrInvalidService         = errors.New("invalid service name")
	ErrInvalidNoteType        = errors.New("invalid note type")
	ErrNoBackend              = errors.New("only a backend serves this, and the plugin declares none")
)

// IsValidID reports whether the text is the shape of a plugin id: two or more dot-separated
// segments of letters, digits, _ or -. The ids `app` and `v`, which the first level of the
// settings file keeps, are no plugin ids.
func IsValidID(id string) bool { return manifestIDPattern.MatchString(id) }

// SettingEnabled is the field of the object of a plugin in the settings file that holds whether the
// host runs the plugin. No setting of a manifest takes the name.
const SettingEnabled = "enabled"

// SettingDiscover is the field of the object of a plugin in the settings file that holds, for each setting
// of type connections that declares discover, whether it uses every connection that serves its
// operations while it holds no row. No setting of a manifest takes the name.
const SettingDiscover = "discover"

func listReservedSettingKeys() []string { return []string{SettingEnabled, SettingDiscover} }

var (
	manifestIDPattern       = regexp.MustCompile(`^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$`)
	manifestServicePattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	manifestNoteTypePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

// SettingTypeString is the type of a setting that holds a text string.
const SettingTypeString = "string"

// SettingGenerateToken makes the host store 32 random bytes in hex in a setting that holds no value.
const SettingGenerateToken = "token"

// SettingTypeEnum is the type of a setting that holds one of its options.
const SettingTypeEnum = "enum"

// SettingTypeFile is the type of a setting that holds a file path on this machine.
const SettingTypeFile = "file"

// SettingTypeConnections is the type of a setting that holds rows of connections: each names a
// connection and holds the values of the row fields of its type.
const SettingTypeConnections = "connections"

// SettingTypeList is the type of a setting that holds a list of distinct, non-empty strings.
const SettingTypeList = "list"

// SettingTypeSlots is the type of the setting that keeps the order and the visibility of the entries of
// the slots a plugin draws: an object by slot name, each a list of { id, hidden }.
const SettingTypeSlots = "slots"

// SettingTypeNumber is the type of a setting that holds a float64; a listener names one as its port.
const SettingTypeNumber = "number"

// settingTypeBoolean is the type of a setting that stores true or false.
const settingTypeBoolean = CommandArgumentBoolean

func listSettingTypes() []string {
	return []string{settingTypeBoolean, SettingTypeString, SettingTypeNumber, SettingTypeEnum, "range", SettingTypeFile, SettingTypeConnections, SettingTypeList, SettingTypeSlots}
}


// Backend describes the server-side executable of a plugin. A zero IdleStopSeconds takes the idle limit
// of the host. An empty Lifecycle is LifecycleOnDemand. Requires lists the host conditions the process runs under.
type Backend struct {
	Entrypoint      string
	IdleStopSeconds int
	Lifecycle       string
	Requires        []string
}

const (
	// LifecycleOnDemand starts the process when something uses the plugin and stops it after the idle limit.
	LifecycleOnDemand = "onDemand"
	// LifecyclePersistent keeps the process running while the plugin is enabled.
	LifecyclePersistent = "persistent"
)

// IsPersistent reports whether the host keeps the process running.
func (b Backend) IsPersistent() bool {
	return b.Lifecycle == LifecyclePersistent
}

// HasEntrypoint reports whether the backend names a process the host starts.
func (b Backend) HasEntrypoint() bool {
	return strings.TrimSpace(b.Entrypoint) != ""
}

// IsDeclared reports whether the manifest declares the backend: any of its fields is set.
func (b Backend) IsDeclared() bool {
	return b.Entrypoint != "" || b.IdleStopSeconds != 0 || b.Lifecycle != "" || len(b.Requires) > 0
}

// ListIssues returns every rule the backend breaks, one error each.
func (b Backend) ListIssues() []error {
	var issues []error
	if b.IsDeclared() && !b.HasEntrypoint() {
		issues = append(issues, fmt.Errorf("%w: entrypoint cannot be empty", ErrInvalidBackend))
	}
	issues = append(issues, b.listIdleStopIssues()...)
	issues = append(issues, b.listLifecycleIssues()...)
	return append(issues, b.listRequirementIssues()...)
}

func (b Backend) listLifecycleIssues() []error {
	switch {
	case b.Lifecycle != "" && b.Lifecycle != LifecycleOnDemand && b.Lifecycle != LifecyclePersistent:
		return []error{fmt.Errorf("%w: unknown lifecycle %q", ErrInvalidBackend, b.Lifecycle)}
	case b.IsPersistent() && b.IdleStopSeconds != 0:
		return []error{fmt.Errorf("%w: a persistent backend has no idle limit", ErrInvalidBackend)}
	}
	return nil
}

const (
	// MinIdleStopSeconds is the shortest idle limit a manifest may set.
	MinIdleStopSeconds = 30
	// MaxIdleStopSeconds is the longest idle limit a manifest may set.
	MaxIdleStopSeconds = 3600
)

// ErrInvalidIdleStop is an idle limit outside MinIdleStopSeconds and MaxIdleStopSeconds.
var ErrInvalidIdleStop = errors.New("invalid backend idle limit")

// GetIdleStopTime returns how long the process may run without a lease before the host stops it, and
// zero where the manifest sets no limit.
func (b Backend) GetIdleStopTime() time.Duration {
	return time.Duration(b.IdleStopSeconds) * time.Second
}

func (b Backend) listIdleStopIssues() []error {
	if b.IdleStopSeconds == 0 || (b.IdleStopSeconds >= MinIdleStopSeconds && b.IdleStopSeconds <= MaxIdleStopSeconds) {
		return nil
	}
	return []error{fmt.Errorf("%w: idleStopSeconds %d is outside %d to %d", ErrInvalidIdleStop, b.IdleStopSeconds, MinIdleStopSeconds, MaxIdleStopSeconds)}
}

// RequirementIdentity holds while this device has an identity or is restoring or joining one.
const RequirementIdentity = "identity"

// IsKnownRequirement reports whether the host can evaluate the requirement.
func IsKnownRequirement(requirement string) bool {
	return requirement == RequirementIdentity
}

// HasRequirement reports whether the backend requires the condition.
func (b Backend) HasRequirement(requirement string) bool {
	return slices.Contains(b.Requires, requirement)
}

func (b Backend) listRequirementIssues() []error {
	var issues []error
	for i, requirement := range b.Requires {
		switch {
		case !IsKnownRequirement(requirement):
			issues = append(issues, fmt.Errorf("%w: unknown requirement %q", ErrInvalidBackend, requirement))
		case slices.Contains(b.Requires[:i], requirement):
			issues = append(issues, fmt.Errorf("%w: requirement %q is listed twice", ErrInvalidBackend, requirement))
		}
	}
	return issues
}

// Frontend declares that a plugin has a client-side bundle. The bundle is dist/index.js and its
// stylesheet is dist/styles.css in the plugin folder.
type Frontend struct{}

// IsDeclared reports whether the plugin declares a bundle the windows load. A nil Frontend declares none.
func (f *Frontend) IsDeclared() bool {
	return f != nil
}

// Setting declares one configuration field managed by the core host.
type Setting struct {
	Key         string
	Type        string
	Title       string
	Description string
	Details     string
	Group       string
	Default     any
	Palette     bool
	Icon        string
	Options     SettingOptions
	Min         *float64
	Max         *float64
	Step        *float64
	OptionsBy   *OptionsBy
	When        *Condition
	Accept      []string
	Multiple    bool
	Preview     bool
	OptionsFrom string
	Generate    string
	Operations  []string
	Discover    bool
}

// Compute declares the hardware controls a backend honors.
type Compute struct {
	Accelerator bool
	Threads     bool
}

// Manifest is the metadata declaring a plugin's identity, capabilities, and lifecycle: what manifest.json
// holds. manifestjson builds it and returns only a manifest that breaks no rule.
type Manifest struct {
	ID               string
	Name             string
	Version          string
	Protocol         Protocol
	Description      string
	Capabilities     Capabilities
	Targets          Targets
	ActivationEvents ActivationEvents
	Permissions      Permissions
	Dependencies     Dependencies
	Backend          Backend
	Frontend         *Frontend
	Settings         Settings
	Services         Services
	SettingsViews    SettingsViews
	SettingsTabs     SettingsTabs
	SettingGroups    SettingGroups
	Contributes      Contributes
	IsOffByDefault   bool
	Compute          *Compute
	Legal            LegalDocuments
	Warnings         []string
}

// Permissions are the permissions a plugin declares.
type Permissions []string

// Has reports whether the plugin requests the permission.
func (p Permissions) Has(permission string) bool {
	return slices.Contains(p, permission)
}

// ListConnectionsUse returns the operations the permissions connections:use:<operation> name, in the
// order of the permissions.
func (p Permissions) ListConnectionsUse() []string {
	var operations []string
	for _, one := range p {
		if operation, isGrant := ParseConnectionsUse(one); isGrant {
			operations = append(operations, operation)
		}
	}
	return operations
}

// ListIssues returns an error for each permission that is not a permission a manifest may declare.
func (p Permissions) ListIssues() []error {
	var issues []error
	for _, one := range p {
		_, isGrant := ParseConnectionsUse(one)
		if !isGrant && !slices.Contains(ListPluginPermissions(), one) {
			issues = append(issues, fmt.Errorf("%w: %s", ErrInvalidPermission, one))
		}
	}
	return issues
}

// Capabilities are the capabilities the host resolves a plugin by.
type Capabilities []string

// Has reports whether the plugin provides the capability.
func (c Capabilities) Has(capability string) bool {
	return slices.Contains(c, capability)
}

// ListIssues returns an error for each capability that is not a capability a manifest may declare.
func (c Capabilities) ListIssues() []error {
	var issues []error
	for _, one := range c {
		if !slices.Contains(ListPluginCapabilities(), one) {
			issues = append(issues, fmt.Errorf("%w: %s", ErrInvalidCapability, one))
		}
	}
	return issues
}

// Targets are the workspace targets a plugin runs in. No target is every target.
type Targets []string

// CanRunIn reports whether the plugin runs in the workspace target.
func (t Targets) CanRunIn(target string) bool {
	if len(t) == 0 {
		return true
	}
	return slices.Contains(t, target)
}

// Services are the services a plugin serves to the windows.
type Services []string

// Has reports whether the plugin serves the service.
func (s Services) Has(service string) bool {
	if service == "" {
		return false
	}
	return slices.Contains(s, service)
}

// ListIssues returns an error for each service name that is not dotted words or is listed twice.
func (s Services) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, name := range s {
		switch {
		case !manifestServicePattern.MatchString(name):
			issues = append(issues, fmt.Errorf("%w: %q", ErrInvalidService, name))
		case observed[name]:
			issues = append(issues, fmt.Errorf("%w: %q is listed twice", ErrInvalidService, name))
		}
		observed[name] = true
	}
	return issues
}
