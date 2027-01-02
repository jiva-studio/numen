import { parser, Table } from '@lezer/markdown'
import type { SyntaxNode } from '@lezer/common'
import { asFailure, asValue, getWikiImagePath, type Result } from '@numen/plugin-sdk'
import { resolvePath } from './paths'

const markdown = parser.configure(Table)

function readAddress(source: string, node: SyntaxNode): string {
  const url = node.getChild('URL')
  if (!url) return ''
  const address = source.slice(url.from, url.to)
  const path = address.startsWith('<') && address.endsWith('>') ? address.slice(1, -1) : address
  return path.replace(/\\([()<>])/gu, '$1')
}

export interface Image {
  readonly address: string
  readonly alt: string
  readonly width?: number
  readonly isWiki?: boolean
}

export function readImage(source: string): Result<Image, 'invalid'> {
  const wiki = source.startsWith('!') && getWikiImagePath(source)
  if (wiki) {
    const size = /\|([1-9]\d{0,4})\]\]$/u.exec(source)
    return asValue({
      address: wiki,
      alt: wiki,
      isWiki: true,
      ...(size && { width: Number(size[1]) }),
    })
  }
  const node = markdown.parse(source).topNode.firstChild?.firstChild
  if (node?.name !== 'Image') return asFailure('invalid')
  const address = readAddress(source, node)
  const end = node.getChildren('LinkMark')[1]
  if (!address || !end) return asFailure('invalid')
  const label = source.slice(2, end.from)
  const size = /\|([1-9]\d{0,4})$/u.exec(label)
  const alt = label.slice(0, size?.index).replace(/\\([\\[\]])/gu, '$1')
  return asValue({ address, alt, ...(size && { width: Number(size[1]) }) })
}

function addPath(note: string, address: string, used: Set<string>): void {
  const path = resolvePath(note, address)
  if (path.ok) used.add(path.value)
}

function addWikiImage(note: string, source: string, used: Set<string>, names: Set<string>): void {
  const address = getWikiImagePath(source)
  if (!address) return
  if (!address.includes('/')) names.add(address)
  addPath(note, address, used)
  if (!address.startsWith('.')) addPath('', address, used)
}

export function collectReferences(
  note: string,
  body: string,
  used: Set<string>,
  names = new Set<string>(),
): void {
  markdown.parse(body).iterate({
    enter(node) {
      if (node.name !== 'Image' && node.name !== 'Link' && node.name !== 'LinkReference') return
      const address = readAddress(body, node.node)
      if (address) addPath(note, address, used)
      else addWikiImage(note, body.slice(node.from, node.to), used, names)
    },
  })
}
