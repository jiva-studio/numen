/**
 * The plugins of the repository as an installation lists them, read from the manifest.json and
 * README.md of every folder under plugins when a story loads. The contributions follow the rules of
 * ListContributions in libs/core/kernel/domain/plugin/contribution.go.
 */
import { setPluginLocales } from '@numen/plugin-host'
import { createTranslator } from '@numen/ui'
import type { CatalogEntry } from '@/entities/plugin'
import { createSettingsStore, type PluginInfo } from '@/entities/settings'
import type { JsonObject, JsonValue } from '@/shared/api/json'
import type {
  PluginContribution,
  PluginContributionItem,
  PluginContributionKind,
  PluginSettingInfo,
  PluginSettingOption,
  PluginSettingOptionsBy,
} from '@numen/plugin-manager'

type Entry = JsonObject

type ManifestSetting = Entry & {
  readonly key: string
  readonly type: PluginSettingInfo['type']
  readonly title: string
  readonly description?: string
  readonly default?: JsonValue
}

type Manifest = Entry & {
  readonly id: string
  readonly name: string
  readonly version: string
  readonly description?: string
  readonly frontend?: JsonValue
  readonly backend?: JsonValue
  readonly capabilities?: readonly string[]
  readonly settings?: readonly ManifestSetting[]
  readonly settingsViews?: PluginInfo['settingsViews']
  readonly settingsTabs?: PluginInfo['settingsTabs']
  readonly settingGroups?: PluginInfo['settingGroups']
  readonly contributes?: Entry & {
    readonly category?: string
    readonly feature?: string
    readonly commands?: readonly Entry[]
    readonly keybindings?: readonly Entry[]
    readonly tabKinds?: readonly Entry[]
  }
}

type Contributes = NonNullable<Manifest['contributes']>

type Field = JsonValue | undefined

const createItem = (text: string, detail = '', keys = ''): PluginContributionItem => ({
  text,
  detail,
  keys,
})

const getText = (value: Field): string => (typeof value === 'string' ? value : '')

const createTitledItem = (title: Field, id: Field): PluginContributionItem =>
  createItem(getText(title) || getText(id), getText(id))

const listCommands = (contributes: NonNullable<Manifest['contributes']>) => {
  const keys = new Map<string, string>()
  for (const one of contributes.keybindings ?? []) {
    const command = getText(one.command)
    if (!keys.has(command)) keys.set(command, getText(one.key))
  }
  return (contributes.commands ?? []).map((one) =>
    createItem(
      getText(one.title) || getText(one.id),
      getText(one.id),
      keys.get(getText(one.id)) ?? '',
    ),
  )
}

const listForeignKeybindings = (contributes: NonNullable<Manifest['contributes']>) => {
  const declared = new Set((contributes.commands ?? []).map((one) => getText(one.id)))
  return (contributes.keybindings ?? [])
    .filter((one) => !declared.has(getText(one.command)))
    .map((one) => createItem(getText(one.command), '', getText(one.key)))
}

const getSlotTarget = (one: Entry): string =>
  getText(one.command) || getText(one.view) || getText(one.submenu)

const getListenerPort = (one: Entry): string =>
  getText(one.portSetting) || (one.port ? String(one.port) : '')

const getList = (value: Field): readonly string[] => (Array.isArray(value) ? value.map(String) : [])

const asEntry = (value: Field): Entry =>
  typeof value === 'object' && value !== null && !Array.isArray(value) ? (value as Entry) : {}

const asList = (value: Field): readonly Entry[] => (Array.isArray(value) ? value.map(asEntry) : [])

const getCommandTitle = (contributes: Contributes, command: string): string => {
  if (!command) return ''
  const declared = (contributes.commands ?? []).find((one) => getText(one.id) === command)
  const handler = asList(contributes.handlers).find((one) => getText(one.command) === command)
  return getText(declared?.title) || getText(handler?.title)
}

const getSlotEntryTitle = (contributes: Contributes, one: Entry): string =>
  getText(one.title) || getCommandTitle(contributes, getText(one.command)) || getSlotTarget(one)

type ToItem = (one: JsonValue) => PluginContributionItem

const fromEntry =
  (read: (one: Entry) => PluginContributionItem): ToItem =>
  (one) =>
    read(asEntry(one))

const fromText: ToItem = (one) => createItem(getText(one))

const getContributionKinds = (
  contributes: Contributes,
): readonly (readonly [PluginContributionKind, ToItem])[] => [
  ['tabKinds', fromEntry((one) => createTitledItem(one.title, one.kind))],
  [
    'readers',
    fromEntry((one) => createItem(getText(one.id), getList(one.contentTypes).join(', '))),
  ],
  ['handlers', fromEntry((one) => createTitledItem(one.title, one.command))],
  ['triggers', fromEntry((one) => createItem(getText(one.event), getText(one.command)))],
  ['textKinds', fromEntry((one) => createTitledItem(one.title, one.kind))],
  ['noteTypes', fromEntry((one) => createItem(getText(one.type)))],
  ['themes', fromEntry((one) => createTitledItem(one.name, one.id))],
  ['slots', fromEntry((one) => createItem(getText(one.slot), getSlotEntryTitle(contributes, one)))],
  ['listeners', fromEntry((one) => createItem(getText(one.name), getListenerPort(one)))],
  ['viewCapabilities', fromText],
  ['dropHandlers', fromEntry((one) => createItem(getList(one.types).join(', ')))],
  ['frameOrigins', fromText],
  ['connectionTypes', fromEntry((one) => createTitledItem(one.title, one.id))],
  ['operations', fromEntry((one) => createTitledItem(one.title, one.name))],
  ['licenses', fromEntry((one) => createTitledItem(one.title, one.id))],
]

/** The lists at the top of a manifest that a page shows with the contributions. */
const MANIFEST_KINDS: readonly (readonly [PluginContributionKind, ToItem])[] = [
  ['permissions', fromText],
  ['dependencies', fromEntry((one) => createItem(getText(one.id), getText(one.kind)))],
  ['services', fromText],
  ['capabilities', fromText],
  ['activationEvents', fromEntry((one) => createItem(getText(one.event), getText(one.when)))],
]

const listItems = (source: Entry, key: string, toItem: ToItem) => {
  const list = source[key]
  return Array.isArray(list) ? list.map((one: JsonValue) => toItem(one)) : []
}

const listContributions = (manifest: Manifest): readonly PluginContribution[] => {
  const contributes = manifest.contributes ?? {}
  const sections: (readonly [PluginContributionKind, readonly PluginContributionItem[]])[] = [
    ['commands', listCommands(contributes)],
    ['keybindings', listForeignKeybindings(contributes)],
    ...getContributionKinds(contributes).map(
      ([kind, toItem]) => [kind, listItems(contributes, kind, toItem)] as const,
    ),
    ...MANIFEST_KINDS.map(([kind, toItem]) => [kind, listItems(manifest, kind, toItem)] as const),
  ]
  return sections.filter(([, items]) => items.length > 0).map(([kind, items]) => ({ kind, items }))
}

const readOption = (option: JsonValue): PluginSettingOption => {
  if (typeof option !== 'object' || option === null)
    return { value: String(option), title: String(option), detail: '' }
  const entry = asEntry(option)
  const value = String(entry.value)
  const when = getText(entry.when)
  return {
    value,
    title: getText(entry.title) || value,
    detail: getText(entry.detail),
    ...(when ? { when } : {}),
  }
}

const readOptions = (list: JsonValue): readonly PluginSettingOption[] =>
  Array.isArray(list) ? list.map(readOption) : []

const readOptionsBy = (value: JsonValue): PluginSettingOptionsBy => {
  const entry = asEntry(value)
  return {
    setting: getText(entry.setting),
    options: Object.fromEntries(
      Object.entries(asEntry(entry.options)).map(([key, list]) => [key, readOptions(list)]),
    ),
  }
}

const COPIED_FIELDS = [
  'details',
  'group',
  'palette',
  'icon',
  'when',
  'accept',
  'multiple',
  'min',
  'max',
  'step',
  'preview',
  'optionsFrom',
  'operations',
]

/** The fields whose options the manifest may write as a bare value, each with how it reads them. */
type ReadOptions = (value: JsonValue) => readonly PluginSettingOption[] | PluginSettingOptionsBy

const OPTION_FIELDS: Readonly<Record<string, ReadOptions>> = {
  options: readOptions,
  optionsBy: readOptionsBy,
}

const readSetting = (setting: ManifestSetting): PluginSettingInfo => ({
  key: setting.key,
  type: setting.type,
  title: setting.title,
  description: setting.description ?? '',
  default: setting.default,
  ...Object.fromEntries(
    Object.entries(OPTION_FIELDS).flatMap(([field, read]) => {
      const value = setting[field]
      return value === undefined ? [] : [[field, read(value)]]
    }),
  ),
  ...Object.fromEntries(
    COPIED_FIELDS.filter((field) => setting[field] !== undefined).map((field) => [
      field,
      setting[field],
    ]),
  ),
})

const readPlugin = (manifest: Manifest): PluginInfo => ({
  id: manifest.id,
  name: manifest.name,
  version: manifest.version,
  description: manifest.description ?? '',
  isActive: true,
  hasFrontend: manifest.frontend !== undefined,
  hasBackend: manifest.backend !== undefined,
  capabilities: manifest.capabilities ?? [],
  settings: (manifest.settings ?? []).map(readSetting),
  settingsViews: manifest.settingsViews ?? [],
  settingsTabs: manifest.settingsTabs ?? [],
  settingGroups: manifest.settingGroups ?? [],
  contributions: listContributions(manifest),
})

const readCatalogEntry = (manifest: Manifest): CatalogEntry => ({
  id: manifest.id,
  name: manifest.name,
  version: manifest.version,
  description: manifest.description ?? '',
  category: manifest.contributes?.category ?? '',
  feature: manifest.contributes?.feature ?? '',
  tabKinds: (manifest.contributes?.tabKinds ?? []).map((one) => getText(one.kind)),
  isAvailable: false,
  provenance: {
    commit: 'a0dd357ac',
    commitUrl: 'https://github.com/jiva-studio/numen/tree/a0dd357ac',
  },
})

const MANIFESTS = import.meta.glob<Manifest>('../../../../../../../plugins/*/manifest.json', {
  eager: true,
  import: 'default',
})
const LOCALES = import.meta.glob<string>('../../../../../../../plugins/*/locales/*.json', {
  eager: true,
  query: '?raw',
  import: 'default',
})
const READMES = import.meta.glob<string>('../../../../../../../plugins/*/README.md', {
  eager: true,
  query: '?raw',
  import: 'default',
})

const readLocales = (folder: string): Readonly<Record<string, string>> =>
  Object.fromEntries(
    Object.entries(LOCALES)
      .filter(([file]) => file.startsWith(`${folder}locales/`))
      .map(([file, text]) => [file.slice(`${folder}locales/`.length, -'.json'.length), text]),
  )

/** The manifests in the order of their folders, each with the README of its folder. */
const SHIPPED = Object.keys(MANIFESTS)
  .sort()
  .map((file) => ({
    manifest: MANIFESTS[file] as Manifest,
    locales: readLocales(file.slice(0, -'manifest.json'.length)),
    readme: READMES[file.replace(/manifest\.json$/, 'README.md')],
  }))

const store = createSettingsStore(
  {
    getSettings: () =>
      Promise.resolve({
        written: '{}',
        path: '',
        version: 1n,
        plugins: SHIPPED.map((one) => readPlugin(one.manifest)),
        app: [],
        appGroups: [],
      }),
    updateSettings: () => Promise.reject(new Error('the shipped plugins are read only')),
  },
  () => undefined,
)
void store.start()

/** The plugins as the settings store gives them to the pages, empty until the module that imports them has run. */
export const SHIPPED_PLUGINS = store.state.plugins

/** Sets the texts of the shipped plugins, as the window does with the answer of the core. */
export const setShippedLocales = (): void =>
  setPluginLocales(
    SHIPPED.map((one) => ({ id: one.manifest.id, locales: one.locales })),
    createTranslator,
  )

export const SHIPPED_CATALOG: readonly CatalogEntry[] = SHIPPED.map((one) =>
  readCatalogEntry(one.manifest),
)

export const SHIPPED_READMES: Readonly<Record<string, string>> = Object.fromEntries(
  SHIPPED.flatMap((one) => (one.readme === undefined ? [] : [[one.manifest.id, one.readme]])),
)
