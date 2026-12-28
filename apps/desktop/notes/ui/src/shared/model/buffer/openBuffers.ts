/**
 * The files the editors of the window have open, and what reaches all of them: the changes of the
 * vault and the quit.
 */
import type { BufferEditor, OpenBuffer } from '@numen/plugin-host'
import type { PathRename } from '@/shared/lib/paths'
import { createOpenBuffer } from './openBuffer'

export interface OpenFileRequest {
  readonly path: string
  readonly editor: BufferEditor
  /** The name the person sees at the quit, of the file at this path. */
  readonly getName: (path: string) => string
  /** Called once, when the file is closed or discarded. */
  readonly onClosed?: () => void
}

/** A file whose text could not be written, and the two ways of settling it. */
export interface UnsavedFile {
  readonly name: string
  readonly keep: () => void
  readonly take: () => void
}

interface OpenFile extends ReturnType<typeof createOpenBuffer> {
  readonly getName: (path: string) => string
}

const describeUnsaved = ({ buffer, getName }: OpenFile): UnsavedFile => ({
  name: getName(buffer.state.value.path),
  keep: buffer.keep,
  take: buffer.take,
})

export function createOpenBuffers() {
  const files = new Set<OpenFile>()

  return {
    open: ({ path, editor, getName, onClosed }: OpenFileRequest): OpenBuffer => {
      const opened = createOpenBuffer({
        path,
        editor,
        onClosed: () => {
          files.delete(file)
          onClosed?.()
        },
      })
      const file: OpenFile = { ...opened, getName }
      files.add(file)
      return opened.buffer
    },

    applyPathChanges: (
      paths: readonly string[],
      // Stryker disable next-line ArrayDeclaration: an entry that is not a rename names no file, and every walk over renames skips it.
      renames: readonly PathRename[] = [],
    ): void => {
      for (const file of [...files]) file.applyPathChanges(paths, renames)
    },

    /** Writes what every open file holds, trying again the files an error stopped. */
    flush: async (): Promise<void> => {
      await Promise.all([...files].map((file) => file.buffer.flush()))
    },

    getUnsaved: (): readonly UnsavedFile[] =>
      [...files].filter((file) => file.buffer.state.value.hasUnsavedText).map(describeUnsaved),
  }
}

export type OpenBuffers = ReturnType<typeof createOpenBuffers>
