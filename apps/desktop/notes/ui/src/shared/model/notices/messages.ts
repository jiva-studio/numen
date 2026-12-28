/**
 * The messages the window displays, and how long it keeps them.
 *
 * Each part of the window that reports to the user writes under its own name,
 * and the status bar lists the failed ones as tasks. Nothing here depends on how they
 * are rendered.
 */
import { shallowRef, type Ref } from 'vue'
import type { MessageRecorder } from '@/shared/api/messageRecorder'
import type { Severity } from '@numen/plugin-host'

/** The plugin whose text a message is, and the params of the text. */
interface MessageSource {
  readonly pluginId: string
  readonly params: Readonly<Record<string, string>>
}

/**
 * The command a message is about, which is named in the application log and never shown, and the source of a
 * text a plugin sent, which never reaches the log.
 */
interface MessageContext {
  readonly command?: string
  readonly source?: MessageSource
}

/** Writes a message under the name of its writer. */
export type MessageWriter = (text: string, severity?: Severity, context?: MessageContext) => void

/** One message the window holds. */
interface WindowMessage {
  readonly id: string
  readonly name: string
  readonly severity: Severity
  readonly text: string
  readonly source?: MessageSource | undefined
}

/** The messages the window holds, and what changes them. */
export interface MessageLog {
  readonly messages: Ref<readonly WindowMessage[]>
  /** A writer under a name of its own. */
  getWriter(name: string): MessageWriter
  /** Dismisses a message by its identity. */
  dismiss(id: string): void
}

const isSameSource = (a: MessageSource | undefined, b: MessageSource | undefined): boolean =>
  JSON.stringify(a) === JSON.stringify(b)

/**
 * Every message gets its own identity.
 *
 * The renderer tracks by identity when each message arrived and which ones the
 * user dismissed, so a replacement under the same name is a new message.
 */
export function createMessageLog(): MessageLog {
  const messages = shallowRef<readonly WindowMessage[]>([])
  let nextId = 0

  const getWriter =
    (name: string): MessageWriter =>
    (text, severity = 'info', { source } = {}) => {
      // The same text written again changes nothing: the existing message keeps
      // its identity and position.
      const status = messages.value.find((one) => one.name === name)
      if (status === undefined && text === '') return
      const isUnchanged =
        status?.text === text && status.severity === severity && isSameSource(status.source, source)
      if (isUnchanged) return

      const rest = messages.value.filter((one) => one.name !== name)
      if (text === '') {
        messages.value = rest
        return
      }
      nextId += 1
      messages.value = [...rest, { id: `${name}#${nextId}`, name, severity, text, source }]
    }

  const dismiss = (id: string): void => {
    messages.value = messages.value.filter((one) => one.id !== id)
  }

  return { messages, getWriter, dismiss }
}

/** Takes the message of a writer away. */
export const clearMessage = (write: MessageWriter): void => write('')

/** Records warning and error messages from the window in the application log. */
export function createRecordedMessageLog(
  messages: MessageLog,
  record: MessageRecorder,
): MessageLog {
  return {
    messages: messages.messages,
    dismiss: (id) => messages.dismiss(id),
    getWriter: (name) => {
      const write = messages.getWriter(name)
      return (text, severity = 'info', context = {}) => {
        const { command } = context
        const previous = messages.messages.value
        write(text, severity, context)
        if (messages.messages.value === previous || text === '' || severity === 'info') return
        record({
          level: severity,
          source: 'window',
          message:
            command === undefined
              ? `Window message from ${name}`
              : `Window message from command ${command}`,
          properties: command === undefined ? { component: name } : { component: name, command },
        })
      }
    },
  }
}
