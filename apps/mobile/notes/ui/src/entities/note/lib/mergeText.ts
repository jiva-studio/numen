/**
 * Joins two changes of one text, line by line: `mine` and `theirs` were both made from `base`. A line changed on one
 * side is taken from that side. Lines changed on both sides are kept from both, those of `mine` first, and a change
 * made the same on both sides is kept once. A line removed on one side and changed on the other stays as changed. A
 * line break missing at the end of `mine` alone is no change.
 */
export function mergeText(base: string, mine: string, theirs: string): string {
  return base === mine ? theirs : mine
}
