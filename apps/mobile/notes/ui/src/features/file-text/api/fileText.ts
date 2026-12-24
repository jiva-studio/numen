import { asFailure, asValue } from '@numen/result'
import type { FileTextClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause, formatError } from '@/shared/api/errors'

const CREATE_TEXT = 'app:file.createText'

/** Runs the file text command and reads the current transcript through the core. */
export function createFileTextApi({ commands, texts }: FileTextClients) {
  return {
    async transcribe(path: string, signal: AbortSignal) {
      try {
        const answer = await commands.runPluginCommand({ command: CREATE_TEXT, path }, { signal })
        return answer.error
          ? asFailure(answer.message || formatCodeClause(answer.error))
          : asValue(null)
      } catch (error) {
        return asFailure(formatCallClause(error))
      }
    },
    async readTranscript(path: string, signal: AbortSignal) {
      try {
        const answer = await texts.readLiveText({ path }, { signal })
        if (answer.version?.kind !== 'transcript') return asValue(null)
        return asValue(
          answer.segments
            .map((segment) => segment.text.trim())
            .filter(Boolean)
            .join('\n\n'),
        )
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
  }
}

export type FileTextApi = ReturnType<typeof createFileTextApi>
