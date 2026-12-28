/**
 * The appearance as choices of a palette: the themes the application lists, grouped by where they
 * come from, the three modes of a color pair, and the languages. The groups are shaped as the palette
 * draws them.
 */
import { getPluginText } from '@numen/plugin-host'
import { MODES, type Mode, type Theme } from '@numen/workbench'
import type { LanguageSetting } from '@/shared/lib/language'
import { t } from '@/shared/lib/t'

/** One choice, as a palette item. */
interface AppearanceChoice {
  readonly id: string
  readonly title: string
  readonly detail?: string
  readonly isDisabled?: boolean
  readonly actions: readonly { readonly id: string; readonly text: string }[]
}

/** One group of choices, as a palette group. */
export interface AppearanceChoiceGroup {
  readonly id: string
  readonly title: string
  readonly items: readonly AppearanceChoice[]
}

/** What the choices are read from. */
export interface AppearanceChoiceState {
  readonly themes: readonly Theme[]
  readonly applied: string
  readonly mode: Mode
  readonly language: LanguageSetting
  readonly getPluginName: (pluginId: string) => string
}

/** What a choice picked: a theme by name, a mode, or a language. */
export type AppearancePick =
  | { readonly kind: 'theme'; readonly theme: string }
  | { readonly kind: 'mode'; readonly mode: Mode }
  | { readonly kind: 'language'; readonly language: string }

const THEME_PREFIX = 'theme:'
const MODE_PREFIX = 'mode:'
const LANGUAGE_PREFIX = 'language:'

function getThemeGroups(state: AppearanceChoiceState) {
  const { themes, applied, getPluginName } = state
  const getThemeItem = (one: Theme): AppearanceChoice => ({
    id: THEME_PREFIX + one.name,
    title: one.title,
    ...(one.name === applied ? { detail: t('appearance.current') } : {}),
    actions: [{ id: 'apply', text: t('appearance.apply') }],
  })
  const pluginIds = [
    ...new Set(themes.filter((one) => one.pluginId !== '').map((one) => one.pluginId)),
  ]
  return [
    {
      id: 'shipping',
      title: t('appearance.builtIn'),
      items: themes.filter((one) => one.origin === 'preset').map(getThemeItem),
    },
    ...pluginIds.map((pluginId) => ({
      id: `plugin:${pluginId}`,
      title: getPluginName(pluginId),
      items: themes.filter((one) => one.pluginId === pluginId).map(getThemeItem),
    })),
    {
      id: 'owned',
      title: t('appearance.custom'),
      items: themes.filter((one) => one.origin === 'mine').map(getThemeItem),
    },
  ]
}

function getModeGroup(state: AppearanceChoiceState): AppearanceChoiceGroup {
  const isPinned = state.themes.find((one) => one.name === state.applied)?.isPinned ?? false
  return {
    id: 'half',
    title: t('appearance.mode'),
    items: MODES.map((word) => ({
      id: MODE_PREFIX + word,
      title: t(`appearance.modes.${word}`),
      ...(isPinned ? { detail: t('appearance.pinned'), isDisabled: true } : {}),
      ...(!isPinned && word === state.mode ? { detail: t('appearance.currentMode') } : {}),
      actions: [{ id: 'apply', text: t('appearance.apply') }],
    })),
  }
}

function getLanguageGroup(state: AppearanceChoiceState): AppearanceChoiceGroup {
  return {
    id: 'language',
    title: t('appearance.language'),
    items: state.language.options.map((one) => ({
      id: LANGUAGE_PREFIX + one.value,
      title: getPluginText('', one.title, {}),
      ...(one.value === state.language.chosen ? { detail: t('appearance.currentMode') } : {}),
      actions: [{ id: 'apply', text: t('appearance.apply') }],
    })),
  }
}

/**
 * The theme groups, the ones the application ships, then each plugin's under its name, then the
 * person's own, the mode group and the language group, each with the choices whose title contains the
 * text, ignoring case.
 * No mode can be chosen while the applied theme pins light or dark.
 */
export function getAppearanceGroups(
  state: AppearanceChoiceState,
  typed: string,
): readonly AppearanceChoiceGroup[] {
  const needle = typed.trim().toLowerCase()
  return [...getThemeGroups(state), getModeGroup(state), getLanguageGroup(state)].map((group) => ({
    ...group,
    items: group.items.filter((one) => one.title.toLowerCase().includes(needle)),
  }))
}

/** What the choice of that identity picks; undefined for an identity of no kind. */
export function readAppearancePick(id: string): AppearancePick | undefined {
  if (id.startsWith(THEME_PREFIX)) return { kind: 'theme', theme: id.slice(THEME_PREFIX.length) }
  const mode = MODES.find((word) => MODE_PREFIX + word === id)
  if (mode) return { kind: 'mode', mode }
  return id.startsWith(LANGUAGE_PREFIX)
    ? { kind: 'language', language: id.slice(LANGUAGE_PREFIX.length) }
    : undefined
}
