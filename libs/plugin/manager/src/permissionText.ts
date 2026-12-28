import { PERMISSION, type PermissionName } from './vocabulary.ts'

const PERMISSION_KEYS = {
  [PERMISSION.vaultRead]: 'permission.vaultRead',
  [PERMISSION.vaultWrite]: 'permission.vaultWrite',
  [PERMISSION.vaultManage]: 'permission.vaultManage',
  [PERMISSION.linkOpen]: 'permission.linkOpen',
  [PERMISSION.indexRead]: 'permission.indexRead',
  [PERMISSION.searchPolicy]: 'permission.searchPolicy',
  [PERMISSION.windowFocus]: 'permission.windowFocus',
  [PERMISSION.pluginsRead]: 'permission.pluginsRead',
  [PERMISSION.logsRead]: 'permission.logsRead',
  [PERMISSION.historyRead]: 'permission.historyRead',
  [PERMISSION.historyWrite]: 'permission.historyWrite',
  [PERMISSION.dependencyFetch]: 'permission.dependencyFetch',
  [PERMISSION.identity]: 'permission.identity',
  [PERMISSION.identityLink]: 'permission.identityLink',
  [PERMISSION.identityRevoke]: 'permission.identityRevoke',
  [PERMISSION.audioRead]: 'permission.audioRead',
} as const satisfies Readonly<Record<PermissionName, string>>

const KEY_BY_PERMISSION = new Map<string, (typeof PERMISSION_KEYS)[PermissionName]>(
  Object.entries(PERMISSION_KEYS),
)

const CONNECTION_PERMISSION = 'connections:use:'

/** The key in the locale files of the text of a permission, and the params of the text. */
export const getPermissionText = (permission: string) => {
  const key = KEY_BY_PERMISSION.get(permission)
  if (key !== undefined) return { key, params: {} }
  if (permission.startsWith(CONNECTION_PERMISSION))
    return {
      key: 'permission.connection' as const,
      params: { operation: permission.slice(CONNECTION_PERMISSION.length) },
    }
  return { key: 'permission.unknown' as const, params: {} }
}
