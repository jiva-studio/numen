import { chataddress } from '@numen/plugin-sdk/contracts'
import type { VaultFile } from '@/entities/file'

const VAULT_SCHEME = 'numen:'

export function isExternalReplyLink(href: string): boolean {
  return /^(?:https?:\/\/|mailto:|tel:)/iu.test(href)
}

export function readReplyLinkPath(href: string, files: readonly VaultFile[]): string | undefined {
  if (chataddress.parse(href).kind !== 'other') return undefined
  const isVaultLink = href.startsWith(VAULT_SCHEME)
  const address = isVaultLink ? href.slice(VAULT_SCHEME.length) : href
  const [encoded = ''] = address.split(/[?#]/u, 1)
  const path = decodeReplyPath(encoded)
  return path && (isVaultLink || files.some((file) => file.path === path)) ? path : undefined
}

export function getReplyLinkPieces(text: string, files: readonly VaultFile[]) {
  const byPath = new Set(files.map(({ path }) => path))
  const byTitle = new Map<string, string | undefined>()
  for (const file of files) {
    if (file.isNote) byTitle.set(file.title, byTitle.has(file.title) ? undefined : file.path)
  }
  return Array.from(text.matchAll(/\[\[([^\]|\n]+)(?:\|([^\]\n]+))?\]\]/gu)).flatMap(
    ([raw, address = '', label]) => {
      const name = address.trim()
      const path = byPath.has(name) ? name : byTitle.get(name)
      return path
        ? [{ raw, href: VAULT_SCHEME + encodeURIComponent(path), text: label || name }]
        : []
    },
  )
}

function decodeReplyPath(encoded: string): string | undefined {
  let path: string
  try {
    path = decodeURIComponent(encoded).replace(/^\.\//u, '')
  } catch {
    return undefined
  }
  if (/[\\:\p{Cc}]/u.test(path)) return undefined
  const segments = path.split('/')
  return segments.every((segment) => segment !== '' && segment !== '.' && segment !== '..')
    ? path
    : undefined
}
