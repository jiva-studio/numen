/**
 * How the window reads, writes and shows one text file. The text on screen has `\n` at the end of each line,
 * and the file keeps the line break it is written with.
 */
import { asFailure, asValue, type BufferEditor } from '@numen/plugin-sdk'
import type { TextFiles } from '../api/textFiles'
import type { TextFileFailure } from '../../words'
import { findLineBreak, replaceLineBreaks, type LineBreak } from '../lib/lineBreak'
import type { TextScreen } from './createTextScreen'

/** The failure of a file that is not there when its tab opens. The window makes no file of that tab. */
const MISSING: TextFileFailure = 'missing'

export function createTextFileEditor(files: TextFiles, screen: TextScreen): BufferEditor {
  const lineBreaks = new Map<string, LineBreak>()
  let lastLineBreak: LineBreak = '\n'
  let isRead = false

  const keepLineBreak = (at: string, lineBreak: LineBreak): void => {
    lineBreaks.set(at, lineBreak)
    lastLineBreak = lineBreak
  }

  return {
    read: async (path) => {
      const answer = await files.readText(path)
      if (!answer.ok) {
        return asFailure(answer.error === 'notFound' && !isRead ? MISSING : answer.error)
      }
      isRead = true
      const { text, at } = answer.value
      keepLineBreak(at, findLineBreak(text))
      return asValue({ text: replaceLineBreaks(text, '\n'), at })
    },
    write: async (path, text, baseline) => {
      const lineBreak = (baseline && lineBreaks.get(baseline.at)) ?? lastLineBreak
      const written = replaceLineBreaks(text, lineBreak)
      const answer = await files.writeText(path, written, baseline?.at ?? null)
      if (answer.ok) {
        lineBreaks.clear()
        keepLineBreak(answer.value, lineBreak)
      }
      return answer
    },
    isSameText: (found, sent) => found === sent,
    getText: screen.getText,
    canReplaceText: () => !screen.isComposing(),
    replaceText: screen.show,
  }
}
