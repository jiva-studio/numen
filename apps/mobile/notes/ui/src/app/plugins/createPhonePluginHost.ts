/**
 * The plugin host of the phone, for the target mobile.notes. It lends the plugins the workspace and the commands of
 * the phone, the notes, relationships, attachments and history of the vault and the values of their settings, places the slot
 * entries their manifests declare, keeps the tab kinds and settings views they register, opens a tab of such a kind,
 * names the core their calls go to, and offers nothing else. `loading` says how far the start of the plugins is.
 */
import { shallowRef } from 'vue'
import {
  createPluginHost,
  isPluginEnabledValue,
  readManifestSlotEntries,
  setWire,
  NO_COMMANDS,
  NO_KINDS,
  NO_PLUGINS,
  NO_SLOTS,
  NO_TABS,
  NO_VAULT,
  NO_WINDOW,
  NO_WORK,
  type AnyTabKind,
  type CommandsHost,
  type HistoryHost,
  type JsonValue,
  type NoteBuffer,
  type VaultAttachments,
  type VaultChangeEvent,
  type VaultNotes,
  type VaultRelations,
  type VaultsHost,
  type WorkspaceHost,
  type Wire,
} from '@numen/plugin-host'
import { createNamedIcon, reportFailure, runInBackground } from '@numen/ui'
import type { PluginSettingValues } from '@/entities/plugin-settings'
import { createPluginLoading } from '@/features/plugin-loading'
import { openLink } from '../links'

/** The window target of the phone; a plugin runs here only when its manifest lists it. */
const PHONE_TARGET = 'mobile.notes'

type SlotManifest = Parameters<typeof readManifestSlotEntries>[1]

const readSlotEntries = (manifests: ReadonlyMap<string, SlotManifest>) =>
  [...manifests].flatMap(([pluginId, manifest]) =>
    readManifestSlotEntries(pluginId, manifest, createNamedIcon),
  )

export interface PhoneVault {
  readonly noteBuffer?: NoteBuffer
  readonly resolveLink?: (from: string, address: string) => Promise<string>
  readonly notes: VaultNotes
  readonly attachments?: VaultAttachments
  readonly relations: VaultRelations
}

interface PhonePluginHostDeps {
  readonly vault: PhoneVault
  readonly workspace: WorkspaceHost
  readonly commands: CommandsHost
  readonly tabs: {
    readonly history: HistoryHost
    readonly vaults: VaultsHost
    readonly open: (kind: string) => void
  }
  readonly settings: PluginSettingValues
  readonly wire: Wire
  readonly onError: (pluginId: string, error: unknown) => void
}

export function createPhonePluginHost(deps: PhonePluginHostDeps) {
  setWire(deps.wire)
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
      getCommands: () => deps.commands,
      openExternal: (url) => Promise.resolve(openLink(url)),
    },
    plugins: {
      ...NO_PLUGINS,
      getEditorSettings: () => ({ softWrap: true, lineNumbers: false }),
      getSetting: (pluginId, key) =>
        deps.settings.getSetting(pluginId, key) as JsonValue | undefined,
      watchSetting: (pluginId, key, handler) => ({
        dispose: deps.settings.watchSetting(pluginId, key, (value) => {
          runInBackground(Promise.resolve(handler(value as JsonValue | undefined)), reportFailure)
        }),
      }),
    },
    commands: NO_COMMANDS,
    kinds: { ...NO_KINDS, registerKind, getNoteBuffer: () => deps.vault.noteBuffer },
    tabs: {
      ...NO_TABS,
      openTab: (kind) => {
        deps.tabs.open(kind)
        return Promise.resolve(kind)
      },
    },
    slots: { ...NO_SLOTS, getSlotEntries: readSlotEntries },
    vault: {
      ...NO_VAULT,
      resolveLink: deps.vault.resolveLink ?? NO_VAULT.resolveLink,
      getNotes: () => deps.vault.notes,
      getAttachments: () => deps.vault.attachments,
      getRelations: () => deps.vault.relations,
      getHistory: () => deps.tabs.history,
      getVaults: () => deps.tabs.vaults,
    },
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
    slots: pluginHost.slots,
    getSettingsViews: pluginHost.registered.getRegisteredSettingsViews,
    kinds,
    loading: createPluginLoading((pluginId) =>
      isPluginEnabledValue(settings.getSetting(pluginId, 'enabled')),
    ),
    onError: deps.onError,
    /** Tells every plugin listening of a change of the vault. */
    emitVaultChange: (event: VaultChangeEvent): void => events.emitVaultChange(PHONE_TARGET, event),
  }
}

export type PhonePluginHost = ReturnType<typeof createPhonePluginHost>
