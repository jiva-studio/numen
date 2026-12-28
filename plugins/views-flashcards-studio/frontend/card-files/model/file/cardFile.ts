/**
 * One deck or card model open in a tab: the content on screen, which the window saves, and what the
 * vault reported about the file.
 */
import { computed, shallowRef, type ShallowRef } from 'vue'
import {
  asFailure,
  asValue,
  getFileName,
  type BufferEditor,
  type BufferHost,
} from '@numen/plugin-sdk'
import { areMarksEqual, createMarks, type Marks } from '../../../lib/marks'
import type { CardsFailure } from '../../../types'
import type { CardFileFormat, FileFailure, FoundFile } from './cardFileFormat'
import { getFailureMessage } from './failureMessage'
import { createVaultText } from './vaultText'

const convertErrorCode = (code: CardsFailure): string =>
  code === 'deckTooLarge' ? 'tooLarge' : code

function createFileView<Content>(format: CardFileFormat<Content>) {
  const content: ShallowRef<Content> = shallowRef(format.empty)
  const marks = shallowRef<Marks>(createMarks([], [], []))
  const title = shallowRef('')
  const version = shallowRef('')
  const isRead = shallowRef(false)
  const failure = shallowRef<FileFailure | null>(null)

  const showFound = (next: Content, found: FoundFile<Content>): void => {
    title.value = found.title
    version.value = found.at
    const nextMarks = format.createMarks(next, found.problems)
    if (!areMarksEqual(marks.value, nextMarks)) marks.value = nextMarks
  }

  return { content, marks, title, version, isRead, failure, showFound }
}

type FileView<Content> = ReturnType<typeof createFileView<Content>>

function createFileEditor<Content>(
  format: CardFileFormat<Content>,
  view: FileView<Content>,
  canReplaceText: () => boolean,
): BufferEditor {
  const { content, version, isRead, failure } = view
  const vaultText = createVaultText({
    format,
    getScreenContent: () => content.value,
    onFound: view.showFound,
  })

  return {
    read: async (path) => {
      const answer = await format.file.read(path)
      if (answer.ok) {
        const text = format.serialize(vaultText.recordRead(answer.value))
        return asValue({ text, at: answer.value.at })
      }
      const { code } = answer.error
      if (isRead.value) return asFailure(convertErrorCode(code))
      failure.value = answer.error
      // The window opens a file that is missing at the first read as an empty text.
      return asFailure(code === 'notFound' ? 'unreadable' : convertErrorCode(code))
    },
    write: async (path, text, baseline) => {
      failure.value = null
      const answer = await vaultText.write(path, format.parse(text), baseline?.at ?? null)
      if (!answer.ok) {
        failure.value = answer.error
        return asFailure(convertErrorCode(answer.error.code))
      }
      version.value = answer.value.at
      content.value = vaultText.fillCardIds(content.value)
      return asValue(answer.value.at)
    },
    isSameText: (found, sent) => format.isWritten(format.parse(found), format.parse(sent)),
    getText: () => format.serialize(content.value),
    canReplaceText,
    replaceText: (text) => {
      if (format.serialize(content.value) !== text) {
        content.value = vaultText.fillCardIds(format.parse(text))
      }
      isRead.value = true
    },
  }
}

export function openCardFile<Content>(
  path: string,
  { buffers, format }: { buffers: BufferHost; format: CardFileFormat<Content> },
) {
  const view = createFileView(format)
  const { content, marks, title, version, isRead, failure } = view
  let isChanging = false
  const buffer = buffers.open(
    path,
    createFileEditor(format, view, () => !isChanging),
  )
  const { state } = buffer

  return {
    data: {
      buffer: state,
      isRead,
      content,
      marks,
      title: computed(() => title.value || getFileName(state.value.path)),
      errorMessage: computed(() =>
        state.value.error === null ? '' : getFailureMessage(failure.value, isRead.value),
      ),
    },
    actions: {
      keepMine: buffer.keep,
      takeFile: buffer.take,
      flush: buffer.flush,
      close: buffer.close,
      discard: buffer.discard,
      setChanging: (next: boolean): void => {
        isChanging = next
      },
    },
    /** The version of the file the next change of its properties or its fields is made against. */
    version,
    /** Puts the content a person made on screen. A file that is not read yet takes no edit. */
    edit: (next: Content): void => {
      if (!isRead.value) return
      content.value = next
      buffer.recordEdit()
    },
  }
}

export type CardFile<Content> = ReturnType<typeof openCardFile<Content>>
