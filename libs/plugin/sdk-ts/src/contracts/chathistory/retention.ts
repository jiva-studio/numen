import type { Result } from '@numen/result'
import type { Transport } from './client'
import { readAcknowledgement, readRetentionPolicy, readRetentionPreview } from './read'
import type { HistoryError, RetentionPolicy, RetentionPreview } from './types'

type Reply<T> = Result<T, HistoryError>
type Empty = Record<string, never>
type Setting = { unit: string; count: number }

interface ContractApi {
  call<Req extends object, Res>(
    method: string,
    input: Req,
    read: (value: unknown) => Reply<Res>,
  ): Promise<Reply<Res>>
}

async function readSetting(answer: Promise<Reply<Setting>>): Promise<Reply<RetentionPolicy>> {
  const result = await answer
  return result.ok ? readRetentionPolicy(result.value) : result
}

/**
 * Reads and changes the setting of the vault open in the window: the host names it in the header of each call. The server
 * binds a confirmation to its preview.
 */
export function createRetentionClient(transport: Pick<Transport, 'call'>) {
  const api: ContractApi = {
    async call(method, input, read) {
      const result = await transport.call(method, input)
      return result.ok ? read(result.value) : result
    },
  }

  return {
    getRetention: () => readSetting(api.call<Empty, Setting>('GetRetention', {}, readRetentionPolicy)),
    previewRetention: (policy: RetentionPolicy): Promise<Reply<RetentionPreview>> =>
      api.call<Setting, RetentionPreview>('PreviewRetention', policy, readRetentionPreview),
    confirmRetention: (token: string) =>
      readSetting(api.call<{ token: string }, Setting>('ConfirmRetention', { token }, readRetentionPolicy)),
    refreshRetention: () => api.call<Empty, Empty>('RefreshRetention', {}, readAcknowledgement),
  }
}
