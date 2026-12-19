export type { CatalogEntry } from './lib/catalogEntry'
export { useCatalogEntries } from './model/catalogEntries'
export {
  createDeclaredCommandsApi,
  type DeclaredCommandsApi,
  type DeclaredCommand,
  type DeclaredKeybinding,
  type DeclaredSlot,
  type ItemListAnswer,
  type ItemListRequest,
} from './api/declaredCommands'
export { createPluginHostApi, type PluginHostApi } from './api/hostClients'
export { createHealthApi, type HealthApi, type PluginHealthItem } from './api/health'
export { createProcessHost } from './api/processes'
export { createLogHost } from './api/logs'
export { createCatalogReader, type CatalogReader } from './api/catalog'
export { getFrontendPluginIds } from './lib/frontendPlugins'
export { createReadmeReader, getPluginPictureRoot, type ReadmeReader } from './api/readme'
export { createAuditReader, type AuditAnswer, type AuditReader } from './api/audits'
export { createReportReader, type ReportAnswer, type ReportReader } from './api/report'
export { PLUGIN_FAILURE_WORDS } from './words'
export { getPaletteId } from './lib/paletteId'
export {
  isHealthActionOffered,
  type HealthActionGate,
} from './lib/healthAction'
export { getNamedTarget, toRunTarget } from './lib/runTarget'
