/** The text of a path setting, taken apart and named for the field that shows it. */

/** The paths held in a setting, one to a line. */
export function parsePaths(rawPaths: string): string[] {
  return rawPaths
    .split('\n')
    .map((one) => one.trim())
    .filter((one) => one !== '')
}

/** What the button that chooses a path says: a setting of many paths adds one when it can say so. */
export function getChooseButtonLabel(
  isMulti: boolean | undefined,
  words: { readonly pathChoose: string; readonly pathAdd?: string },
): string {
  if (isMulti) {
    return words.pathAdd ?? words.pathChoose
  }
  return words.pathChoose
}

/** A path shortened to its last two parts, where it has more than two. */
export function formatPathLabel(rawPath: string): string {
  const parts = rawPath.split(/[\\/]/).filter((one) => one !== '')
  return parts.length > 2 ? `…/${parts.slice(-2).join('/')}` : rawPath
}
