/**
 * The plugin host of the phone, for the target mobile.notes. It lends the plugins the workspace and the commands of
 * the phone and the notes and relationships of the vault, places the slot entries their manifests declare, keeps the
 * tab kinds they register, names the core their calls go to, and offers nothing else.
 */
import { shallowRef } from 'vue'
import {
  createPluginHost,
  readManifestSlotEntries,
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
  type VaultChangeEvent,
  type VaultNotes,
  type VaultRelations,
  type WorkspaceHost,
} from '@numen/plugin-host'
import { setWire, type Wire } from '@numen/plugin-sdk/wire'
import { createNamedIcon } from '@numen/ui'

/** The window target of the phone; a plugin runs here only when its manifest lists it. */
const PHONE_TARGET = 'mobile.notes'

type SlotManifest = Parameters<typeof readManifestSlotEntries>[1]

const readSlotEntries = (manifests: ReadonlyMap<string, SlotManifest>) =>
  [...manifests].flatMap(([pluginId, manifest]) =>
    readManifestSlotEntries(pluginId, manifest, createNamedIcon),
  )

interface PhonePluginHostDeps {
  readonly workspace: WorkspaceHost
  readonly commands: CommandsHost
  readonly notes: VaultNotes
  readonly relations: VaultRelations
  /** The core the calls of the plugins to their backends go to: the page is served apart from it. */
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
    },
    plugins: NO_PLUGINS,
    commands: NO_COMMANDS,
    kinds: { ...NO_KINDS, registerKind },
    tabs: NO_TABS,
    slots: { ...NO_SLOTS, getSlotEntries: readSlotEntries },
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
