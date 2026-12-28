import type { OpenBuffers } from '@/shared/model/buffer'
import type { Conflict, FlushHandler } from './flush'

/**
 * Writes the open files at quit. A file whose text could still not be written is a conflict: the
 * person keeps it, which writes it again (as the file again, when the file was deleted), or takes
 * the file's version, which drops the text. A deleted file's version is the text it last had.
 */
export function createBufferFlushHandler(
  buffers: Pick<OpenBuffers, 'flush' | 'getUnsaved'>,
): FlushHandler {
  return async () => {
    await buffers.flush()
    return buffers.getUnsaved().map(({ name, keep, take }): Conflict => ({
      note: name,
      // The run of the handlers that follows waits for this write.
      keep: () => Promise.resolve(keep()),
      take: () => Promise.resolve(take()),
    }))
  }
}
