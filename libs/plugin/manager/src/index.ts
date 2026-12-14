/** The plugin list and the plugin page: data in by props, answers out as events. */
import './styles.css'

export { default as PluginsList } from './PluginsList.vue'
export { default as PluginDetail } from './PluginDetail.vue'
export { default as NavigationRow } from './NavigationRow.vue'
export { default as PluginSearch } from './PluginSearch.vue'
export { default as SettingsPage } from './SettingsPage.vue'
export { default as PluginSettingsCard } from './PluginSettingsCard.vue'
export type { PluginDetailProps, PluginReadme } from './PluginDetail.types'
export type { ContributedTab } from './tabs'
export {
  createManagedPlugins,
  isInstalled,
  isOfficialPlugin,
  OFFICIAL_PLUGIN_PREFIX,
  OTHER_CATEGORY,
  type ManagedPlugin,
  type PluginListing,
  type PluginAudit,
  type PluginAuditFinding,
  type PluginAuditSeverity,
  type PluginAuditStatus,
  type PluginProvenance,
  type PluginRevocation,
} from './plugins'
export type {
  PluginArtifact,
  PluginCheck,
  PluginCheckStatus,
  PluginDependencies,
  PluginDependency,
  PluginDownload,
  PluginDownloadFile,
  PluginQuality,
  PluginQualityKind,
  PluginQualityTarget,
  PluginRelease,
  PluginReport,
  PluginVulnerability,
} from './report'
export type {
  PluginContribution,
  PluginContributionItem,
  PluginContributionKind,
  PluginHealth,
  PluginInfo,
  PluginReader,
  PluginSettingCondition,
  PluginSettingInfo,
  SettingValue,
  PluginSettingOption,
  PluginSettingOptionsBy,
  PluginSettingGroupInfo,
  PluginSettingsViewInfo,
  PluginSettingsTabInfo,
} from './pluginInfo'
export { SETTING_TYPE } from './vocabulary'
export {
  formatCategoryLabel,
  getFilteredPluginItems,
  getPluginCategory,
  isPluginQueryMatch,
  parsePluginQuery,
  type FlatPluginItem,
  type ParsedPluginQuery,
  type PluginFilterContext,
} from './filter'
export {
  getPluginState,
  getStartItem,
  getWorstItem,
  START_HEALTH_KEY,
  type PluginState,
} from './state'
export { getReadmeText } from './readme'
export { PLUGIN_WORDS } from './words'
