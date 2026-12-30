import { chataddress } from '@numen/plugin-sdk/contracts'
import { findNamedFiles, type VaultFile } from '@/entities/file'
import { getNoteName } from './chat'

const VAULT_SCHEME = 'numen:'
const NAME_SCHEME = 'name://'
const NOTE_SCHEME = 'note://'
const WIKILINK = /\[\[([^\]|\n]+)(?:\|([^\]\n]*))?\]\]/gu

export type ChatTarget = Extract<chataddress.Address, { kind: 'chat' }>

export type ReplyDestination =
  | ChatTarget
  | { readonly kind: 'invalid' }
  | { readonly kind: 'file'; readonly path: string }
  | { readonly kind: 'other' }

export function isExternalReplyLink(href: string): boolean {
  return /^(?:https?:\/\/|mailto:|tel:)/iu.test(href)
}

export function readReplyDestination(href: string, files: readonly VaultFile[]): ReplyDestination {
  const target = chataddress.parse(href)
  if (target.kind !== 'other') return target
  const isVaultLink = href.startsWith(VAULT_SCHEME)
  const address = isVaultLink ? href.slice(VAULT_SCHEME.length) : href
  const [encoded = ''] = address.split(/[?#]/u, 1)
  const path = decodeReplyPath(encoded)
  if (path === undefined) return { kind: 'other' }
  const isListed = files.some((file) => file.path === path)
  return isListed || (isVaultLink && isPlainPath(path)) ? { kind: 'file', path } : { kind: 'other' }
}

/**
 * Every wikilink of the text as a link. A `note://` address is looked up in `notePaths` and shows the title of its
 * note. A link that reaches no file gets an address that opens nothing.
 */
export function getReplyLinkPieces(
  text: string,
  files: readonly VaultFile[],
  notePaths?: ReadonlyMap<string, string>,
) {
  return Array.from(text.matchAll(WIKILINK)).map(([written, address = '', label]) => {
    const name = getLinkName(address)
    const notePath = notePaths?.get(name)
    const path = notePath ?? findNamedFiles(files, name).at(0)?.path
    // The bar is escaped in a table, and the cell holds it without the backslash.
    const raw = written.replace('\\|', '|')
    const href =
      path === undefined
        ? NAME_SCHEME + encodeURIComponent(name)
        : VAULT_SCHEME + encodeURIComponent(path)
    const title = notePath === undefined ? name : getTitle(files, notePath)
    return { raw, href, text: label || title }
  })
}

/** The `note://` addresses the wikilinks of the text name. */
export const findNoteAddresses = (text: string): readonly string[] =>
  Array.from(text.matchAll(WIKILINK), ([, address = '']) => getLinkName(address)).filter((name) =>
    name.startsWith(NOTE_SCHEME),
  )

/** The addresses of the links whose name no file has. */
export const getUnresolvedReplyLinks = (
  links: ReturnType<typeof getReplyLinkPieces>,
): readonly string[] => links.map(({ href }) => href).filter((href) => href.startsWith(NAME_SCHEME))

const getLinkName = (address: string): string => address.replace(/\\$/u, '').trim()

const getTitle = (files: readonly VaultFile[], path: string): string =>
  files.find((file) => file.path === path)?.title ?? getNoteName(path)

function decodeReplyPath(encoded: string): string | undefined {
  try {
    return decodeURIComponent(encoded).replace(/^\.\//u, '')
  } catch {
    return undefined
  }
}

function isPlainPath(path: string): boolean {
  return (
    !/[\\:\p{Cc}]/u.test(path) &&
    path.split('/').every((segment) => segment !== '' && segment !== '.' && segment !== '..')
  )
}
