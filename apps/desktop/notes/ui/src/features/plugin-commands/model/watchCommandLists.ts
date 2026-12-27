/**
 * Loads the commands the plugins declare as the window starts and each time the palette opens.
 * They are read again when a plugin starts or stops and when the core announces that it is on or off, so
 * the shortcuts of its commands follow it.
 */
import { watch, type Ref } from 'vue'
import { formatError } from '@/shared/api/errors'
import type { DeclaredCommands } from './declaredCommands'
import type { MessageWriter } from '@/shared/model/notices/messages'

interface CommandListSources {
  readonly commandDeclarations: DeclaredCommands
  readonly writeMessage: MessageWriter
  readonly plugins: Ref<readonly { readonly id: string; readonly isActive: boolean }[]>
  readonly isPluginEnabled: (pluginId: string) => boolean
}

export function watchCommandLists(sources: CommandListSources, isOpen: Ref<boolean>): void {
  const { commandDeclarations: declaredCommands, writeMessage, plugins, isPluginEnabled } = sources
  const loadDeclaredCommands = () => {
    declaredCommands.load().catch((error: unknown) => writeMessage(formatError(error), 'error'))
  }
  loadDeclaredCommands()
  watch(isOpen, (open) => {
    if (open) loadDeclaredCommands()
  })
  watch(
    () =>
      plugins.value.map((one) => `${one.id}:${one.isActive}:${isPluginEnabled(one.id)}`).join(),
    loadDeclaredCommands,
  )
}
