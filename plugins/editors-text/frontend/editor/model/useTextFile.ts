import { ref, type Ref } from 'vue'
import {
  UnsavedBuffersError,
  type FileConflict,
  type FileFailure,
  type FileText,
} from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import {
  createTextFileSnapshot,
  type TextDocument,
  type TextFileSnapshot,
} from './textFileSnapshot'
import { createTextFileWriter } from './textFileWriter'

export type { TextDocument }

interface OpenedText {
  readonly path: string
  readonly files: TextFiles
  readonly snapshot: TextFileSnapshot
  readonly failure: Ref<FileFailure | null>
}

async function openText(
  { path, files, snapshot, failure }: OpenedText,
  show: (text: string) => TextDocument | null,
): Promise<void> {
  const read = await files.readText(path)
  if (!read.ok) {
    failure.value = read.error
    return
  }
  snapshot.read(read.value)
  snapshot.shown = show(read.value.text)
}

/**
 * One text file of a tab: read once, then written whole after each edit, one write at a time, each over
 * the fingerprint the read or the write before answered. A write the file refuses as changed pauses
 * saving until the person keeps their text or takes the file's.
 */
export function useTextFile(path: string, files: TextFiles) {
  const conflict = ref<FileConflict>(null)
  const failure = ref<FileFailure | null>(null)
  const snapshot = createTextFileSnapshot()
  const writer = createTextFileWriter({
    path,
    files,
    snapshot,
    conflict,
    failure,
    onIdleCheck: () => checkDisk(),
  })

  const showFile = (file: FileText): void => {
    snapshot.show(file)
    conflict.value = null
    failure.value = null
  }

  async function checkDisk(): Promise<void> {
    if (writer.deferCheck()) return
    if (conflict.value !== null || !snapshot.shown) return
    // A read that answers after a later read or write has started holds an older state of the file.
    const generation = ++snapshot.generation
    const read = await files.readText(path)
    if (generation !== snapshot.generation) return
    if (!read.ok) {
      if (read.error === 'notFound') conflict.value = 'gone'
      return
    }
    if (read.value.at === snapshot.baseline) return
    if (snapshot.isDirty()) {
      snapshot.onDisk = read.value
      conflict.value = 'stale'
    } else {
      showFile(read.value)
    }
  }

  async function keepMine(): Promise<void> {
    snapshot.keepMine(conflict.value === 'gone')
    conflict.value = null
    failure.value = null
    await writer.save()
  }

  async function takeFile(): Promise<void> {
    if (snapshot.onDisk) {
      showFile(snapshot.onDisk)
      return
    }
    const read = await files.readText(path)
    if (read.ok) showFile(read.value)
    else failure.value = read.error
  }

  return {
    conflict,
    failure,

    /** Reads the file and hands its text to `show`, which answers the editor that shows it. */
    open: (show: (text: string) => TextDocument | null): Promise<void> =>
      openText({ path, files, snapshot, failure }, show),

    /** Starts the write of an edit, which writes nothing while saving is paused. */
    edit: (): void => {
      writer.save().catch(() => undefined)
    },

    /** A change of the vault names the file: shows the new text of a clean tab, or pauses saving. */
    checkDisk,
    keepMine,
    takeFile,

    /** The text the file holds unwritten, as the window and the closing of the tab see it. */
    buffer: {
      /**
       * Holds the text of an editor that goes away, writes it, and returns whether nothing is left
       * unwritten. Text that stays unwritten is kept for the flush of the window to ask about.
       */
      release: async (): Promise<boolean> => {
        if (!snapshot.shown) return true
        snapshot.hold()
        await writer.save()
        return conflict.value === null && !snapshot.isDirty()
      },

      /** Writes what is not written yet, and rejects with what stays unwritten. */
      flush: async (): Promise<void> => {
        await writer.save()
        if (conflict.value === null && !snapshot.isDirty()) return
        throw new UnsavedBuffersError([{ name: path, keep: keepMine, take: takeFile }])
      },
    },
  }
}
