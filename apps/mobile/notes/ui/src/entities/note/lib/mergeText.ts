import { divideChange, findLineChanges, type LineChange } from './lineChanges'

type SideChange = LineChange & { readonly isMine: boolean }

const endLine = (text: string): string => (text === '' || text.endsWith('\n') ? text : `${text}\n`)

const findSideChanges = (base: readonly string[], text: string, isMine: boolean): SideChange[] =>
  findLineChanges(base, text.split('\n'))
    .flatMap((change) => divideChange(base, change))
    .map((change) => ({ ...change, isMine }))

function groupChanges(changes: readonly SideChange[]): SideChange[][] {
  const groups: SideChange[][] = []
  let start = -1
  let end = -1
  for (const change of [...changes].sort((a, b) => a.start - b.start || a.end - b.end)) {
    const isSamePlace = change.start === start && change.end === end
    if (change.start < end || isSamePlace) {
      groups.at(-1)?.push(change)
      end = Math.max(end, change.end)
    } else {
      groups.push([change])
      ;({ start, end } = change)
    }
  }
  return groups
}

function joinGroup(group: readonly SideChange[]): readonly string[] {
  const mine = group.filter((change) => change.isMine).flatMap((change) => change.lines)
  const theirs = group.filter((change) => !change.isMine).flatMap((change) => change.lines)
  return mine.join('\n') === theirs.join('\n') && mine.length === theirs.length
    ? mine
    : mine.concat(theirs)
}

/**
 * Joins two changes of one text, line by line: `mine` and `theirs` were both made from `base`. A line changed on one
 * side is taken from that side. Lines changed on both sides are kept from both, those of `mine` first, and a change
 * made the same on both sides is kept once. A line removed on one side and changed on the other stays as changed. A
 * line break missing at the end of `mine` alone is no change.
 */
export function mergeText(base: string, mine: string, theirs: string): string {
  if (theirs === base) return mine
  const isEnded = theirs.endsWith('\n')
  const lines = (isEnded ? endLine(base) : base).split('\n')
  const changes = [
    ...findSideChanges(lines, isEnded ? endLine(mine) : mine, true),
    ...findSideChanges(lines, theirs, false),
  ]

  const merged: string[][] = []
  let next = 0
  for (const group of groupChanges(changes)) {
    const start = Math.min(...group.map((change) => change.start))
    merged.push(lines.slice(next, start), [...joinGroup(group)])
    next = Math.max(...group.map((change) => change.end))
  }
  return merged
    .concat([lines.slice(next)])
    .flat()
    .join('\n')
}
