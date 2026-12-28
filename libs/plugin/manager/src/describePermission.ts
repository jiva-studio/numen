import { getPermissionText } from './permissionText'
import { t } from './t'

/** What a plugin can do with a permission, in plain words. */
export const describePermission = (permission: string): string => {
  const { key, params } = getPermissionText(permission)
  return t(key, params)
}
