/**
 * The files open in a plugin's tabs, as a plugin is given the means to see them written out.
 */
import { isUnsavedBuffersError, type WindowBuffers } from '@numen/plugin-host'
import type { OpenBuffers } from '@/shared/model/buffer'
import type { Conflict, createFileFlush, FlushHandler } from './flush'

/** The open files of the window, and the file flush through which the others are written and queried. */
export interface BufferHostDeps {
  readonly buffers: Pick<OpenBuffers, 'open'>
  readonly fileFlush: Pick<ReturnType<typeof createFileFlush>, 'addHandler'>
}

const getConflictName = (pluginId: string, name: string): string =>
  pluginId === '' ? name : `${pluginId}: ${name}`

function settleUnsaved(flush: () => Promise<void>): FlushHandler {
  return async () => {
    try {
      await flush()
    } catch (error) {
      if (!isUnsavedBuffersError(error)) throw error
      return error.unsaved.map((one): Conflict => ({
        note: getConflictName(error.pluginId, one.name),
        keep: one.keep,
        take: one.take,
      }))
    }
  }
}

export function createBufferHost({ buffers, fileFlush }: BufferHostDeps): WindowBuffers {
  return {
    open: (pluginId, path, editor) =>
      buffers.open({ path, editor, getName: (at) => getConflictName(pluginId, at) }),
    track: (tracked) => {
      const removeHandler = fileFlush.addHandler(settleUnsaved(tracked.flush))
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
