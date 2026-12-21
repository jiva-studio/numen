/** The fingerprint of an identity as the settings show it. */

function readGroups(fingerprint: string): readonly string[] {
  return fingerprint.split(/\s+/).filter(Boolean)
}

/** The fingerprint in lines of four groups, such as "3F2A 91C0 7D4E 1B88" over "5A60 C2F7 0E39 84D1". */
export function breakFingerprint(fingerprint: string): string {
  const groups = readGroups(fingerprint)
  const lines: string[] = []
  for (let start = 0; start < groups.length; start += 4) lines.push(groups.slice(start, start + 4).join(' '))
  return lines.join('\n')
}

/** The first and the last group of the fingerprint, such as "3F2A … 84D1". */
export function shortenFingerprint(fingerprint: string): string {
  const groups = readGroups(fingerprint)
  return groups.length > 2 ? `${groups[0] ?? ''} … ${groups.at(-1) ?? ''}` : fingerprint
}
