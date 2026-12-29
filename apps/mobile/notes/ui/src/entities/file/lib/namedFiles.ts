import type { VaultFile } from './file'

type NameIndex = ReadonlyMap<string, readonly VaultFile[]>

const NOTE_EXTENSION = '.md'

const indexes = new WeakMap<readonly VaultFile[], NameIndex>()

const normalizeName = (name: string): string => name.normalize('NFC').toLowerCase()

const getNames = ({ path, title }: VaultFile): readonly string[] => [
  path,
  ...(path.endsWith(NOTE_EXTENSION) ? [path.slice(0, -NOTE_EXTENSION.length)] : []),
  title,
]

function getIndex(files: readonly VaultFile[]): NameIndex {
  const known = indexes.get(files)
  if (known) return known
  const index = new Map<string, VaultFile[]>()
  for (const file of files) {
    for (const name of new Set(getNames(file).map(normalizeName))) {
      const named = index.get(name)
      if (named) named.push(file)
      else index.set(name, [file])
    }
  }
  indexes.set(files, index)
  return index
}

function findWhole(files: readonly VaultFile[], name: string): readonly VaultFile[] {
  const named = getIndex(files).get(normalizeName(name)) ?? []
  const byPath = named.filter(({ path }) => path === name || path === name + NOTE_EXTENSION)
  if (byPath.length > 0) return byPath
  const byTitle = named.filter(({ title }) => title === name)
  return byTitle.length > 0 ? byTitle : named
}

/**
 * The files a wikilink names: by the path, with or without `.md`, else by the title, else by either in another case or
 * another Unicode form. A name no file has is read again without the heading after `#`.
 */
export function findNamedFiles(files: readonly VaultFile[], name: string): readonly VaultFile[] {
  const whole = findWhole(files, name)
  if (whole.length > 0) return whole
  const heading = name.indexOf('#')
  return heading > 0 ? findWhole(files, name.slice(0, heading).trim()) : []
}
