/**
 * What every part of the window reads: the log of messages, the store of the settings and of the
 * connections, the status of the plugins and the registry of the commands, made before the parts
 * that read the vault.
 */
import type { WindowFrame } from '@numen/workbench'
import { createConnectionStore } from '@/entities/connection'
import { createSettingsStore, SETTINGS_WORDS } from '@/entities/settings'
import { createWindowPluginStatus } from '@/features/plugin-host'
import { createEmitter } from '@/shared/api/emitter'
import { createCommandRegistry, type SettingsRequest } from '@/shared/model/command'
import { createMessageLog, createRecordedMessageLog } from '@/shared/model/notices/messages'
import type { WindowApi } from './createWindowApi'

export function createWindowFoundation(api: WindowApi) {
  const { configuration } = api
  const log = createRecordedMessageLog(createMessageLog(), api.window.recordMessage)
  const rest = createSettingsStore(
    configuration.settings,
    SETTINGS_WORDS,
    log.getWriter('configured'),
  )
  return {
    log,
    rest,
    connections: createConnectionStore(configuration.connection, log.getWriter('connections')),
    status: createWindowPluginStatus(rest),
    registry: createCommandRegistry(),
    /** The settings a part asks for: the page of a plugin and a setting of it, or the settings tab. */
    settingsRequests: createEmitter<SettingsRequest>(),
  }
}

/** The foundation with the calls to the core and the frame of the window. */
export type WindowFoundation = ReturnType<typeof createWindowFoundation> & {
  readonly api: WindowApi
  readonly frame: WindowFrame
}
