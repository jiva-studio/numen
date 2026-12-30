import { chataddress } from '@numen/plugin-sdk/contracts'
import { findNamedFiles, type VaultFile } from '@/entities/file'

const VAULT_SCHEME = 'numen:'
const NAME_SCHEME = 'name://'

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

/** Every wikilink of the text as a link. One whose name no file has gets an address that opens nothing. */
export function getReplyLinkPieces(text: string, files: readonly VaultFile[]) {
  return Array.from(text.matchAll(/\[\[([^\]|\n]+)(?:\|([^\]\n]*))?\]\]/gu)).map(
    ([written, address = '', label]) => {
      const name = address.replace(/\\$/u, '').trim()
      const path = findNamedFiles(files, name).at(0)?.path
      // The bar is escaped in a table, and the cell holds it without the backslash.
      const raw = written.replace('\\|', '|')
      const href =
        path === undefined
          ? NAME_SCHEME + encodeURIComponent(name)
          : VAULT_SCHEME + encodeURIComponent(path)
      return { raw, href, text: label || name }
    },
  )
}

/** The addresses of the links whose name no file has. */
export const getUnresolvedReplyLinks = (
  links: ReturnType<typeof getReplyLinkPieces>,
): readonly string[] => links.map(({ href }) => href).filter((href) => href.startsWith(NAME_SCHEME))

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
