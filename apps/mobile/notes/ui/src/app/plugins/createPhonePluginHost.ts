/**
 * The plugin host of the phone, for the target mobile.notes. It lends the plugins the workspace of the phone, the
 * notes and relationships of the vault and the values of their settings, keeps the tab kinds they register, and offers
 * nothing else.
 */
import { shallowRef } from 'vue'
import {
  createPluginHost,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
  type AnyTabKind,
  type JsonValue,
  type VaultChangeEvent,
  type VaultNotes,
  type VaultRelations,
  type WorkspaceHost,
} from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import type { PluginSettingValues } from '@/entities/plugin-settings'

/** The window target of the phone; a plugin runs here only when its manifest lists it. */
const PHONE_TARGET = 'mobile.notes'

interface PhonePluginHostDeps {
  readonly workspace: WorkspaceHost
  readonly notes: VaultNotes
  readonly relations: VaultRelations
  readonly settings: PluginSettingValues
  readonly onError: (pluginId: string, error: unknown) => void
}

export function createPhonePluginHost(deps: PhonePluginHostDeps) {
  const kinds = shallowRef<readonly AnyTabKind[]>([])
  const registerKind = (kind: AnyTabKind): (() => void) => {
    kinds.value = [...kinds.value, kind]
    return () => {
      kinds.value = kinds.value.filter((one) => one !== kind)
    }
  }
  const pluginHost = createPluginHost({
    window: {
      ...NO_WINDOW,
      target: PHONE_TARGET,
      onError: deps.onError,
      getWorkspace: () => deps.workspace,
    },
    plugins: {
      ...NO_PLUGINS,
      getSetting: (pluginId, key) => deps.settings.getSetting(pluginId, key) as JsonValue | undefined,
      watchSetting: (pluginId, key, handler) => ({
        dispose: deps.settings.watchSetting(pluginId, key, (value) => {
          runInBackground(Promise.resolve(handler(value as JsonValue | undefined)), reportFailure)
        }),
      }),
    },
    commands: NO_COMMANDS,
    kinds: { ...NO_KINDS, registerKind },
    tabs: NO_TABS,
    slots: NO_SLOTS,
    vault: { ...NO_VAULT, getNotes: () => deps.notes, getRelations: () => deps.relations },
    work: NO_WORK,
  })
  const { settings, events } = pluginHost.contextHost
  return {
    host: {
      ...pluginHost.lifecycle,
      getSetting: settings.getSetting,
      watchSetting: settings.watchSetting,
    },
    styles: pluginHost.slotViews.styles,
    kinds,
    onError: deps.onError,
    /** Tells every plugin listening of a change of the vault. */
    emitVaultChange: (event: VaultChangeEvent): void => events.emitVaultChange(PHONE_TARGET, event),
  }
}

export type PhonePluginHost = ReturnType<typeof createPhonePluginHost>
