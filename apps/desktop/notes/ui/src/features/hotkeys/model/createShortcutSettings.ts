import { computed, watch } from 'vue'
import {
  APP_COMMAND_OWNER,
  getKeybindingId,
  type Keybinding,
  type KeybindingRegistry,
  type UserKeybinding,
} from '@numen/plugin-host'
import type { Command } from '@/entities/command'
import type { SettingsStore } from '@/entities/settings'
import type { CommandTarget, RunSupport } from '@/shared/model/command'
import { t } from '@/shared/lib/t'
import { listShortcutEntries, type ShortcutEntry } from '../lib/shortcutEntries'
import { assignShortcut, getRows, readChoices, resetShortcut } from '../lib/shortcutChoices'

const PATH = ['app', 'shortcuts', 'bindings']

export interface ShortcutSettingsDeps {
  readonly registry: KeybindingRegistry
  readonly settings: SettingsStore
  readonly listCommands: () => readonly Command[]
  readonly isMac: () => boolean
  readonly getTarget: () => CommandTarget
  readonly runs: RunSupport
}

/** The window applies confirmed choices only to commands it can currently list. */
export function createShortcutSettings(deps: ShortcutSettingsDeps) {
  const { settings, registry } = deps
  const isMac = computed(deps.isMac)
  const entries = computed(() =>
    listShortcutEntries({
      commands: deps.listCommands(),
      defaults: registry.listDefaults(),
      getOwner: (id) =>
        id === APP_COMMAND_OWNER
          ? t('shortcuts.application')
          : (settings.state.plugins.value.find((one) => one.id === id)?.name ?? id),
      isEnabled: settings.read.isPluginEnabled,
      paletteTitle: t('shortcuts.palette'),
    }),
  )
  const byId = computed(() => new Map(entries.value.map((one) => [one.id, one])))
  const choices = computed(() => readChoices(settings.read.getCommittedSetting(PATH)))
  const active = computed(() => choices.value.filter((one) => byId.value.has(getKeybindingId(one))))
  watch(active, (sources) => registry.setUserBindings(sources), { immediate: true, flush: 'sync' })
  const rows = computed(() => getRows(entries.value, active.value, isMac.value))
  const write = (next: readonly UserKeybinding[]) =>
    settings.write.writeSetting(
      PATH,
      next.map((one) => ({
        owner: one.owner,
        command: one.command,
        key: one.key,
        ...(one.values && Object.keys(one.values).length ? { values: one.values } : {}),
        ...(one.when ? { when: one.when } : {}),
      })),
    )

  return {
    rows,
    isMac,
    canRun: (binding: Keybinding): boolean => {
      const entry = byId.value.get(getKeybindingId(binding))
      if (!entry) return false
      return entry.command?.isAvailable(deps.getTarget(), deps.runs) ?? true
    },
    assign: (entry: ShortcutEntry, key: string) =>
      write(assignShortcut(readChoices(settings.read.getSetting(PATH)), entry, key, isMac.value)),
    reset: (entry: ShortcutEntry) =>
      write(resetShortcut(readChoices(settings.read.getSetting(PATH)), entry, isMac.value)),
  }
}

export type ShortcutSettings = ReturnType<typeof createShortcutSettings>
