/**
 * Wrappers that register each host service subscription in the plugin's subscription list.
 */
import type {
  BackgroundTaskHost,
  CommandsHost,
  ConnectionHost,
  DialogHost,
  EditorExtensionHost,
  HistoryHost,
  LogHost,
  OpenBuffer,
  ProcessHost,
  SlotHost,
  TaskHost,
  VaultFiles,
  VaultsHost,
  WindowHost,
} from '@numen/plugin-sdk'
import type { Track } from './registrations'

export function trackFiles<T extends Pick<VaultFiles, 'watchDownloads'>>(
  files: T | undefined,
  add: Track,
): T | undefined {
  const watchDownloads = files?.watchDownloads?.bind(files)
  if (!files || !watchDownloads) return files
  return { ...files, watchDownloads: (handler) => add(watchDownloads(handler)) }
}

/** A file the plugin opened, written and closed when the plugin stops unless it closed before. */
export function trackOpenBuffer(buffer: OpenBuffer, add: Track): OpenBuffer {
  const tracked = add({
    dispose: () => {
      buffer.close().catch(() => undefined)
    },
  })
  return {
    ...buffer,
    close: async () => {
      const isClosed = await buffer.close()
      if (isClosed) tracked.dispose()
      return isClosed
    },
    discard: () => {
      buffer.discard()
      tracked.dispose()
    },
  }
}

export function trackHistory(
  history: HistoryHost | undefined,
  add: Track,
): HistoryHost | undefined {
  if (!history) return undefined
  return {
    ...history,
    watchChanges: (vaultId, handler) => add(history.watchChanges(vaultId, handler)),
  }
}

export function trackVaults(vaults: VaultsHost | undefined, add: Track): VaultsHost | undefined {
  if (!vaults) return undefined
  return { ...vaults, watch: (handler) => add(vaults.watch(handler)) }
}

export function trackEditorExtensions(
  extensions: EditorExtensionHost,
  add: Track,
): EditorExtensionHost {
  return { ...extensions, onChange: (handler) => add(extensions.onChange(handler)) }
}

export function trackWindow(window: WindowHost | undefined, add: Track): WindowHost | undefined {
  if (!window) return undefined
  return { ...window, watch: (handler) => add(window.watch(handler)) }
}

export function trackCommands(commands: CommandsHost, add: Track): CommandsHost {
  return { ...commands, watch: (handler) => add(commands.watch(handler)) }
}

export function trackSlots(slots: SlotHost, add: Track): SlotHost {
  return {
    ...slots,
    watchEntries: (...args) => add(slots.watchEntries(...args)),
  }
}

export function trackConnections(
  connections: ConnectionHost | undefined,
  add: Track,
): ConnectionHost | undefined {
  const onChange = connections?.onChange?.bind(connections)
  if (!connections || !onChange) return connections
  return { ...connections, onChange: (handler) => add(onChange(handler)) }
}

export function trackDialogs(dialogs: DialogHost | undefined, add: Track): DialogHost | undefined {
  if (!dialogs) return undefined
  return {
    ...dialogs,
    open: (options) => {
      const handle = dialogs.open(options)
      const tracked = add({ dispose: () => handle.close() })
      return { close: () => tracked.dispose() }
    },
  }
}

export function trackLogs(logs: LogHost | undefined, add: Track): LogHost | undefined {
  if (!logs) return undefined
  return { ...logs, watch: (handler) => add(logs.watch(handler)) }
}

export function trackTasks(tasks: TaskHost | undefined, add: Track): TaskHost | undefined {
  if (!tasks) return undefined
  return {
    ...tasks,
    watch: (handler) => add(tasks.watch(handler)),
    watchAll: (handler) => add(tasks.watchAll(handler)),
  }
}

export function trackBackgroundTasks(
  tasks: BackgroundTaskHost | undefined,
  add: Track,
): BackgroundTaskHost | undefined {
  if (!tasks) return undefined
  return { ...tasks, watch: (handler) => add(tasks.watch(handler)) }
}

export function trackProcesses(
  processes: ProcessHost | undefined,
  add: Track,
): ProcessHost | undefined {
  if (!processes) return undefined
  return { ...processes, watch: (handler) => add(processes.watch(handler)) }
}
