// The node spans the delimiters and the quote markers on continuation lines.
export function getDisplayFormula(source: string): string {
  return source
    .slice(2, -2)
    .replace(/\n(?:[ \t]*>[ \t]?)+/gu, '\n')
    .replace(/^(\s*)#(?!\d)/gmu, '$1\\#')
}
