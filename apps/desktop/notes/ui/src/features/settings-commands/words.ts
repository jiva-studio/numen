/**
 * The words the window appearance reports in.
 */
// Stryker disable StringLiteral: interface copy that code never compares
import type { AppearanceWords } from '@/entities/settings'

export const APPEARANCE_WORDS: AppearanceWords = {
  unlisted: 'Themes unavailable',
  themeUnreadable: 'Theme unreadable',
}

/** The words of the commands over the plugins. */
export const PLUGIN_COMMAND_WORDS = {
  enablePlugin: 'Enable plugin',
} as const
