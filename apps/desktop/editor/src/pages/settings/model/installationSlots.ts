/** The slots of the plugins as the settings tab reads them: the groups a plugin draws and the places of slots. */
import type { SettingsStore } from '@/entities/settings'

/** The plugin that draws a slot and the title it gives the slot; undefined for a slot of the window. */
export type SlotPointReader = (
  slot: string,
) => { readonly pluginId: string; readonly title: string } | undefined

/** The slots a plugin draws, and the plugin each entry of them comes from. */
export type SlotGroupsReader = (pluginId: string) => readonly {
  readonly slot: string
  readonly title: string
  readonly contributors: readonly {
    readonly key: string
    readonly label: string
    readonly pluginId: string
    readonly group?: string | undefined
  }[]
}[]

/** What the slots of the installation are read from. */
interface InstallationSlotsDeps {
  readonly rest: SettingsStore
  readonly getSlotGroups?: SlotGroupsReader | undefined
  readonly getSlotPoint?: SlotPointReader | undefined
}

const readPluginName = (rest: SettingsStore, pluginId: string): string =>
  pluginId === 'app'
    ? 'Numen'
    : (rest.state.plugins.value.find((one) => one.id === pluginId)?.name ?? pluginId)

export function createInstallationSlotPlaces(deps: InstallationSlotsDeps) {
  const { rest, getSlotPoint } = deps
  if (!getSlotPoint) return {}
  return {
    getSlotPlace: (slot: string): string => {
      const point = getSlotPoint(slot)
      return point ? `${readPluginName(rest, point.pluginId)} › ${point.title}` : ''
    },
  }
}

export function createInstallationSlots(deps: InstallationSlotsDeps) {
  const { rest, getSlotGroups } = deps
  if (!getSlotGroups) return {}
  return {
    getSlotGroups: (pluginId: string) =>
      getSlotGroups(pluginId).map((group) => ({
        ...group,
        contributors: group.contributors.map((one) => ({
          key: one.key,
          label: one.label,
          group: one.group,
          pluginName: readPluginName(rest, one.pluginId),
        })),
      })),
  }
}
