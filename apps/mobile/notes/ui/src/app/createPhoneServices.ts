import type { ShallowRef } from 'vue'
import { browserTimer } from '@numen/mobile-ui'
import { createRelations, type VaultChangeEvent } from '@numen/plugin-host'
import { reportFailure, runInBackground } from '@numen/ui'
import { createPhoneVaultAttachments } from '@/entities/file'
import {
  createNoteApi,
  createNoteResolver,
  createOpeningPathReader,
  createPhoneVaultNotes,
} from '@/entities/note'
import type { PluginSettingValues } from '@/entities/plugin-settings'
import { followRenames, type Vault } from '@/entities/vault'
import { createNoteCommands } from '@/features/note-create'
import { createPhoneNoteBuffer } from '@/features/note-editor'
import { createPluginFailureReporter } from '@/features/plugin-loading'
import { createPluginTabServices } from '@/features/plugin-tab'
import type { createMobileClients, startCore } from '@/shared/api/clients'
import { watchScreenHidden } from '@/shared/api/screen'
import { createFocus } from './createFocus'
import {
  createPhonePluginHost,
  type PhoneVault,
  type PhonePluginHost,
} from './plugins/createPhonePluginHost'
import { createPhoneWorkspace } from './plugins/createPhoneWorkspace'
import { startShippedPlugins } from './plugins/startShippedPlugins'

interface PhoneServices {
  readonly core: Awaited<ReturnType<typeof startCore>>
  readonly clients: ReturnType<typeof createMobileClients>
  readonly openVault: ShallowRef<Vault>
  readonly pluginSettings: PluginSettingValues
}

function createChangeReporter(
  phone: PhonePluginHost,
  focus: ReturnType<typeof createFocus>,
  onChange: (event: VaultChangeEvent) => void,
): (event: VaultChangeEvent) => void {
  return (event) => {
    onChange(event)
    phone.emitVaultChange(event)
    followRenames(event, [focus.lastPath, focus.plexPath])
  }
}

export function createPhoneServices({ core, clients, openVault, pluginSettings }: PhoneServices) {
  const { transport, wire } = core
  const notes = createNoteApi(clients.notes)
  const focus = createFocus()
  const noteViews = createPhoneNoteBuffer(
    notes,
    browserTimer,
    () => openVault.value.id,
    focus.showFailure,
  )
  const mountedNotes = { ...notes, openNote: noteViews.openNote }
  const stopHidden = watchScreenHidden(() => runInBackground(noteViews.flush(), reportFailure))
  const pluginFailures = createPluginFailureReporter(focus.showFailure)
  const tabs = createPluginTabServices(transport, () => openVault.value)
  const vault: PhoneVault = {
    noteBuffer: noteViews.buffer,
    resolveLink: createNoteResolver(notes),
    notes: createPhoneVaultNotes(clients.notes, notes, clients.search),
    attachments: createPhoneVaultAttachments(clients.files),
    relations: createRelations(clients.notes, () => Promise.resolve([])),
  }
  const phone = createPhonePluginHost({
    vault,
    workspace: createPhoneWorkspace({
      lastPath: focus.lastPath,
      readOpeningPath: createOpeningPathReader(notes, focus.lastPath),
      open: focus.open,
      select: (path) => {
        focus.setLastPath(path)
        focus.plexPath.value = path
      },
      showError: pluginFailures.reportMessage,
    }),
    commands: createNoteCommands(() => {
      focus.requested.value = { isNewNote: true }
    }),
    tabs,
    settings: pluginSettings,
    wire,
    onError: (_pluginId, error) => pluginFailures.reportError(error),
  })
  const loading = startShippedPlugins(phone, pluginSettings.api)
  runInBackground(loading, reportFailure)
  return {
    close: async (): Promise<void> => {
      stopHidden()
      await noteViews.flush()
      const loader = await loading.catch(() => undefined)
      await loader?.close()
    },
    notes: mountedNotes,
    phone,
    focus,
    requestedTab: tabs.requested,
    reportVaultChange: createChangeReporter(phone, focus, noteViews.onChange),
  }
}
