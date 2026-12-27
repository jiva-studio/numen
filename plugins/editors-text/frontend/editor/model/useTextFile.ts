import { ref, type Ref } from 'vue'
import { win } from '@numen/ui'
import { UnsavedBuffersError, type FileFailure, type FileText } from '@numen/plugin-sdk'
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

/** How long after a composed word the file is looked at again. */
const WORD_CHECK_MS = 50

/**
 * One text file of a tab: read once, then written whole after a pause in the edits. A tab with no unsaved
 * text follows its file; unsaved text is written, and the vault keeps the version of another program beside
 * the file. A file that is gone pauses saving until it is back or the person makes it again.
 */
export function useTextFile(path: string, files: TextFiles) {
  const isGone = ref(false)
  const failure = ref<FileFailure | null>(null)
  const snapshot = createTextFileSnapshot()
  const writer = createTextFileWriter({
    path,
    files,
    snapshot,
    isGone,
    failure,
    onIdleCheck: () => checkDisk(),
  })

  const showFile = (file: FileText): void => {
    snapshot.show(file)
    isGone.value = false
    failure.value = null
  }

  function checkAfterWord(): void {
    win.setTimeout(() => {
      checkDisk().catch(() => undefined)
    }, WORD_CHECK_MS)
  }

  async function checkDisk(): Promise<void> {
    if (writer.deferCheck() || !snapshot.shown) return
    // A read that answers after a later read or write has started holds an older state of the file.
    const generation = ++snapshot.generation
    const read = await files.readText(path)
    if (generation !== snapshot.generation) return
    if (read.ok) follow(read.value)
    else if (read.error === 'notFound') isGone.value = true
  }

  function follow(file: FileText): void {
    if (snapshot.isDirty()) {
      if (!isGone.value) return
      isGone.value = false
      writer.schedule()
      return
    }
    if (file.at === snapshot.baseline) isGone.value = false
    else if (snapshot.shown?.isComposing()) checkAfterWord()
    else showFile(file)
  }

  async function keepMine(): Promise<void> {
    if (isGone.value) snapshot.recreate()
    isGone.value = false
    failure.value = null
    await writer.save()
  }

  async function takeFile(): Promise<void> {
    const read = await files.readText(path)
    if (read.ok) showFile(read.value)
    else failure.value = read.error
  }

  return {
    isGone,
    failure,

    /** Reads the file and hands its text to `show`, which answers the editor that shows it. */
    open: (show: (text: string) => TextDocument | null): Promise<void> =>
      openText({ path, files, snapshot, failure }, show),

    /** Writes an edit after a pause, and nothing while saving is paused. */
    edit: writer.schedule,

    /** A change of the vault names the file: shows the new text of a tab that has nothing unsaved. */
    checkDisk,
    keepMine,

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
        return !isGone.value && !snapshot.isDirty()
      },

      /** Writes what is not written yet, and rejects with what stays unwritten. */
      flush: async (): Promise<void> => {
        await writer.save()
        if (!isGone.value && !snapshot.isDirty()) return
        throw new UnsavedBuffersError([{ name: path, keep: keepMine, take: takeFile }])
      },
    },
  }
}
