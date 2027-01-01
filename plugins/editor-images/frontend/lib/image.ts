import { parser, Table } from '@lezer/markdown'
import type { SyntaxNode } from '@lezer/common'
import { asFailure, asValue, type Result } from '@numen/plugin-sdk'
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
}

export function readImage(source: string): Result<Image, 'invalid'> {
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

export function collectReferences(note: string, body: string, used: Set<string>): void {
  markdown.parse(body).iterate({
    enter(node) {
      if (node.name !== 'Image' && node.name !== 'Link' && node.name !== 'LinkReference') return
      const address = readAddress(body, node.node)
      const path = resolvePath(note, address)
      if (path.ok) used.add(path.value)
    },
  })
}
