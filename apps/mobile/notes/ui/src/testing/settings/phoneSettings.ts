/** The settings the plugins of the phone declare and their first values, as the core of `phoneCore.ts` answers them. */
const SYNC = 'md.numen.sync'
const PLEX = 'md.numen.views.plex.graph'
const AGENT = 'md.numen.agents.numen'
const SEARCH = 'test.search-source'

const DECLARED = [
  { owner: SYNC, key: 'downloadOnDemand', type: 'boolean', title: 'Keep big files in the cloud', description: 'Downloads a big file only when you open it' },
  { owner: SYNC, key: 'syncIntervalSeconds', type: 'number', title: 'Sync interval', description: 'Seconds between checks' },
  { owner: PLEX, key: 'lineThickness', type: 'range', title: 'Line thickness', description: 'Width of the lines between notes' },
  { owner: AGENT, key: 'maxSteps', type: 'number', title: 'Max Steps', description: 'Most model requests one task may make' },
] as const

/** The language as the settings of the core declare it. */
export const LANGUAGE_SETTING = {
  key: 'appearance.language',
  type: 'enum',
  title: 'setting.appearance.language',
  description: 'setting.appearance.language.description',
  options: [
    { value: 'system', title: 'setting.system' },
    { value: 'en', title: 'setting.appearance.language.en' },
    { value: 'ru', title: 'setting.appearance.language.ru' },
  ],
}

export const DEFAULT_SETTINGS: Readonly<Record<string, Record<string, unknown>>> = {
  [SYNC]: { downloadOnDemand: true, syncIntervalSeconds: 60 },
  [PLEX]: { lineThickness: 2 },
  [AGENT]: { maxSteps: 25 },
  [SEARCH]: { enabled: true },
}

export const createSettingsAnswer = (settings: Readonly<Record<string, Record<string, unknown>>>, version: number): object => ({
  settingsJson: JSON.stringify(settings),
  version: String(version),
  app: [LANGUAGE_SETTING],
  plugins: [
    ...[SYNC, PLEX, AGENT].map((id) => ({
      id,
      name: id,
      settings: DECLARED.filter((one) => one.owner === id).map(({ owner, ...declared }) => ({
        ...declared,
        valueJson: JSON.stringify(settings[owner][declared.key]),
      })),
    })),
    { id: SEARCH, name: 'Search', capabilities: ['search.source'], isOffByDefault: true },
  ],
})
