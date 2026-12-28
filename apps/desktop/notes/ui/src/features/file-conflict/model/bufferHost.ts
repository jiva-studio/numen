/**
 * The files open in a plugin's tabs, as a plugin is given the means to see them written out.
 */
import { isUnsavedBuffersError, type BufferHost } from '@numen/plugin-host'
import type { Conflict, createFileFlush, FlushHandler } from './flush'

/** The file flush through which the open files are written and queried. */
export interface BufferHostDeps {
  readonly fileFlush: Pick<ReturnType<typeof createFileFlush>, 'addHandler'>
}

function settleUnsaved(flush: () => Promise<void>): FlushHandler {
  return async () => {
    try {
      await flush()
    } catch (error) {
      if (!isUnsavedBuffersError(error)) throw error
      return error.unsaved.map((one): Conflict => ({
        note: error.pluginId === '' ? one.name : `${error.pluginId}: ${one.name}`,
        keep: one.keep,
        take: one.take,
      }))
    }
  }
}

export function createBufferHost({ fileFlush }: BufferHostDeps): BufferHost {
  return {
    track: (buffers) => {
      const removeHandler = fileFlush.addHandler(settleUnsaved(buffers.flush))
      return {
        dispose: () => {
          removeHandler()
        },
      }
    },
    addFlushHandler: (handler) => {
      const remove = fileFlush.addHandler(settleUnsaved(handler))
      return {
        dispose: () => {
          remove()
        },
      }
    },
  }
}
