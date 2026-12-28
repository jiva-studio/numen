import { getPluginText } from '@numen/plugin-host'
import { t } from '@/shared/lib/t'

/** How a plugin stands: switched off, offered by a source and not installed, or installed and enabled. */
export type PluginStanding = 'disabled' | 'offered' | 'installed'

/** Why the application cannot run a plugin: made for another application, or for another protocol version. */
export type PluginIncompatibility = 'target' | 'protocol'

/**
 * The plugin that provides a kind of tab, as the placeholder of the kind needs it. The feature is
 * the one the plugin declares, else its name. The incompatibility says why the application cannot
 * run the plugin and is null where it can. The kind title is the one the plugin declares for the
 * kind, empty where it declares none.
 */
export interface TabKindPlugin {
  readonly id: string
  readonly name: string
  readonly feature: string
  readonly standing: PluginStanding
  readonly incompatibility: PluginIncompatibility | null
  readonly kindTitle: string
}

/** What the catalog answered for the plugin that provides a kind of tab. */
export type UnavailableLookup =
  | { readonly status: 'pending' }
  | { readonly status: 'found'; readonly plugin: TabKindPlugin }
  | { readonly status: 'missing' }

/** What the person can do about the plugin: switch it on, install it, or look at it. */
type UnavailableAction = 'enable' | 'install' | 'inspect'

/** The words and the action of the placeholder of one tab. */
export interface UnavailableView {
  readonly heading: string
  readonly message: string
  readonly action: UnavailableAction
  readonly actionText: string
  readonly pluginId: string | undefined
}

const createMissingView = (): UnavailableView => ({
  heading: t('unavailable.title'),
  message: t('unavailable.message'),
  action: 'inspect',
  actionText: t('unavailable.openSettings'),
  pluginId: undefined,
})

const getIncompatibilityText = (reason: PluginIncompatibility): string =>
  reason === 'target' ? t('unavailable.wrongTarget') : t('unavailable.wrongProtocol')

const createIncompatibleView = (
  plugin: TabKindPlugin,
  reason: PluginIncompatibility,
): UnavailableView => ({
  heading: t('unavailable.incompatibleTitle'),
  message: t('unavailable.incompatible', {
    name: plugin.name,
    detail: getIncompatibilityText(reason),
  }),
  action: 'inspect',
  actionText: t('unavailable.openSettings'),
  pluginId: plugin.id,
})

const createDisabledView = (plugin: TabKindPlugin, isEnabling: boolean): UnavailableView => ({
  heading: t('unavailable.disabledTitle'),
  message: t('unavailable.disabled', { feature: plugin.feature }),
  action: 'enable',
  actionText: isEnabling
    ? t('unavailable.enabling', { name: plugin.name })
    : t('unavailable.enable', { name: plugin.name }),
  pluginId: plugin.id,
})

const createOfferedView = (plugin: TabKindPlugin): UnavailableView => ({
  heading: t('unavailable.notInstalledTitle'),
  message: t('unavailable.notInstalled', { feature: plugin.feature }),
  action: 'install',
  actionText: t('unavailable.install', { name: plugin.name }),
  pluginId: plugin.id,
})

const createNotRunning = (plugin: TabKindPlugin): UnavailableView => ({
  heading: t('unavailable.notRunningTitle'),
  message: t('unavailable.notRunning', { feature: plugin.feature }),
  action: 'inspect',
  actionText: t('unavailable.openSettings'),
  pluginId: plugin.id,
})

/**
 * What the placeholder of a tab says, read from the plugin that provides its kind. A lookup the
 * catalog has not answered has no view.
 */
export function getUnavailableView(
  lookup: UnavailableLookup,
  isEnabling: boolean,
): UnavailableView | undefined {
  if (lookup.status === 'pending') return undefined
  if (lookup.status === 'missing') return createMissingView()
  const { id, feature } = lookup.plugin
  const plugin = { ...lookup.plugin, feature: getPluginText(id, feature, {}) }
  if (plugin.incompatibility !== null) return createIncompatibleView(plugin, plugin.incompatibility)
  if (plugin.standing === 'disabled') return createDisabledView(plugin, isEnabling)
  if (plugin.standing === 'offered') return createOfferedView(plugin)
  return createNotRunning(plugin)
}
