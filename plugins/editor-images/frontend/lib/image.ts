import { parser, Table } from '@lezer/markdown'
import type { SyntaxNode } from '@lezer/common'
import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
import { getImageType, resolvePath } from './paths'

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

function getWikiImagePath(source: string): string | undefined {
  const match = /^!?\[\[([^\][\n]+)\]\]$/u.exec(source)
  const path = match?.[1]?.split(/[|#]/u)[0]?.trim()
  return path && getImageType(path) ? path : undefined
}

function readWikiImage(source: string): Result<Image, 'invalid'> {
  const address = getWikiImagePath(source)
  if (!address) return asFailure('invalid')
  const size = /\|([1-9]\d{0,4})\]\]$/u.exec(source)
  return asValue({ address, alt: address, isWiki: true, ...(size && { width: Number(size[1]) }) })
}

export function readImage(source: string): Result<Image, 'invalid'> {
  if (source.startsWith('![[') && source.endsWith(']]')) return readWikiImage(source)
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
  const address = getWikiImagePath(source.replace(/\\\|/gu, '|'))
  if (!address) return
  if (!address.includes('/')) names.add(address)
  addPath(note, address, used)
  if (!address.startsWith('.')) addPath('', address, used)
}

function addHtmlImages(note: string, source: string, used: Set<string>): void {
  const tags = source.matchAll(/<img\b(?:[^>"']|"[^"]*"|'[^']*')*>/giu)
  for (const tag of tags) {
    const attributes = tag[0].matchAll(
      /([^\s"'=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>]+)))?/gu,
    )
    for (const attribute of attributes) {
      if (attribute[1]?.toLowerCase() !== 'src') continue
      const address = attribute[2] ?? attribute[3] ?? attribute[4]
      if (address) addPath(note, address.trim(), used)
      break
    }
  }
}

function addReference(
  note: string,
  body: string,
  node: SyntaxNode,
  references: {
    used: Set<string>
    names: Set<string>
  },
): void {
  const { used, names } = references
  if (node.name === 'HTMLTag' || node.name === 'HTMLBlock') {
    addHtmlImages(note, body.slice(node.from, node.to), used)
    return
  }
  if (node.name !== 'Image' && node.name !== 'Link' && node.name !== 'LinkReference') return
  const address = readAddress(body, node)
  if (address) {
    addPath(note, address, used)
    return
  }
  // Lezer includes the outer brackets of embeds and only the inner brackets of wiki links.
  const source =
    node.name === 'Link' ? body.slice(node.from - 1, node.to + 1) : body.slice(node.from, node.to)
  addWikiImage(note, source, used, names)
}

export function collectReferences(
  note: string,
  body: string,
  used: Set<string>,
  names = new Set<string>(),
): void {
  const references = { used, names }
  markdown.parse(body).iterate({
    enter(node) {
      if (node.name === 'TableRow' || node.name === 'TableHeader') {
        // A width separator can split an image into two table cells.
        const row = body.slice(node.from, node.to)
        parser.parse(row).iterate({
          enter(cell) {
            addReference(note, row, cell.node, references)
          },
        })
        return false
      }
      addReference(note, body, node.node, references)
    },
  })
}
