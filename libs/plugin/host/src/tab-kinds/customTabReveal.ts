/**
 * The line a note tab is requested to open on, passed to its editor when there is one to take it.
 * The editor settles the request once it shows the line, which is after it holds its text.
 */
import type { EditorHandle } from '@numen/plugin-sdk'

export function createLineReveal() {
  let editor: EditorHandle | null = null
  let owed: number | null = null

  const settle = async (): Promise<void> => {
    const target = editor
    const line = owed
    if (line === null || !target?.reveal) return
    await target.reveal(line)
    if (owed === line && editor === target) owed = null
  }

  return {
    attach: (attached: EditorHandle | null): Promise<void> => {
      editor = attached
      return settle()
    },
    measure: (): void => editor?.measure?.(),
    reveal: (line: number): Promise<void> => {
      owed = line
      return settle()
    },
  }
}
