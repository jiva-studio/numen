/**
 * The settings of the vault: what is in force, what is written, the changes that follow, and the
 * operations on a plugin that belong to its page. Each answer is mapped into the types of this
 * entity.
 */
import {
  PLUGIN_CONTRIBUTION_KIND,
  WIRE_ERROR_CODE,
  type PluginContributionKindValue,
} from '@numen/core-client'
import coreEnglish from '@numen/core-locales/en.json?raw'
import { getPluginText, setPluginLocales } from '@numen/plugin-host'
import { asFailure, asValue, ReportedError, type Result } from '@numen/result'
import { createTranslator } from '@numen/ui'
import type { WindowClients } from '@/shared/api/clients'
import type { JsonValue } from '@/shared/api/json'
import { t } from '@/shared/lib/t'
import type {
  Configuration,
  PluginContribution,
  PluginContributionKind,
  PluginSettingCondition,
  PluginSettingInfo,
  SettingEdit,
} from '../lib/configuration'

/** The texts of the core, under no plugin. */
const CORE_TEXTS = {
  id: '',
  locales: {
    en: coreEnglish,
    // Stryker disable StringLiteral,BooleanLiteral,ObjectLiteral: Vite requires literal glob arguments
    ...import.meta.glob<string>('@numen/core-locales/*.json', {
      eager: true,
      query: '?raw',
      import: 'default',
    }),
    // Stryker restore StringLiteral,BooleanLiteral,ObjectLiteral
  },
}

const setTexts = (plugins: Parameters<typeof setPluginLocales>[0]): void =>
  setPluginLocales([...plugins, CORE_TEXTS], createTranslator)

const readOption = (one: { value: string; title: string; detail: string; when: string }) => ({
  value: one.value,
  title: one.title,
  detail: one.detail,
  when: one.when,
})

const readCondition = (
  when: { setting: string; is: readonly string[] } | undefined,
): PluginSettingCondition | undefined =>
  when ? { setting: when.setting, is: [...when.is] } : undefined

type ServedSettings = Awaited<ReturnType<WindowClients['settingsService']['getSettings']>>
type ServedPlugin = NonNullable<ServedSettings['plugins']>[number]
type ServedSetting = NonNullable<ServedPlugin['settings']>[number]
type ServedContribution = NonNullable<ServedPlugin['contributions']>[number]

type ContributionKinds = Record<PluginContributionKindValue, PluginContributionKind | null>

const CONTRIBUTION_KINDS: Readonly<ContributionKinds> = {
  [PLUGIN_CONTRIBUTION_KIND.UNSPECIFIED]: null,
  [PLUGIN_CONTRIBUTION_KIND.COMMANDS]: 'commands',
  [PLUGIN_CONTRIBUTION_KIND.KEYBINDINGS]: 'keybindings',
  [PLUGIN_CONTRIBUTION_KIND.TAB_KINDS]: 'tabKinds',
  [PLUGIN_CONTRIBUTION_KIND.READERS]: 'readers',
  [PLUGIN_CONTRIBUTION_KIND.HANDLERS]: 'handlers',
  [PLUGIN_CONTRIBUTION_KIND.TRIGGERS]: 'triggers',
  [PLUGIN_CONTRIBUTION_KIND.TEXT_KINDS]: 'textKinds',
  [PLUGIN_CONTRIBUTION_KIND.NOTE_TYPES]: 'noteTypes',
  [PLUGIN_CONTRIBUTION_KIND.THEMES]: 'themes',
  [PLUGIN_CONTRIBUTION_KIND.SLOTS]: 'slots',
  [PLUGIN_CONTRIBUTION_KIND.LISTENERS]: 'listeners',
  [PLUGIN_CONTRIBUTION_KIND.VIEW_CAPABILITIES]: 'viewCapabilities',
  [PLUGIN_CONTRIBUTION_KIND.DROP_HANDLERS]: 'dropHandlers',
  [PLUGIN_CONTRIBUTION_KIND.FRAME_ORIGINS]: 'frameOrigins',
  [PLUGIN_CONTRIBUTION_KIND.CONNECTION_TYPES]: 'connectionTypes',
  [PLUGIN_CONTRIBUTION_KIND.OPERATIONS]: 'operations',
  [PLUGIN_CONTRIBUTION_KIND.LICENSES]: 'licenses',
  [PLUGIN_CONTRIBUTION_KIND.PERMISSIONS]: 'permissions',
  [PLUGIN_CONTRIBUTION_KIND.DEPENDENCIES]: 'dependencies',
  [PLUGIN_CONTRIBUTION_KIND.SERVICES]: 'services',
  [PLUGIN_CONTRIBUTION_KIND.CAPABILITIES]: 'capabilities',
  [PLUGIN_CONTRIBUTION_KIND.ACTIVATION_EVENTS]: 'activationEvents',
  [PLUGIN_CONTRIBUTION_KIND.SEARCH_FUNCTIONS]: 'searchFunctions',
  [PLUGIN_CONTRIBUTION_KIND.TOOLS]: 'tools',
  [PLUGIN_CONTRIBUTION_KIND.EDITOR_EXTENSIONS]: 'editorExtensions',
}

const readContributionItem = (item: ServedContribution['items'][number]) => ({
  text: item.text,
  detail: item.detail,
  keys: item.keys,
})

const readContributions = (served: readonly ServedContribution[]): readonly PluginContribution[] =>
  served.flatMap((one) => {
    const kind = CONTRIBUTION_KINDS[one.kind]
    return kind === null ? [] : [{ kind, items: one.items.map(readContributionItem) }]
  })

const readJson = (text: string): JsonValue | undefined => {
  // Stryker disable next-line ConditionalExpression: empty text fails JSON.parse and leaves the
  // value undefined
  if (!text) return undefined
  /* Stryker disable BlockStatement: the value is already undefined when JSON.parse throws */
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
  /* Stryker restore BlockStatement */
}

const readLabels = (s: ServedSetting) => ({
  ...(s.details ? { details: s.details } : {}),
  ...(s.group ? { group: s.group } : {}),
  ...(s.icon ? { icon: s.icon } : {}),
})

const readPluginSetting = (s: ServedSetting): PluginSettingInfo => {
  const defaultValue = readJson(s.defaultJson)
  return {
    key: s.key,
    type: s.type as PluginSettingInfo['type'],
    title: s.title,
    description: s.description,
    ...readLabels(s),
    default: defaultValue,
    palette: s.isPalette,
    options: s.options.length > 0 ? s.options.map(readOption) : undefined,
    optionsBy: s.optionsBy
      ? {
          setting: s.optionsBy.setting,
          options: Object.fromEntries(
            Object.entries(s.optionsBy.options).map(([value, list]) => [
              value,
              list.options.map(readOption),
            ]),
          ),
        }
      : undefined,
    when: readCondition(s.when),
    accept: s.accept,
    ...(s.isMultiple ? { multiple: true } : {}),
    ...(s.isPreview ? { preview: true } : {}),
    ...(s.optionsFrom ? { optionsFrom: s.optionsFrom } : {}),
    ...(s.operations.length > 0 ? { operations: s.operations } : {}),
    ...(s.isDiscover ? { discover: true } : {}),
    min: s.min,
    max: s.max,
    step: s.step,
    activeOptions: s.activeOptions.map(readOption),
    isShown: Boolean(s.isShown),
    value: readJson(s.valueJson),
  }
}

/** What the picker of a plugin setting of type file or folder answered. */
interface ChosenPath {
  readonly path: string
  readonly isChosen: boolean
  readonly problem: string
}

/** Every setting after a write, and the version of that state. */
export interface SettingsWritten {
  readonly written: string
  readonly version: bigint
}

/** Plugin data deletion uses the vault that was open when the window started. */
export const createSettingsApi = (
  settingsService: WindowClients['settingsService'],
  pluginProcessService: WindowClients['pluginProcessService'],
  pluginData: WindowClients['pluginData'],
  getOpeningVaultId: () => string,
) => {
  // The core reports its tasks and failures before the settings are read, and also when they cannot be.
  setTexts([])

  /**
   * The settings that changed, until the signal aborts: a write by this window, another window, a
   * plugin or the palette, and an edit of the file by hand. Each batch holds the settings that
   * changed together, named by their declared path, with the value each now holds as JSON. The
   * stream opens with an empty batch, which the window ignores.
   */
  async function* watchSettings(signal: AbortSignal): AsyncGenerator<readonly SettingEdit[]> {
    for await (const update of settingsService.watchSettings({}, { signal })) {
      yield update.settings.map((one) => ({ at: [...one.keyPath], value: one.value }))
    }
  }

  return {
    watchSettings,

    /** Every setting currently. */
    getSettings: async (): Promise<Configuration> => {
      const answer = await settingsService.getSettings({})
      setTexts(answer.plugins)
      return {
        written: answer.settingsJson,
        path: answer.path,
        version: answer.version,
        plugins: answer.plugins.map((p) => ({
          id: p.id,
          name: p.name,
          version: p.version,
          description: p.description,
          isActive: p.isActive,
          capabilities: p.capabilities,
          hasFrontend: p.hasFrontend,
          hasBackend: p.hasBackend,
          readers: p.readers.map((one) => ({ id: one.id, extensions: one.extensions })),
          settingsViews: p.settingsViews.map((one) => ({
            id: one.id,
            title: one.title,
            page: one.page,
            tab: one.tab,
          })),
          settingsTabs: p.settingsTabs.map((one) => ({ id: one.id, title: one.title })),
          settingGroups: p.settingGroups.map((one) => ({ id: one.id, title: one.title })),
          contributions: readContributions(p.contributions),
          ...(p.compute && { compute: { accelerator: p.compute.accelerator, threads: p.compute.threads } }),
          isOffByDefault: p.isOffByDefault,
          settings: p.settings.map(readPluginSetting),
        })),
        app: answer.app.map(readPluginSetting),
        appGroups: answer.appGroups.map((one) => ({ id: one.id, title: one.title })),
      }
    },

    /** The settings written, answered with every setting after the write and its version. */
    updateSettings: async (edits: readonly SettingEdit[]): Promise<SettingsWritten> => {
      const answer = await settingsService.writeSettings({
        settings: edits.map((one) => ({ keyPath: [...one.at], value: one.value })),
      })
      return { written: answer.settingsJson, version: answer.version }
    },

    /**
     * Opens the system picker for a plugin setting of type file or folder, and writes the selected
     * path.
     */
    choosePluginPath: async (pluginId: string, key: string): Promise<ChosenPath> => {
      const answer = await settingsService.choosePluginPath({ pluginId, key })
      const problem = getPluginText(pluginId, answer.problem, {})
      return { path: answer.path, isChosen: answer.isChosen, problem }
    },

    /**
     * A plugin whose last start failed, started once more. A failure is why it failed again.
     */
    retryPlugin: async (pluginId: string): Promise<Result<null, string>> => {
      const { error, detail } = await pluginProcessService.retryPlugin({ pluginId })
      return error === WIRE_ERROR_CODE.UNSPECIFIED
        ? asValue(null)
        : asFailure(getPluginText(pluginId, detail, {}))
    },

    /** How many files the folder of a plugin holds in the shown vault, `.numen/<plugin id>/`. */
    getPluginData: async (pluginId: string): Promise<number> =>
      (await pluginData.getPluginData({ pluginId })).fileCount,

    /**
     * The folder of a plugin in the shown vault deleted, with the text versions the plugin made
     * there.
     */
    deletePluginData: async (pluginId: string): Promise<void> => {
      const vaultId = getOpeningVaultId()
      if (!vaultId) throw new ReportedError(t('settings.noVault'))
      await pluginData.deletePluginData({ pluginId }, { headers: { 'Numen-Vault': vaultId } })
    },
  }
}

export type SettingsApi = ReturnType<typeof createSettingsApi>
