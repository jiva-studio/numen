/**
 * What the core in memory reads out of the files of a made-up vault: the notes around one, with the siblings its
 * parents give it and the labels written on the links, the notes whose prose holds the words of a search, with the
 * position of each match, and the notes whose titles have the typed words.
 */
import { NOTE_MARKER, NOTE_RELATION, NOTE_ROLE, type NoteRoleCode } from '@numen/core-client'
import type { Entry } from './entries'
import { getHistoryResults } from './historySearch'

function getSides(entries: readonly Entry[], focus: string) {
  const entry = entries.find((one) => one.path === focus)
  const findReferrers = (side: 'parents' | 'children' | 'jumps') =>
    entries.filter((one) => one[side]?.includes(focus)).map((one) => one.path)
  const join = (own: readonly string[] | undefined, other: readonly string[]) => [
    ...new Set([...(own ?? []), ...other]),
  ]
  return {
    parents: join(entry?.parents, findReferrers('children')),
    children: join(entry?.children, findReferrers('parents')),
    jumps: join(entry?.jumps, findReferrers('jumps')),
  }
}

function getSiblings(entries: readonly Entry[], focus: string) {
  const { parents, children, jumps } = getSides(entries, focus)
  const near = new Set([focus, ...parents, ...children, ...jumps])
  const all = parents.flatMap((parent) =>
    getSides(entries, parent).children.map((child) => ({ parent, child })),
  )
  return all.filter(
    ({ child }, at) => !near.has(child) && all.findIndex((one) => one.child === child) === at,
  )
}

function connect(entries: readonly Entry[], first: string, second: string, role: NoteRoleCode) {
  const getSide = (from: string, to: string) => {
    const label = entries.find((entry) => entry.path === from)?.labels?.[to]
    return label ? { label, note: from, marker: NOTE_MARKER.UNSPECIFIED } : undefined
  }
  return {
    first,
    second,
    role,
    firstSide: getSide(first, second),
    secondSide: getSide(second, first),
  }
}

export function getGraph(entries: readonly Entry[], focus: string) {
  if (!entries.some((entry) => entry.path === focus)) return {}
  const toNote = (path: string) => ({
    path,
    title: entries.find((entry) => entry.path === path)?.title ?? path,
  })
  const { parents, children, jumps } = getSides(entries, focus)
  const siblings = getSiblings(entries, focus)
  return {
    focus: toNote(focus),
    relatedNotes: [
      ...parents.map((path) => ({ note: toNote(path), relation: NOTE_RELATION.PARENT })),
      ...children.map((path) => ({ note: toNote(path), relation: NOTE_RELATION.CHILD })),
      ...jumps.map((path) => ({ note: toNote(path), relation: NOTE_RELATION.JUMP })),
      ...siblings.map(({ child }) => ({ note: toNote(child), relation: NOTE_RELATION.SIBLING })),
    ],
    noteConnections: [
      ...parents.map((path) => connect(entries, path, focus, NOTE_ROLE.CHILD)),
      ...children.map((path) => connect(entries, focus, path, NOTE_ROLE.CHILD)),
      ...jumps.map((path) => connect(entries, path, focus, NOTE_ROLE.JUMP)),
      ...siblings.map(({ parent, child }) => connect(entries, parent, child, NOTE_ROLE.CHILD)),
    ],
  }
}

const readPlain = (body: string): string =>
  body
    .split('\n')
    .filter((line) => !line.startsWith('# '))
    .map((line) => line.replace(/^(#+|-) /u, '').replaceAll(/\[\[|\]\]/gu, ''))
    .join('\n')

function findRanges(text: string, word: string) {
  const lower = text.toLowerCase()
  const ranges: { start: number; end: number }[] = []
  for (let at = lower.indexOf(word); at !== -1; at = lower.indexOf(word, at + word.length)) {
    ranges.push({ start: at, end: at + word.length })
  }
  return ranges
}

/** The notes with a title in which every typed word begins a word, at most `limit` of them. */
export function findTitles(entries: readonly Entry[], query: string, limit: number) {
  const typed = query.toLowerCase().split(/\s+/).filter(Boolean)
  return entries
    .filter(({ path, title }) => {
      const words = title.toLowerCase().split(/\s+/)
      return (
        path.endsWith('.md') &&
        typed.length > 0 &&
        typed.every((start) => words.some((word) => word.startsWith(start)))
      )
    })
    .slice(0, limit)
    .map(({ path, title }) => ({ note: { path, title } }))
}

export function findText(entries: readonly Entry[], query: string) {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return entries
    .map((entry) => ({ path: entry.path, text: readPlain(entry.body ?? '') }))
    .filter(
      ({ text }) => words.length > 0 && words.every((word) => text.toLowerCase().includes(word)),
    )
    .map(({ path, text }) => ({
      path,
      text,
      matchRanges: words
        .flatMap((word) => findRanges(text, word))
        .sort((first, second) => first.start - second.start),
    }))
}

export function findSources(
  entries: readonly Entry[],
  request: { query: string; kinds: readonly string[] },
  hasChatResults: boolean,
) {
  const selected = entries.filter(
    (entry) =>
      !request.kinds.length || request.kinds.includes(entry.path.endsWith('.md') ? 'note' : 'file'),
  )
  const chats =
    hasChatResults && request.kinds.includes('plugin') ? getHistoryResults(request.query) : []
  return [...chats, ...findText(selected, request.query)]
}
