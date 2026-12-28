/** The line break a text is written with: the first one in it, and `\n` in a text of one line. */
export type LineBreak = '\n' | '\r\n'

export function findLineBreak(text: string): LineBreak {
  const at = text.indexOf('\n')
  return text[at - 1] === '\r' ? '\r\n' : '\n'
}

/** The text with each of its breaks, of any kind, written as `lineBreak`. */
export function replaceLineBreaks(text: string, lineBreak: LineBreak): string {
  return text.replace(/\r\n?|\n/g, lineBreak)
}
