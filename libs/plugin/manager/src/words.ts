import type { ContributionSectionKind } from './contributions'
import type { PluginAuditSeverity, PluginAuditStatus } from './plugins'
import type { PluginCheckStatus } from './report'
import type { PluginState } from './state'
import { PERMISSION, type PermissionName } from './vocabulary.ts'

// Stryker disable StringLiteral: interface copy that code never compares
const countFiles = (files: number): string => (files === 1 ? '1 file' : `${files} files`)

const PERMISSION_MEANINGS: Readonly<Record<PermissionName, string>> = {
  [PERMISSION.vaultRead]: 'Read your notes, files and tabs.',
  [PERMISSION.vaultWrite]: 'Change your notes and files, and act for you.',
  [PERMISSION.vaultManage]:
    'Add, rename, remove and open vaults, and add a vault only it writes to.',
  [PERMISSION.linkOpen]: 'Open links in your browser.',
  [PERMISSION.indexRead]: 'Read the titles and the search index of your notes.',
  [PERMISSION.chatRead]: 'List chats and search indexed messages in the open vault.',
  [PERMISSION.searchPolicy]: 'Read and change how strict semantic search is.',
  [PERMISSION.windowFocus]: 'Bring a note or a file into view, and list the open tabs.',
  [PERMISSION.pluginsRead]: 'List the running plugins and their health.',
  [PERMISSION.logsRead]: 'Read the application log.',
  [PERMISSION.historyRead]: 'Read the history of changes to your files.',
  [PERMISSION.historyWrite]: 'Undo changes to your files from their history.',
  [PERMISSION.dependencyFetch]:
    'Download files from addresses it names into the shared folder of downloaded models.',
  [PERMISSION.identity]: 'Use the identity of this device to sign in to Numen services.',
  [PERMISSION.identityLink]:
    'Carry the link of a new device, the removal of a device and the restore of an identity between this device and the account server.',
  [PERMISSION.identityRevoke]:
    'Delay the removal of a device until it records the last changes of the device to its own data.',
  [PERMISSION.audioRead]: 'Hear what you dictate while your dictation goes to it.',
}

const CONNECTION_PERMISSION = 'connections:use:'

/** What a plugin can do with a permission, in plain words. */
export const describePermission = (permission: string): string => {
  const known = new Map<string, string>(Object.entries(PERMISSION_MEANINGS)).get(permission)
  if (known !== undefined) return known
  if (permission.startsWith(CONNECTION_PERMISSION))
    return `Call ${permission.slice(CONNECTION_PERMISSION.length)} through your connections.`
  return 'Access the app does not describe.'
}

const PLUGIN_STATES: Readonly<Record<PluginState, string>> = {
  enabled: 'Running',
  disabled: 'Off',
  stopped: 'Failed to start',
  error: 'Running with an error',
  warning: 'Running with a warning',
  available: 'Not installed',
}

const CONTRIBUTION_KINDS: Readonly<Record<ContributionSectionKind, string>> = {
  settings: 'Settings',
  downloads: 'Downloads',
  artifacts: 'Release artifacts',
  commands: 'Commands',
  keybindings: 'Keybindings',
  tabKinds: 'Tab kinds',
  readers: 'Readers',
  handlers: 'Handlers',
  triggers: 'Triggers',
  textKinds: 'Text kinds',
  noteTypes: 'Note types',
  themes: 'Themes',
  slots: 'Slots',
  listeners: 'Listeners',
  viewCapabilities: 'View capabilities',
  dropHandlers: 'Drop handlers',
  editorExtensions: 'Editor extensions',
  frameOrigins: 'Frame origins',
  connectionTypes: 'Connection types',
  operations: 'Operations',
  licenses: 'Licenses',
  permissions: 'Permissions',
  dependencies: 'Dependencies',
  services: 'Services',
  capabilities: 'Capabilities',
  activationEvents: 'Activation events',
  searchFunctions: 'Search functions',
  tools: 'MCP tools',
}

// The places of a window its slots put their entries in, as the Contributions tab of the site names them.
const SLOT_PLACES: Readonly<Record<string, string>> = {
  titleBar: 'Title bar',
  statusBar: 'Status bar',
  'titleBar.commands': 'Title bar buttons',
  'titleBar.status': 'Title bar',
  'statusBar.left': 'Status bar, left',
  'statusBar.right': 'Status bar, right',
  'tabStrip.context': 'Tab menu',
  'palette.searchResult': 'Search result in the palette',
  'palette.note': 'Command palette',
}

/** The place of a window a slot of the window is, in words; any other slot is its id. */
export const describeSlot = (slot: string): string =>
  new Map<string, string>(Object.entries(SLOT_PLACES)).get(slot) ?? slot

const AUDIT_STATUSES: Readonly<Record<PluginAuditStatus, string>> = {
  pass: 'Passed',
  warn: 'Warning',
  fail: 'Failed',
}

const AUDIT_SEVERITIES: Readonly<Record<PluginAuditSeverity, string>> = {
  critical: 'Critical',
  warning: 'Warning',
  info: 'Note',
}

const CHECK_STATUSES: Readonly<Record<PluginCheckStatus, string>> = {
  pass: 'Passed',
  warn: 'Warning',
  fail: 'Failed',
  info: 'Info',
  skipped: 'Not run',
}

const CHECK_NAMES: Readonly<Record<string, string>> = {
  manifest: 'Manifest',
  license: 'License',
  readme: 'README',
  screenshots: 'Screenshots',
  permissions: 'New permissions',
  artifacts: 'Release artifacts',
  attestation: 'Build provenance',
  audit: 'Code audit',
  vulnerabilities: 'Known vulnerabilities',
  tests: 'Has tests',
  mutation: 'Mutation score ≥ 80%',
  stories: 'Components have stories',
  manual: 'Manual page',
  network: 'Network requests',
}

const ECOSYSTEMS: Readonly<Record<string, string>> = { go: 'Go', npm: 'npm' }

const countOf = (count: number, one: string, many: string): string =>
  `${count} ${count === 1 ? one : many}`

/** UI copy of the plugin list and the plugin page. */
export const PLUGIN_WORDS = {
  settings: 'Settings',
  /** The path at the top of a settings page. */
  path: 'Path',
  /** Controls of a plugin. */
  pluginShowDetails: 'Show details',
  pluginHideDetails: 'Hide details',
  pluginRetry: 'Retry',
  pluginDisable: 'Disable',
  pluginEnable: 'Enable',
  pluginInstall: 'Install',
  pluginActions: 'Plugin actions',
  pluginEnabled: 'Enabled',
  pluginSwitch: (name: string) => `Enabled ${name}`,
  pluginVersion: (version: string) => `v${version}`,
  pluginBadgeOfficial: 'Official',
  pluginBadgeOfficialTitle: 'Built by Numen (Jiva Studio).',
  pluginBadgeVerified: 'Verified build',
  pluginBadgeVerifiedTitle: (commit: string) => `Built from commit ${commit.slice(0, 7)}.`,
  pluginBadgeAuditAlert: 'Security alert',
  pluginBadgeAuditAlertTitle: 'Failed automated code audit.',
  pluginBadgeRevokedTitle: (reason: string) => `This version is revoked: ${reason}`,
  pluginRevoked: (version: string, reason: string) =>
    `Version ${version} is revoked and cannot be enabled: ${reason}`,
  /** The state of a plugin, on its row and on its page. */
  pluginState: PLUGIN_STATES,
  /** The accessible name of a plugin row: its name, and its state where it is not running. */
  pluginRow: (name: string, state: PluginState) =>
    state === 'enabled' ? name : `${name}, ${PLUGIN_STATES[state]}`,
  /** Plugin list and plugin page. */
  noPlugins: 'No plugins installed.',
  application: 'Application',
  plugins: 'Plugins',
  systemSettings: 'System',
  systemSettingsDetail: 'File names and performance',
  appearanceSettings: 'Appearance',
  appearanceSettingsDetail: 'Theme, light or dark, and sizes',
  searchPlugins: 'Search plugins…',
  searchPluginsLabel: 'Search plugins',
  clearSearch: 'Clear search',
  editorSettings: 'Editor',
  editorSettingsDetail: 'Font, line height, line numbers and wrapping',
  searchSettings: 'Search',
  searchSettingsDetail: 'Reranking, limits and results',
  connections: 'Connections',
  connectionsDetail: 'Services and programs for plugins',
  identityAndLicenses: 'Identity and licenses',
  identityAndLicensesDetail: 'Identity, this device and license keys',
  /** The sections of a plugin page, in the order of its tabs. */
  pluginTabs: {
    settings: 'Settings',
    slots: 'Slots',
    about: 'About',
    contributions: 'Contributes',
    quality: 'Quality',
    audit: 'Code audit',
    data: 'Data',
    versions: 'Version history',
  },
  pluginSections: 'Sections',
  contributionKinds: CONTRIBUTION_KINDS,
  noContributions: 'Contributes nothing.',
  sizeUnknown: 'size unknown',
  /** The Code audit tab: the automated code audit the public registry publishes of a plugin. */
  auditStatus: AUDIT_STATUSES,
  auditSeverity: AUDIT_SEVERITIES,
  auditNone: 'No automated code audit has been recorded for this plugin yet.',
  auditUnavailable: 'The code audits of this plugin could not be read.',
  auditOtherVersion: (version: string, audited: string) =>
    `Version ${version} is not audited yet. The latest audit is of version ${audited}.`,
  auditLatest: 'Latest audit',
  auditSummary: 'Summary',
  auditFindings: 'Findings',
  auditEarlier: 'Audits of earlier versions',
  auditFactLabels: {
    version: 'Version',
    auditedAt: 'Audited',
    commit: 'Commit',
    reviewer: 'Reviewed by',
    readShare: 'Code read',
  },
  auditReadShare: (share: number) => `${share}%`,
  noPluginsMatch: (query: string) => `No plugins match “${query}”`,
  noPluginsHint: 'Search by name, description or category, such as agents or readers.',
  /** The folder a plugin keeps in the shown vault, and its deletion. */
  pluginData: 'Plugin data',
  pluginDataDetail: (files: number) => `${countFiles(files)} in the plugin's folder of this vault.`,
  pluginDataDelete: 'Delete data',
  pluginDataAsking: (name: string, files: number) =>
    `Delete ${countFiles(files)} of ${name}? Its texts leave search. This cannot be undone.`,
  pluginDataConfirm: 'Delete',
  pluginDataKeep: 'Keep',
  /** The Quality tab: the checks, tests and dependencies the public registry publishes of a plugin. */
  checks: 'Checks',
  checkStatus: CHECK_STATUSES,
  checkNames: CHECK_NAMES,
  sourceCommit: 'Source commit',
  buildLog: 'Build log',
  tests: 'Tests',
  testRows: {
    tests: 'Tests',
    mutationScore: 'Mutation score',
    coverage: 'Coverage',
    stories: 'Stories',
  },
  testsByAuthor: 'Reported by the author',
  dependencies: 'Dependencies',
  ecosystems: ECOSYSTEMS,
  licenseUnknown: 'license unknown',
  vulnerabilities: 'Vulnerabilities',
  /** The Version history tab: the releases of a plugin and the code audit of each. */
  releaseTitle: (version: string, isInstalled: boolean) =>
    isInstalled ? `${version} · Installed` : version,
  releaseMoreChanges: (count: number) => countOf(count, 'more change', 'more changes'),
  releaseAudit: 'Code audit',
  releaseAuditResult: (status: PluginAuditStatus, findings: number) =>
    `${AUDIT_STATUSES[status]} · ${countOf(findings, 'finding', 'findings')}`,
}
