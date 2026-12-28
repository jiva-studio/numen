/**
 * The keys a language file of a plugin names the texts of its manifest by, and the list of the keys one manifest has.
 */

export const MANIFEST_NAME_KEY = 'manifest.name'
export const MANIFEST_DESCRIPTION_KEY = 'manifest.description'
export const MANIFEST_FEATURE_KEY = 'manifest.feature'

export const getCommandTitleKey = (id: string): string => `manifest.commands.${id}.title`

export const getCommandArgumentTitleKey = (id: string, name: string): string =>
  `manifest.commands.${id}.arguments.${name}.title`

export const getCommandAnswerKey = (
  id: string,
  field: 'keeps' | 'retainedNotice' | 'action' | 'detail',
): string => `manifest.commands.${id}.answers.${field}`

export const getHandlerTitleKey = (command: string): string => `manifest.handlers.${command}.title`

/** `target` is the command, the view or the submenu of the entry. */
export const getSlotTitleKey = (slot: string, target: string): string =>
  `manifest.slots.${slot}.${target}.title`

export const getSlotPointTitleKey = (slot: string): string => `manifest.slotPoints.${slot}.title`

export const getTabKindTitleKey = (kind: string): string => `manifest.tabKinds.${kind}.title`

export const getTextKindTitleKey = (kind: string): string => `manifest.textKinds.${kind}.title`

type TitledField = 'title' | 'description'

export const getConnectionTypeKey = (id: string, field: TitledField): string =>
  `manifest.connectionTypes.${id}.${field}`

export const getConnectionFieldKey = (
  place: { readonly type: string; readonly list: 'fields' | 'rowFields'; readonly key: string },
  field: TitledField,
): string => `manifest.connectionTypes.${place.type}.${place.list}.${place.key}.${field}`

export const getOperationTitleKey = (name: string): string => `manifest.operations.${name}.title`

export const getEditorExtensionTitleKey = (id: string): string =>
  `manifest.editorExtensions.${id}.title`

export const getSettingKey = (key: string, field: TitledField | 'details'): string =>
  `manifest.settings.${key}.${field}`

export const getSettingOptionKey = (
  key: string,
  value: string,
  field: 'title' | 'detail',
): string => `manifest.settings.${key}.options.${value}.${field}`

export const getSettingGroupTitleKey = (id: string): string => `manifest.settingGroups.${id}.title`

export const getSettingsTabTitleKey = (id: string): string => `manifest.settingsTabs.${id}.title`

export const getSettingsViewTitleKey = (id: string): string => `manifest.settingsViews.${id}.title`

type Text = string | undefined
type List<T> = readonly T[] | undefined

interface TitledId {
  readonly id: string
  readonly title?: Text
}

interface TitledKind {
  readonly kind: string
  readonly title?: Text
}

interface CommandTexts extends TitledId {
  readonly arguments?: List<{ readonly name: string; readonly title?: Text }>
  readonly answers?: {
    readonly keeps?: Text
    readonly retainedNotice?: Text
    readonly action?: Text
    readonly detail?: Text
  }
}

interface FieldTexts {
  readonly key: string
  readonly title?: Text
  readonly description?: Text
}

interface ConnectionTypeTexts extends TitledId {
  readonly description?: Text
  readonly fields?: List<FieldTexts>
  readonly rowFields?: List<FieldTexts>
}

interface SlotTexts {
  readonly slot: string
  readonly command?: string
  readonly view?: string
  readonly submenu?: string
  readonly title?: Text
}

type Option =
  | string
  | { readonly value: string; readonly title?: Text; readonly detail?: Text }

interface SettingTexts extends FieldTexts {
  readonly details?: Text
  readonly options?: List<Option>
  readonly optionsBy?: { readonly options: Readonly<Record<string, readonly Option[]>> }
}

interface ContributedTexts {
  readonly feature?: Text
  readonly commands?: List<CommandTexts>
  readonly handlers?: List<{ readonly command: string; readonly title?: Text }>
  readonly slots?: List<SlotTexts>
  readonly slotPoints?: List<{ readonly slot: string; readonly title?: Text }>
  readonly tabKinds?: List<TitledKind>
  readonly textKinds?: List<TitledKind>
  readonly connectionTypes?: List<ConnectionTypeTexts>
  readonly operations?: List<{ readonly name: string; readonly title?: Text }>
  readonly editor?: { readonly extensions?: List<TitledId> }
}

/** The texts of a manifest.json; a section the file does not have is absent. */
interface ManifestTexts {
  readonly name?: Text
  readonly description?: Text
  readonly contributes?: ContributedTexts
  readonly settings?: List<SettingTexts>
  readonly settingGroups?: List<TitledId>
  readonly settingsTabs?: List<TitledId>
  readonly settingsViews?: List<TitledId>
}

type Entry = readonly [key: string, text: Text]

const listEntries = <T>(items: List<T>, read: (one: T) => readonly Entry[]): readonly Entry[] =>
  (items ?? []).flatMap(read)

const listCommandEntries = ({
  id,
  title,
  arguments: args,
  answers = {},
}: CommandTexts): readonly Entry[] => [
  [getCommandTitleKey(id), title],
  ...listEntries(args, (one) => [[getCommandArgumentTitleKey(id, one.name), one.title]]),
  [getCommandAnswerKey(id, 'keeps'), answers.keeps],
  [getCommandAnswerKey(id, 'retainedNotice'), answers.retainedNotice],
  [getCommandAnswerKey(id, 'action'), answers.action],
  [getCommandAnswerKey(id, 'detail'), answers.detail],
]

const listConnectionEntries = (type: ConnectionTypeTexts): readonly Entry[] => {
  const listFields = (list: 'fields' | 'rowFields') =>
    listEntries(type[list], ({ key, title, description }) => {
      const place = { type: type.id, list, key }
      return [
        [getConnectionFieldKey(place, 'title'), title],
        [getConnectionFieldKey(place, 'description'), description],
      ]
    })
  return [
    [getConnectionTypeKey(type.id, 'title'), type.title],
    [getConnectionTypeKey(type.id, 'description'), type.description],
    ...listFields('fields'),
    ...listFields('rowFields'),
  ]
}

const listSettingEntries = (setting: SettingTexts): readonly Entry[] => {
  const { key, options = [], optionsBy } = setting
  const all = [...options, ...Object.values(optionsBy?.options ?? {}).flat()]
  return [
    [getSettingKey(key, 'title'), setting.title],
    [getSettingKey(key, 'description'), setting.description],
    [getSettingKey(key, 'details'), setting.details],
    ...listEntries(all, (one) =>
      typeof one === 'string'
        ? []
        : [
            [getSettingOptionKey(key, one.value, 'title'), one.title],
            [getSettingOptionKey(key, one.value, 'detail'), one.detail],
          ],
    ),
  ]
}

const listContributedEntries = (contributes: ContributedTexts): readonly Entry[] => [
  [MANIFEST_FEATURE_KEY, contributes.feature],
  ...listEntries(contributes.commands, listCommandEntries),
  ...listEntries(contributes.handlers, (one) => [[getHandlerTitleKey(one.command), one.title]]),
  ...listEntries(contributes.slots, (one) => [
    [getSlotTitleKey(one.slot, one.command ?? one.view ?? one.submenu ?? ''), one.title],
  ]),
  ...listEntries(contributes.slotPoints, (one) => [[getSlotPointTitleKey(one.slot), one.title]]),
  ...listEntries(contributes.tabKinds, (one) => [[getTabKindTitleKey(one.kind), one.title]]),
  ...listEntries(contributes.textKinds, (one) => [[getTextKindTitleKey(one.kind), one.title]]),
  ...listEntries(contributes.connectionTypes, listConnectionEntries),
  ...listEntries(contributes.operations, (one) => [[getOperationTitleKey(one.name), one.title]]),
  ...listEntries(contributes.editor?.extensions, (one) => [
    [getEditorExtensionTitleKey(one.id), one.title],
  ]),
]

/** The key of every text the manifest has. */
export function listManifestTextKeys(manifest: ManifestTexts): readonly string[] {
  const entries: readonly Entry[] = [
    [MANIFEST_NAME_KEY, manifest.name],
    [MANIFEST_DESCRIPTION_KEY, manifest.description],
    ...listContributedEntries(manifest.contributes ?? {}),
    ...listEntries(manifest.settings, listSettingEntries),
    ...listEntries(manifest.settingGroups, (one) => [[getSettingGroupTitleKey(one.id), one.title]]),
    ...listEntries(manifest.settingsTabs, (one) => [[getSettingsTabTitleKey(one.id), one.title]]),
    ...listEntries(manifest.settingsViews, (one) => [[getSettingsViewTitleKey(one.id), one.title]]),
  ]
  return entries.flatMap(([key, text]) => (text ? [key] : []))
}
