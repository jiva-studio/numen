import { chataddress } from '@numen/plugin-sdk/contracts'
import { findNamedFiles, type VaultFile } from '@/entities/file'

const VAULT_SCHEME = 'numen:'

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

export function getReplyLinkPieces(text: string, files: readonly VaultFile[]) {
  return Array.from(text.matchAll(/\[\[([^\]|\n]+)(?:\|([^\]\n]*))?\]\]/gu)).flatMap(
    ([written, address = '', label]) => {
      const name = address.replace(/\\$/u, '').trim()
      const named = findNamedFiles(files, name)
      // The bar is escaped in a table, and the cell holds it without the backslash.
      const raw = written.replace('\\|', '|')
      return named.length === 1
        ? named.map(({ path }) => ({
            raw,
            href: VAULT_SCHEME + encodeURIComponent(path),
            text: label || name,
          }))
        : []
    },
  )
}

function decodeReplyPath(encoded: string): string | undefined {
  try {
    return decodeURIComponent(encoded).replace(/^\.\//u, '')
  } catch {
    return undefined
  }
}

/** Whether a path the vault does not list can be one of its files. */
function isPlainPath(path: string): boolean {
  return (
    !/[\\:\p{Cc}]/u.test(path) &&
    path.split('/').every((segment) => segment !== '' && segment !== '.' && segment !== '..')
  )
}
