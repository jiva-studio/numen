import type { PermissionName } from './vocabulary'

const PERMISSION_KEYS = {
  'vault:read': 'permission.vaultRead',
  'vault:write': 'permission.vaultWrite',
  'vault:manage': 'permission.vaultManage',
  'link:open': 'permission.linkOpen',
  'index:read': 'permission.indexRead',
  'search:policy': 'permission.searchPolicy',
  'window:focus': 'permission.windowFocus',
  'plugins:read': 'permission.pluginsRead',
  'logs:read': 'permission.logsRead',
  'history:read': 'permission.historyRead',
  'history:write': 'permission.historyWrite',
  'dependency:fetch': 'permission.dependencyFetch',
  identity: 'permission.identity',
  'identity:link': 'permission.identityLink',
  'identity:revoke': 'permission.identityRevoke',
  'audio:read': 'permission.audioRead',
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
