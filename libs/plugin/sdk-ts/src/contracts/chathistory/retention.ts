import type { Result } from '@numen/result'
import type { Transport } from './client'
import { readAcknowledgement, readRetentionPolicy, readRetentionPreview } from './read'
import type { HistoryError, RetentionPolicy, RetentionPreview } from './types'

type Reply<T> = Result<T, HistoryError>

/** Device settings have no active vault dependency. The server binds a confirmation to its preview. */
export function createRetentionClient(transport: Pick<Transport, 'call'>) {
  async function call<T>(method: string, input: object, read: (value: unknown) => Reply<T>): Promise<Reply<T>> {
    const result = await transport.call(method, input)
    return result.ok ? read(result.value) : result
  }

  return {
    getRetention: () => call('GetRetention', {}, readRetentionPolicy),
    previewRetention: (policy: RetentionPolicy): Promise<Reply<RetentionPreview>> =>
      call('PreviewRetention', policy, readRetentionPreview),
    confirmRetention: (token: string) => call('ConfirmRetention', { token }, readRetentionPolicy),
    refreshRetention: () => call('RefreshRetention', {}, readAcknowledgement),
  }
}
