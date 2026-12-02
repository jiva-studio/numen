/**
 * The kind of each source of the index, told by its file extension, and the sources and chunks of
 * each kind.
 */
import type { ExtensionStats } from '@numen/plugin-sdk'
import type { Kind, KindCount } from '../types'

const NOTE_EXTENSIONS = ['md', 'markdown', 'mdx', 'txt']

const MEDIA_EXTENSIONS = [
  'mp3',
  'm4a',
  'm4b',
  'aac',
  'wav',
  'flac',
  'ogg',
  'oga',
  'opus',
  'wma',
  'mp4',
  'm4v',
  'mov',
  'mkv',
  'webm',
  'avi',
  'mpeg',
  'mpg',
]

const EXTENSION_KINDS: ReadonlyMap<string, Kind> = new Map<string, Kind>([
  ...NOTE_EXTENSIONS.map((extension): [string, Kind] => [extension, 'notes']),
  ['pdf', 'pdf'],
  ['epub', 'epub'],
  ...MEDIA_EXTENSIONS.map((extension): [string, Kind] => [extension, 'media']),
])

const KIND_ORDER: readonly Kind[] = ['notes', 'pdf', 'epub', 'media', 'other']

/** The kind of source a file extension tells, in lower case and without the dot. */
export function getKind(extension: string): Kind {
  return EXTENSION_KINDS.get(extension) ?? 'other'
}

/**
 * The sources and chunks of the extensions added up by kind, in the fixed order of the kinds, with a
 * kind that holds no source left out.
 */
export function groupByKind(extensions: readonly ExtensionStats[]): KindCount[] {
  const totals = new Map<Kind, { sources: number; chunks: number }>()
  for (const one of extensions) {
    const kind = getKind(one.extension)
    const total = totals.get(kind) ?? { sources: 0, chunks: 0 }
    totals.set(kind, {
      sources: total.sources + one.sourceCount,
      chunks: total.chunks + one.chunkCount,
    })
  }
  return KIND_ORDER.flatMap((kind) => {
    const total = totals.get(kind)
    return total && total.sources > 0 ? [{ kind, ...total }] : []
  })
}
