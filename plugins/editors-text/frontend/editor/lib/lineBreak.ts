/** The line break a text is written with: the first one in it, and `\n` in a text of one line. */
export type LineBreak = '\n' | '\r\n'

export function findLineBreak(text: string): LineBreak {
  const at = text.indexOf('\n')
  // Stryker disable next-line EqualityOperator,ConditionalExpression: a break at the start, or none, has no character before it that could be a carriage return
  return at > 0 && text[at - 1] === '\r' ? '\r\n' : '\n'
}

/** The lines of a document as one text, each break written as `lineBreak`. */
export function joinLines(lines: readonly string[], lineBreak: LineBreak): string {
  return lines.join(lineBreak)
}
