import { t } from './t'
import { PERMISSION, type PermissionName } from './vocabulary'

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

/** What a plugin can do with a permission, in plain words. */
export const describePermission = (permission: string): string => {
  const key = KEY_BY_PERMISSION.get(permission)
  if (key !== undefined) return t(key)
  if (permission.startsWith(CONNECTION_PERMISSION))
    return t('permission.connection', {
      operation: permission.slice(CONNECTION_PERMISSION.length),
    })
  return t('permission.unknown')
}
