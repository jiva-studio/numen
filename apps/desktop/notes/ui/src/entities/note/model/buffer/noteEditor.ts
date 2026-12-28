/**
 * How the window reads, writes and shows the text of one open note.
 */
import type { ShallowRef } from 'vue'
import type { BufferEditor } from '@numen/plugin-host'
import { asFailure, asValue } from '@numen/result'
import type { NoteApi } from '../../api/notes'
import { convertErrorCode } from './errorCode'

/** The calls the open notes are read and written through. */
export type NoteBufferApi = Pick<NoteApi, 'readNote' | 'writeNote'>

const mapFailure = (error: string) =>
  asFailure(error === 'notFound' ? error : convertErrorCode(error))

const endLine = (text: string): string => (text.endsWith('\n') ? text : `${text}\n`)

export const createNoteEditor = (api: NoteBufferApi, body: ShallowRef<string>): BufferEditor => ({
  read: async (path) => {
    const answer = await api.readNote(path)
    if (!answer.ok) return mapFailure(answer.error)
    return asValue({ text: answer.value.body, at: answer.value.at ?? '' })
  },
  write: async (path, text, baseline) => {
    const noteBaseline = baseline && { prose: baseline.text, stat: baseline.at }
    const answer = await api.writeNote(path, text, noteBaseline, true)
    return answer.ok ? asValue(answer.value.at ?? '') : mapFailure(answer.error)
  },
  // The core ends the text it writes with a line break, so the texts are compared with one each.
  isSameText: (found, sent) => endLine(found) === endLine(sent),
  getText: () => body.value,
  // The view of a note holds back an outside text itself while a word is being composed.
  canReplaceText: () => true,
  replaceText: (text) => {
    body.value = text
  },
})
