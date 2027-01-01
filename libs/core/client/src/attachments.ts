import { asFailure, asValue, type ErrorCode, type Result } from '@numen/result'
import type { createFileRpc } from './clients'
import { findErrorCode } from './errors'

type AttachmentRpc = Pick<ReturnType<typeof createFileRpc>, 'readFileBytes' | 'createFileBytes'>

/** The bytes a window reads or creates in the vault it shows. */
export function createAttachmentClient(files: AttachmentRpc) {
  return {
    async readBytes(path: string): Promise<Result<Uint8Array, ErrorCode>> {
      try {
        const answer = await files.readFileBytes({ path })
        const error = findErrorCode(answer)
        return error ? asFailure(error) : asValue(answer.content)
      } catch {
        return asFailure('unreachable')
      }
    },
    async createBytes(path: string, content: Uint8Array): Promise<Result<string, ErrorCode>> {
      try {
        const answer = await files.createFileBytes({ path, content })
        const error = findErrorCode(answer)
        return error ? asFailure(error) : asValue(path)
      } catch {
        return asFailure('unreachable')
      }
    },
  }
}
