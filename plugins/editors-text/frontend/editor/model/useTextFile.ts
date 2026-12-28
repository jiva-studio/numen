import { computed, ref, type Ref } from 'vue'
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

/** What the closing of a text and the flush of the window ask of the file. */
interface SavedText {
  readonly path: string
  readonly snapshot: TextFileSnapshot
  readonly cancelWrites: () => void
  readonly save: () => Promise<boolean>
  readonly keepMine: () => Promise<void>
  readonly takeFile: () => void
}

/** The text the file does not have yet, as the window and the closing of the tab see it. */
function createTextBuffer(text: SavedText) {
  const { path, snapshot, cancelWrites, save, keepMine, takeFile } = text
  return {
    /** Writes what is not written yet, and answers whether nothing is left unwritten. */
    save,

    /** Gives up the unwritten text for the version on disk. */
    take: takeFile,

    /** Forgets the text without writing it, when the file was moved to the trash. */
    discard: (): void => {
      snapshot.generation += 1
      snapshot.shown = null
      cancelWrites()
    },

    /**
     * Keeps the text of an editor that goes away, writes it, and answers whether nothing is left
     * unwritten. Text that stays unwritten is kept for the flush of the window to ask about.
     */
    release: (): Promise<boolean> => {
      snapshot.hold()
      return save()
    },

    /** Writes what is not written yet, and rejects with what stays unwritten. */
    flush: async (): Promise<void> => {
      if (await save()) return
      const take = (): Promise<void> => {
        takeFile()
        return Promise.resolve()
      }
      throw new UnsavedBuffersError([{ name: path, keep: keepMine, take }])
    },
  }
}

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

interface FollowedText extends OpenedText {
  readonly writer: Pick<ReturnType<typeof createTextFileWriter>, 'deferCheck' | 'schedule'>
  readonly isGone: Ref<boolean>
  readonly isEdited: Ref<boolean>
}

/** Reads the file again, and shows its new text in a tab that has nothing unsaved. */
function createDiskCheck(text: FollowedText): () => Promise<void> {
  const { path, files, snapshot, writer, isGone, failure, isEdited } = text

  const showFile = (file: FileText): void => {
    snapshot.show(file)
    isEdited.value = false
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
    else if (read.error === 'notFound') {
      isEdited.value = snapshot.isDirty()
      isGone.value = true
    }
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

  return checkDisk
}

/**
 * One text file of a tab: read once, then written whole after a pause in the edits. A tab with no unsaved
 * text follows its file; unsaved text is written, and the vault keeps the version of another program beside
 * the file. A file that is gone pauses saving until it is back or the person makes it again.
 */
export function useTextFile(path: string, files: TextFiles) {
  const isGone = ref(false)
  const failure = ref<FileFailure | null>(null)
  /** Whether the person edited the text since the tab last had the text of the file. */
  const isEdited = ref(false)
  const hasUnsavedText = computed(() => isEdited.value && (isGone.value || failure.value !== null))
  const snapshot = createTextFileSnapshot()
  const writer = createTextFileWriter({
    path,
    files,
    snapshot,
    isGone,
    failure,
    onIdleCheck: () => checkDisk(),
  })

  const checkDisk = createDiskCheck({
    path,
    files,
    snapshot,
    writer,
    isGone,
    failure,
    isEdited,
  })

  async function keepMine(): Promise<void> {
    if (isGone.value) snapshot.recreate()
    isEdited.value = snapshot.isDirty()
    isGone.value = false
    failure.value = null
    await writer.save()
  }

  /**
   * Gives up the unsaved text. The tab goes back to the text last saved at once, so it can be closed
   * where the file cannot be read, and shows the file once it is read.
   */
  function takeFile(): void {
    snapshot.revert()
    writer.cancel()
    isEdited.value = false
    failure.value = null
    checkDisk().catch(() => undefined)
  }

  async function save(): Promise<boolean> {
    do {
      await writer.save()
    } while (snapshot.isDirty() && !isGone.value && failure.value === null)
    return !snapshot.isDirty()
  }

  return {
    isGone,
    failure,
    hasUnsavedText,

    /** Reads the file and hands its text to `show`, which answers the editor that shows it. */
    open: (show: (text: string) => TextDocument | null): Promise<void> =>
      openText({ path, files, snapshot, failure }, show),

    /** Writes an edit after a pause, and nothing while saving is paused. */
    edit: (): void => {
      isEdited.value = true
      writer.schedule()
    },

    /** A change of the vault names the file: shows the new text of a tab that has nothing unsaved. */
    checkDisk,
    keepMine,
    buffer: createTextBuffer({
      path,
      snapshot,
      cancelWrites: () => writer.cancel(),
      save,
      keepMine,
      takeFile,
    }),
  }
}
