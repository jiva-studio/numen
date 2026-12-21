/** A fingerprint as rows of its groups, four to a row, so a whole fingerprint reads without a cut. */
const GROUPS_PER_ROW = 4

export function splitInRows(fingerprint: string): string[] {
  const groups = fingerprint.split(/\s+/).filter((group) => group !== '')
  const rows: string[] = []
  for (let at = 0; at < groups.length; at += GROUPS_PER_ROW) {
    rows.push(groups.slice(at, at + GROUPS_PER_ROW).join(' '))
  }
  return rows
}
