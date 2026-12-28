/**
 * The version of a file as the one string the window carries it: `<size>:<version>:<hash> <mtime> <path>`.
 * A deck and a card model have `<hash>:<textHash>` in the place of the hash.
 */
import type { FileStat } from '../lib/wire/notes'

/** The file a response came out of as one string, and nothing where the response names none. */
export const formatFingerprint = (at?: FileStat): string | undefined =>
  at &&
  `${[at.size, at.version, at.hash, ...(at.textHash ? [at.textHash] : [])].join(':')} ${at.mtime} ${at.path}`

/** The path holds spaces, and is everything after the first two parts. */
export const parseFingerprint = (fingerprint: string): FileStat => {
  const [head = '', mtime, ...rest] = fingerprint.split(' ')
  const [size, version, hash, textHash, ...extra] = head.split(':')
  if (
    size === undefined ||
    version === undefined ||
    hash === undefined ||
    extra.length > 0 ||
    mtime === undefined ||
    rest.join(' ') === ''
  )
    throw new Error(`not the fingerprint of a file: ${fingerprint}`)
  return {
    path: rest.join(' '),
    size: Number(size),
    mtime,
    hash,
    version,
    ...(textHash ? { textHash } : {}),
  }
}

const getTextHash = (fingerprint: string): string | undefined =>
  fingerprint.split(' ')[0]?.split(':')[3]

/** Whether two versions of a deck or a card model have one text, whatever their properties are. */
export const isSameTextVersion = (one: string, other: string): boolean => {
  const hash = getTextHash(one)
  return one === other || (hash !== undefined && hash === getTextHash(other))
}
