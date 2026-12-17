export type AppSettingPage = 'system' | 'appearance' | 'editor' | 'search'

const PREFIXES = {
  appearance: 'appearance.',
  editor: 'editor.',
  search: 'search.',
} as const

/** The page of the shell settings a setting of the owner `app` is drawn on, from the prefix of its key. */
export function getAppSettingPage(key: string): AppSettingPage {
  if (key.startsWith(PREFIXES.appearance)) return 'appearance'
  if (key.startsWith(PREFIXES.editor)) return 'editor'
  if (key.startsWith(PREFIXES.search)) return 'search'
  return 'system'
}
