import type { VaultFile } from '@/entities/file'
import { findItems } from './home'

/** What an address in the text of a note leads to: a file of the vault or a page of the web. */
export type LinkTarget =
  { readonly kind: 'file'; readonly path: string } | { readonly kind: 'web'; readonly url: string }

const NAME_SCHEME = 'name://'
const WEB_ADDRESS = /^https?:\/\//iu
const SCHEME = /^[a-z][a-z\d+.-]*:/iu

const removeFragment = (address: string): string => address.replace(/#.*$/u, '')

function decodeAddress(address: string): string {
  try {
    return decodeURIComponent(address)
  } catch {
    return address
  }
}

function resolvePath(folder: string, address: string): string {
  const parts = address.startsWith('/') || !folder ? [] : folder.split('/')
  for (const part of address.split('/')) {
    if (part === '..') parts.pop()
    else if (part !== '' && part !== '.') parts.push(part)
  }
  return parts.join('/')
}

const findPath = (files: readonly VaultFile[], path: string): string | undefined =>
  files.find((one) => one.path === path || one.path === `${path}.md`)?.path

const findByName = (files: readonly VaultFile[], name: string): string | undefined =>
  files.find((one) => one.title === name)?.path ?? findPath(files, name)

function findLinkedPath(
  address: string,
  folder: string,
  files: readonly VaultFile[],
): string | undefined {
  if (address.startsWith(NAME_SCHEME)) {
    const name = address.slice(NAME_SCHEME.length)
    return findByName(files, name) ?? findByName(files, removeFragment(name))
  }
  if (SCHEME.test(address)) return undefined
  const path = removeFragment(address)
  return path ? findPath(files, resolvePath(folder, decodeAddress(path))) : undefined
}

/**
 * What an address in a note of `folder` leads to: `name://` and a title or a path names a note, http and https a page
 * of the web, and an address without a scheme a file by its path from the folder. Any other address leads nowhere.
 */
export function findLinkTarget(
  address: string,
  folder: string,
  files: readonly VaultFile[],
): LinkTarget | undefined {
  const written = address.replace(/^<(.*)>$/u, '$1')
  if (WEB_ADDRESS.test(written)) return { kind: 'web', url: written }
  const path = findLinkedPath(written, folder, files)
  return path === undefined ? undefined : { kind: 'file', path }
}

/** How many notes a wikilink that is typed is offered. */
const MAX_LINK_CHOICES = 20

const NO_HITS: ReadonlyMap<string, unknown> = new Map()

/** The notes a wikilink that is typed can name, by the words typed of their title. */
export const findLinkChoices = (files: readonly VaultFile[], query: string) =>
  findItems(
    files.filter((one) => one.isNote),
    query,
    NO_HITS,
    MAX_LINK_CHOICES,
  ).map(({ title }) => ({ title, type: 'note' as const }))
