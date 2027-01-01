import { splitLeadingEmoji } from '@numen/ui'
import type { JsonValue } from '@numen/plugin-sdk'

export type VaultPosition = 'center' | 'left'

export const VAULT_POSITION_SETTING = 'vaultPosition'

export function readVaultPositionSetting(value: JsonValue | undefined): VaultPosition {
  return value === 'left' ? 'left' : 'center'
}

/**
 * The middle title includes the application name. Both positions show the vault name
 * with its leading emoji as an icon.
 */
export interface TitleParts {
  readonly app: string
  readonly emoji: string
  readonly vault: string
}

/** Takes the title of the window apart: the application, and the vault split as every vault list splits it. */
export function getTitleParts(
  appName: string,
  vaultName: string,
  position: VaultPosition,
): TitleParts {
  const name = vaultName.trim()
  if (name === '') return { app: position === 'center' ? appName : '', emoji: '', vault: '' }
  const { emoji, label } = splitLeadingEmoji(name)
  return { app: position === 'center' ? `${appName} — ` : '', emoji, vault: label }
}

/** The tooltip of a command: its title and, where it has one, its shortcut. */
export function formatTooltip(title: string, shortcut: string): string {
  return shortcut === '' ? title : `${title} (${shortcut})`
}
