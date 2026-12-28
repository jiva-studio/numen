import { t } from './t'
import { PERMISSION } from './vocabulary'

const PERMISSION_NAMES = Object.keys(PERMISSION) as readonly (keyof typeof PERMISSION)[]

const CONNECTION_PERMISSION = 'connections:use:'

/** What a plugin can do with a permission, in plain words. */
export const describePermission = (permission: string): string => {
  const name = PERMISSION_NAMES.find((one) => PERMISSION[one] === permission)
  if (name !== undefined) return t(`permission.${name}`)
  if (permission.startsWith(CONNECTION_PERMISSION))
    return t('permission.connection', {
      operation: permission.slice(CONNECTION_PERMISSION.length),
    })
  return t('permission.unknown')
}
