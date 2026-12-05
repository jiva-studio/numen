/**
 * What tells two vaults of one name apart on the list: the folder each lies in.
 */

/** What of a vault the folders are read from. */
interface NamedFolder {
  readonly id: string
  readonly name: string
  readonly path: string
}

const getParentFolder = (path: string): string => {
  const parts = path.split(/[\\/]/)
  while (parts.length > 1 && parts.at(-1) === '') parts.pop()
  const parent = parts.at(-2)
  if (parent === undefined) return ''
  // A vault directly under the root has an empty first part, and the root is named by its separator.
  return parent === '' ? '/' : parent
}

/** The parent folder of every vault whose name another vault of the list has too, by identity. */
export const getFolderNotes = (vaults: readonly NamedFolder[]): ReadonlyMap<string, string> => {
  const counts = new Map<string, number>()
  for (const one of vaults) counts.set(one.name, (counts.get(one.name) ?? 0) + 1)
  const notes = new Map<string, string>()
  for (const one of vaults) {
    if ((counts.get(one.name) ?? 0) > 1) notes.set(one.id, getParentFolder(one.path))
  }
  return notes
}
