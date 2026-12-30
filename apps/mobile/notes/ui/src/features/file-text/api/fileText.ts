import { Code, ConnectError } from '@connectrpc/connect'
import { createTaskWatchClient } from '@numen/core-client'
import { getPluginText } from '@numen/plugin-host'
import { asFailure, asValue } from '@numen/result'
import type { FileTextClients } from '@/shared/api/clients'
import { formatCallClause, formatCodeClause, formatError } from '@/shared/api/errors'
import { waitToFollowAgain } from '@/shared/api/followAgain'
import { t } from '@/shared/lib/t'

const CREATE_TEXT = 'app:file.createText'

/** A transcript as far as it is written. */
export interface Transcript {
  readonly text: string
  readonly isWhole: boolean
}

async function* readTaskUpdates(
  window: ReturnType<typeof createTaskWatchClient>,
  signal: AbortSignal,
) {
  for await (const snapshot of window.watchTasks(signal)) {
    if (signal.aborted) return
    yield asValue(snapshot.some((task) => !task.error))
  }
}

async function* watchTranscription(
  tasks: FileTextClients['tasks'],
  vaultId: string,
  path: string,
  signal: AbortSignal,
) {
  const window = createTaskWatchClient(tasks, 'editor', { vaultId, path, kind: 'transcript' })
  const isStopped = (): boolean => signal.aborted
  while (!isStopped()) {
    try {
      yield* readTaskUpdates(window, signal)
      if (isStopped()) return
      yield asFailure(t('errors.notResponding'))
    } catch (error) {
      if (isStopped()) return
      yield asFailure(formatError(error))
      if (ConnectError.from(error).code === Code.Unimplemented) return
    }
    if (!isStopped()) await waitToFollowAgain()
  }
}

/** Runs the file text command and reads the current transcript through the core. */
export function createFileTextApi({ commands, texts, tasks }: FileTextClients) {
  return {
    watchTranscription: (vaultId: string, path: string, signal: AbortSignal) =>
      watchTranscription(tasks, vaultId, path, signal),
    async transcribe(path: string, signal: AbortSignal) {
      try {
        const answer = await commands.runPluginCommand({ command: CREATE_TEXT, path }, { signal })
        return answer.error
          ? asFailure(
              getPluginText(answer.pluginId, answer.message, answer.params) ||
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
          isWhole: !answer.version.isPartial,
        }
        return asValue(transcript)
      } catch (error) {
        return asFailure(formatError(error))
      }
    },
  }
}

export type FileTextApi = ReturnType<typeof createFileTextApi>
