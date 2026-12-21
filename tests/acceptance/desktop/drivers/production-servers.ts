/** Keeps every application of a scenario off the servers of Numen in production: a scenario talks to the stand or to nothing. */
import fs from 'node:fs'
import path from 'node:path'

type SettingValue = string | number | boolean
export type PluginSettings = Readonly<Record<string, Readonly<Record<string, SettingValue>>>>

/** A setting of a plugin whose default is a server of Numen in production. */
export interface ProductionServer {
  readonly pluginId: string
  readonly key: string
  readonly address: string
}

interface ManifestSetting {
  readonly key?: unknown
  readonly default?: unknown
}

interface Manifest {
  readonly id?: unknown
  readonly settings?: readonly ManifestSetting[]
}

/** The discard port of the loopback interface: nothing listens there, so a request to it fails at once. */
export const UNREACHABLE_SERVER = 'http://127.0.0.1:9'

const PRODUCTION_DOMAIN = 'numen.md'

/** Whether the value is an address on numen.md or on a host under it. */
export const isProductionAddress = (value: unknown): value is string => {
  if (typeof value !== 'string') return false
  let host: string
  try {
    host = new URL(value).hostname
  } catch {
    return false
  }
  return host === PRODUCTION_DOMAIN || host.endsWith(`.${PRODUCTION_DOMAIN}`)
}

const readManifest = (file: string): Manifest | undefined => {
  if (!fs.existsSync(file)) return undefined
  return JSON.parse(fs.readFileSync(file, 'utf8')) as Manifest
}

/** The settings of the plugins in the folder whose manifest default is a server of Numen in production. */
export const listProductionServers = (pluginsFolder: string): ProductionServer[] =>
  fs
    .readdirSync(pluginsFolder, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .flatMap((entry) => {
      const manifest = readManifest(path.join(pluginsFolder, entry.name, 'manifest.json'))
      if (manifest === undefined || typeof manifest.id !== 'string') return []
      const pluginId = manifest.id
      return (manifest.settings ?? []).flatMap((setting) =>
        typeof setting.key === 'string' && isProductionAddress(setting.default)
          ? [{ pluginId, key: setting.key, address: setting.default }]
          : [],
      )
    })

/** The plugin settings of a scenario, with every production server it does not name pointed at UNREACHABLE_SERVER. */
export const keepOffProduction = (servers: readonly ProductionServer[], named: PluginSettings): PluginSettings => {
  const kept: Record<string, Record<string, SettingValue>> = {}
  for (const server of servers) kept[server.pluginId] = { ...kept[server.pluginId], [server.key]: UNREACHABLE_SERVER }
  for (const [pluginId, values] of Object.entries(named)) kept[pluginId] = { ...kept[pluginId], ...values }
  return kept
}

const isPluginValues = (values: unknown): values is Readonly<Record<string, unknown>> =>
  values !== null && typeof values === 'object' && !Array.isArray(values)

const listNamedProduction = (settings: Readonly<Record<string, unknown>>): string[] =>
  Object.entries(settings).flatMap(([pluginId, values]) =>
    isPluginValues(values)
      ? Object.entries(values).flatMap(([key, value]) => (isProductionAddress(value) ? [`${pluginId}.${key} = ${value}`] : []))
      : [],
  )

const listDefaultProduction = (servers: readonly ProductionServer[], settings: Readonly<Record<string, unknown>>): string[] =>
  servers.flatMap((server) => {
    const values = settings[server.pluginId]
    return isPluginValues(values) && values[server.key] !== undefined ? [] : [`${server.pluginId}.${server.key} = ${server.address} (the default)`]
  })

/** Throws when a setting of the settings file, or the default of one it leaves unset, is a server of Numen in production. */
export const assertNoProductionServer = (servers: readonly ProductionServer[], settings: Readonly<Record<string, unknown>>): void => {
  const reached = [...listNamedProduction(settings), ...listDefaultProduction(servers, settings)]
  if (reached.length > 0) {
    throw new Error(`a scenario must not reach the servers of Numen in production; set these to the stand or to ${UNREACHABLE_SERVER}: ${reached.join(', ')}`)
  }
}
