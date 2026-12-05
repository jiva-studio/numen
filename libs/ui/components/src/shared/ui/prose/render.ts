/**
 * Renders Markdown as Vue nodes, parsed by markdown-it. Vue patches the tree it
 * rendered before, so prose arriving incrementally keeps the existing DOM, and a
 * newly arrived word can be animated.
 *
 * HTML in the text is text. Where the caller names the root its files are served under, an HTML
 * picture of the text is drawn as its image, read from under that root.
 */
import MarkdownIt, { type Token } from 'markdown-it'
import { h, type VNode } from 'vue'
import { linkPieces, type LinkPieces, type LinkPiecesEnv } from '@/shared/lib/text/marks'
import { PICTURE, pictureBlocks, type Picture } from './picture'
import { WORD } from './word'

const marks = new MarkdownIt({ html: false, linkify: true }).use(linkPieces)
const marksWithPictures = new MarkdownIt({ html: false, linkify: true })
  .use(linkPieces)
  .use(pictureBlocks)

/** The attribute marking a link with no target. */
const REACHES = 'data-reaches'

/** The addresses a text points at that reach nothing. */
export type BrokenAddresses = ReadonlySet<string>

const NONE: BrokenAddresses = new Set()

const NO_PIECES: LinkPieces = new Map()

export const render = (
  text: string,
  deadAddresses: BrokenAddresses = NONE,
  pieces: LinkPieces = NO_PIECES,
  fileRoot?: string,
): VNode[] => {
  const env: LinkPiecesEnv = { pieces }
  if (fileRoot === undefined) return buildNodes(marks.parse(text, env), deadAddresses, '')
  return buildNodes(marksWithPictures.parse(text, env), deadAddresses, fileRoot)
}

/**
 * Tokens arrive flat, with the nesting recorded on them. A frame is one element
 * being filled; the token that closes it passes it to the parent frame.
 */
interface Frame {
  tag: string
  attrs: Record<string, string>
  children: (VNode | string)[]
}

const buildNodes = (
  tokens: readonly Token[],
  deadAddresses: BrokenAddresses,
  fileRoot: string,
): VNode[] => {
  const root: VNode[] = []
  // Stryker disable next-line ArrayDeclaration: a first entry of the stack is never read, as every closing token has its opener.
  const stack: Frame[] = []
  const getOpenChildren = (): (VNode | string)[] => stack.at(-1)?.children ?? root
  let placedCount = 0

  for (const token of tokens) {
    // A hidden token is one the marks imply and the reader never sees: the
    // paragraph markdown puts inside a tight list item.
    if (token.hidden) continue

    if (token.nesting === 1) {
      stack.push({ tag: token.tag, attrs: getAttributes(token, deadAddresses), children: [] })
      continue
    }
    if (token.nesting === -1) {
      for (const frame of stack.splice(-1)) {
        getOpenChildren().push(h(frame.tag, frame.attrs, frame.children))
      }
      continue
    }

    getOpenChildren().push(...block(token, deadAddresses, fileRoot, () => placedCount++))
  }
  return root
}

const block = (
  token: Token,
  deadAddresses: BrokenAddresses,
  fileRoot: string,
  next: () => number,
): (VNode | string)[] => {
  switch (token.type) {
    case 'inline':
      // Stryker disable next-line ArrayDeclaration: markdown-it always populates children on inline tokens
      return inline(token.children ?? [], deadAddresses, next)
    case 'hr':
      return [h('hr')]
    case PICTURE:
      return [drawPicture(token.meta as Picture, fileRoot)]
    default:
      // A fence or a code block.
      return [h('pre', getAttributes(token), [h('code', token.content)])]
  }
}

const inline = (
  tokens: readonly Token[],
  deadAddresses: BrokenAddresses,
  next: () => number,
): (VNode | string)[] => {
  const root: (VNode | string)[] = []
  // Stryker disable next-line ArrayDeclaration: a first entry of the stack is never read, as every closing token has its opener.
  const stack: Frame[] = []
  const getOpenChildren = (): (VNode | string)[] => stack.at(-1)?.children ?? root

  for (const token of tokens) {
    if (token.nesting === 1) {
      stack.push({ tag: token.tag, attrs: getAttributes(token, deadAddresses), children: [] })
      continue
    }
    if (token.nesting === -1) {
      for (const frame of stack.splice(-1)) {
        getOpenChildren().push(h(frame.tag, frame.attrs, frame.children))
      }
      continue
    }

    getOpenChildren().push(...mark(token, next))
  }
  return root
}

const mark = (token: Token, next: () => number): (VNode | string)[] => {
  switch (token.type) {
    case 'text':
      return splitWords(token.content, next)
    case 'code_inline':
      return [h('code', { key: next() }, token.content)]
    case 'softbreak':
      return [' ']
    case 'hardbreak':
      return [h('br')]
    default:
      // An image.
      // Stryker disable next-line ArrayDeclaration: markdown-it always populates children on image tokens
      return [h('img', { ...getAttributes(token), alt: getPlainText(token.children ?? []) })]
  }
}

/**
 * A picture with an image for each color scheme draws both in one cell, and the stylesheet masks
 * away the one the color scheme of the prose does not choose: the scheme the window applies, which
 * `prefers-color-scheme` does not follow. The dark image is not read out, as it says what the light
 * one says.
 */
const drawPicture = (picture: Picture, fileRoot: string): VNode => {
  const size = { width: picture.width, height: picture.height }
  const light = { src: fileRoot + picture.light, alt: picture.alt, ...size }
  if (picture.dark === picture.light) return h('div', { class: 'prose-picture' }, [h('img', light)])
  return h('div', { class: 'prose-picture' }, [
    h('img', { ...light, class: 'prose-picture__light' }),
    h('img', { src: fileRoot + picture.dark, alt: '', ...size, class: 'prose-picture__dark' }),
  ])
}

const getPlainText = (tokens: readonly Token[]): string =>
  tokens
    .map((token) => {
      // Stryker disable next-line ArrayDeclaration,LogicalOperator: markdown-it always populates children on image tokens
      if (token.type === 'image') return getPlainText(token.children ?? [])
      if (token.type === 'softbreak' || token.type === 'hardbreak') return ' '
      return token.content
    })
    .join('')

/* Stryker disable Regex: splitting by (\s+) or (\S+) with empty filter yields alternating whitespace and non-whitespace runs */
const splitWords = (text: string, next: () => number): (VNode | string)[] =>
  text
    .split(/(\s+)/)
    .filter((piece) => piece !== '')
    .map((piece) => (/^\s+$/.test(piece) ? piece : h('span', { key: next(), class: WORD }, piece)))
/* Stryker restore Regex */

const getAttributes = (
  token: Token,
  deadAddresses: BrokenAddresses = NONE,
): Record<string, string> => {
  const content: Record<string, string> = Object.fromEntries(
    (token.attrs ?? []).map(([name, value]) => [name, String(value)]),
  )
  const href = content.href
  // Stryker disable next-line ConditionalExpression: href !== undefined narrows string | undefined for deadAddresses.has
  if (href !== undefined && deadAddresses.has(href)) content[REACHES] = 'nothing'
  return content
}
