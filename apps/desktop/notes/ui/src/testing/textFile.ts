/**
 * An editor of text files over files held in memory. The vault is the only part a test answers: the
 * editor asks it as an editor of a plugin does, and holds the text on screen.
 */
import type { BufferEditor } from '@numen/plugin-host'
import { asFailure, asValue, type Result } from '@numen/result'

type WriteAnswer = (path: string, text: string) => Result<string, string>

export function createTextFile(contents: Readonly<Record<string, string>>) {
  const files = new Map(Object.entries(contents))
  const reads: string[] = []
  const shown: string[] = []
  let screenText = ''
  let isComposing = false
  let answerWrite: WriteAnswer | undefined

  const editor: BufferEditor = {
    read: (path) => {
      reads.push(path)
      const text = files.get(path)
      return Promise.resolve(
        text === undefined ? asFailure('notFound') : asValue({ text, at: `at:${text}` }),
      )
    },
    write: (path, text, baseline) => {
      if (answerWrite) return Promise.resolve(answerWrite(path, text))
      if (baseline && !files.has(path)) return Promise.resolve(asFailure('notFound'))
      files.set(path, text)
      return Promise.resolve(asValue(`at:${text}`))
    },
    isSameText: (found, sent) => found === sent,
    getText: () => screenText,
    canReplaceText: () => !isComposing,
    replaceText: (text) => {
      screenText = text
      shown.push(text)
    },
  }

  return {
    editor,
    files,
    /** The paths read, in order. */
    reads,
    /** The texts the window put on screen, in order. */
    shown,
    getScreenText: (): string => screenText,
    /** The person changes the text on screen; the editor tells the window of it by itself. */
    type: (text: string): void => {
      screenText = text
    },
    setComposing: (value: boolean): void => {
      isComposing = value
    },
    answerWrites: (answer: WriteAnswer): void => {
      answerWrite = answer
    },
  }
}
