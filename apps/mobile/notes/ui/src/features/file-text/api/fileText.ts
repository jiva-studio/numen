import { getPluginText } from '@numen/plugin-host'
import { asFailure, asValue } from '@numen/result'
import type { FileTextClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause, formatError } from '@/shared/api/errors'

const CREATE_TEXT = 'app:file.createText'

/** Ends the file of a transcript that is still being written, in the common format of text versions. */
const PARTIAL_EXTENSION = '.partial.jsonl'

/** A transcript as far as it is written. */
export interface Transcript {
  readonly text: string
  readonly isWhole: boolean
}

/**
 * Runs the file text command and reads the current transcript through the core. `transcriptionPlugin` is the plugin the
 * core of the phone runs that command with.
 */
export function createFileTextApi(
  { commands, texts }: FileTextClients,
  transcriptionPlugin: string,
) {
  return {
    async transcribe(path: string, signal: AbortSignal) {
      try {
        const answer = await commands.runPluginCommand({ command: CREATE_TEXT, path }, { signal })
        return answer.error
          ? asFailure(
              getPluginText(transcriptionPlugin, answer.message, answer.params) ||
                formatCodeClause(answer.error),
            )
          : asValue(null)
      } catch (error) {
        return asFailure(formatCallClause(error))
      }
    },
    async readTranscript(path: string, signal: AbortSignal) {
      try {
        const answer = await texts.readLiveText({ path }, { signal })
        if (answer.version?.kind !== 'transcript') return asValue(null)
        const transcript: Transcript = {
          text: answer.segments
            .map((segment) => segment.text.trim())
            .filter(Boolean)
            .join('\n\n'),
          isWhole: !answer.version.file.endsWith(PARTIAL_EXTENSION),
        }
        return asValue(transcript)
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
  }
}

export type FileTextApi = ReturnType<typeof createFileTextApi>
