import { splitLeadingEmoji } from '@numen/ui'

/**
 * The title of the window in three parts: the application with the dash before the vault, the emoji
 * the vault name starts with, drawn as its icon, and the rest of the vault name. The application alone
 * when no vault is open.
 */
export interface TitleParts {
  readonly app: string
  readonly emoji: string
  readonly vault: string
}

/** Takes the title of the window apart: the application, and the vault split as every vault list splits it. */
export function getTitleParts(appName: string, vaultName: string): TitleParts {
  const name = vaultName.trim()
  if (name === '') return { app: appName, emoji: '', vault: '' }
  const { emoji, label } = splitLeadingEmoji(name)
  return { app: `${appName} — `, emoji, vault: label }
}

/** The tooltip of a command: its title and, where it has one, its shortcut. */
export function formatTooltip(title: string, shortcut: string): string {
  return shortcut === '' ? title : `${title} (${shortcut})`
}
