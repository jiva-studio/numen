/**
 * The HTML pictures of a text, on lines of their own: a `<picture>` with `<source>` elements and
 * an `<img>`, or an `<img>` alone. Nothing else of HTML is read. Lines with an element of another
 * kind, with text between the elements, or with an image whose path is not relative to the files
 * of the text stay the text they are written as. Of the attributes only the `media` and `srcset` of
 * a source and the `src`, `alt`, `width` and `height` of an image are read.
 */
import type { MarkdownIt, StateBlock } from 'markdown-it'

/** The type of the token a picture is parsed into. */
export const PICTURE = 'picture'

/**
 * A picture as it is drawn: the paths of the image in the light and in the dark color scheme,
 * relative to the files of the text and percent-encoded, and the attributes of the image.
 */
export type Picture = {
  readonly light: string
  readonly dark: string
  readonly alt: string
  readonly width: string | undefined
  readonly height: string | undefined
}

interface Tag {
  readonly name: string
  readonly isClosing: boolean
  readonly attrs: ReadonlyMap<string, string>
}

type Scheme = 'light' | 'dark'

const START = /^<(?:picture|img)[\s/>]/i
const TAG = /\s*<(\/?)([a-z]+)(?=[\s/>])((?:[^<>"']|"[^"]*"|'[^']*')*)>/giy
const ATTRIBUTE = /([^\s"'<>/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g
const SEGMENT = /^[^\s\\/?#%:]+$/u
const DENSITY = /^(?:\d+(?:\.\d+)?x|\d+w)$/
const SIZE = /^\d{1,5}$/
const SCHEME_MEDIA: Readonly<Record<string, Scheme>> = {
  '(prefers-color-scheme:light)': 'light',
  '(prefers-color-scheme:dark)': 'dark',
}

/** The path relative to the files of the text, percent-encoded, or undefined for any other. */
const getLocalPath = (raw: string): string | undefined => {
  const segments = raw.replace(/^\.\//, '').split('/')
  const isLocal = segments.every((one) => one !== '.' && one !== '..' && SEGMENT.test(one))
  return isLocal ? segments.map((one) => encodeURIComponent(one)).join('/') : undefined
}

/** The path of a srcset with a single candidate, or undefined for any other. */
const getSourcePath = (srcset: string): string | undefined => {
  const [path = '', descriptor, ...rest] = srcset.trim().split(/\s+/)
  if (srcset.includes(',') || rest.length > 0) return undefined
  if (descriptor !== undefined && !DENSITY.test(descriptor)) return undefined
  return getLocalPath(path)
}

const readAttributes = (rest: string, decode: (value: string) => string) => {
  const attrs = new Map<string, string>()
  for (const [, key, double, single, bare] of rest.matchAll(ATTRIBUTE)) {
    attrs.set(String(key).toLowerCase(), decode(double ?? single ?? bare ?? ''))
  }
  return attrs
}

const readTag = (match: RegExpExecArray, decode: (value: string) => string): Tag => {
  const [, slash, name, rest] = match
  return {
    name: String(name).toLowerCase(),
    isClosing: slash === '/',
    attrs: readAttributes(String(rest), decode),
  }
}

/** The tags of the HTML, or undefined where anything but blank space stands between them. */
const readTags = (html: string, decode: (value: string) => string): Tag[] | undefined => {
  const tags: Tag[] = []
  TAG.lastIndex = 0
  while (html.slice(TAG.lastIndex).trim() !== '') {
    const match = TAG.exec(html)
    if (!match) return undefined
    tags.push(readTag(match, decode))
  }
  return tags
}

const isOpening = (tag: Tag | undefined, name: string): tag is Tag =>
  tag?.name === name && !tag.isClosing

const isClosing = (tag: Tag | undefined, name: string): boolean =>
  tag?.name === name && tag.isClosing

/** The tags of a picture: either an image alone, or a picture of sources and one image. */
const getImageTags = (tags: readonly Tag[]) => {
  const [first, ...rest] = tags
  if (isOpening(first, 'img') && rest.length === 0) return { sources: [], image: first }
  const image = rest.at(-2)
  const sources = rest.slice(0, -2)
  const isPicture =
    isOpening(first, 'picture') &&
    isClosing(rest.at(-1), 'picture') &&
    sources.every((one) => isOpening(one, 'source'))
  return isPicture && isOpening(image, 'img') ? { sources, image } : undefined
}

/** The schemes a source is shown in: both without a media, none with a media of another kind. */
const getSourceSchemes = (source: Tag): readonly Scheme[] => {
  const media = source.attrs.get('media')
  if (media === undefined) return ['light', 'dark']
  const scheme = SCHEME_MEDIA[media.replace(/\s+/g, '').toLowerCase()]
  return scheme ? [scheme] : []
}

/** The path each scheme shows, from the first source shown in it that names a path. */
const getSchemePaths = (sources: readonly Tag[]): Partial<Record<Scheme, string>> => {
  const chosen: Partial<Record<Scheme, string>> = {}
  for (const source of sources) {
    const path = getSourcePath(source.attrs.get('srcset') ?? '')
    if (path === undefined) continue
    for (const scheme of getSourceSchemes(source)) chosen[scheme] ??= path
  }
  return chosen
}

const getSize = (value: string | undefined): string | undefined =>
  value !== undefined && SIZE.test(value) ? value : undefined

/** The picture the HTML is, or undefined where it is anything else. */
const parsePicture = (html: string, decode: (value: string) => string): Picture | undefined => {
  const tags = readTags(html, decode)
  const found = tags && getImageTags(tags)
  const src = getLocalPath(found?.image.attrs.get('src') ?? '')
  if (!found || src === undefined) return undefined
  const chosen = getSchemePaths(found.sources)
  const { attrs } = found.image
  return {
    light: chosen.light ?? src,
    dark: chosen.dark ?? src,
    alt: attrs.get('alt') ?? '',
    width: getSize(attrs.get('width')),
    height: getSize(attrs.get('height')),
  }
}

/** The block rule that reads a picture up to the first blank line. */
const createPictureRule =
  (decode: (value: string) => string) =>
  (state: StateBlock, startLine: number, endLine: number, silent: boolean): boolean => {
    // A line indented as code is code.
    if ((state.sCount[startLine] ?? 0) - state.blkIndent >= 4) return false
    const start = (state.bMarks[startLine] ?? 0) + (state.tShift[startLine] ?? 0)
    if (!START.test(state.src.slice(start, state.eMarks[startLine]))) return false
    let next = startLine + 1
    while (next < endLine && !state.isEmpty(next)) next++
    const picture = parsePicture(state.getLines(startLine, next, state.blkIndent, false), decode)
    if (!picture) return false
    if (silent) return true
    const token = state.push(PICTURE, 'img', 0)
    token.meta = picture
    token.map = [startLine, next]
    state.line = next
    return true
  }

/** Reads the HTML pictures of a text into tokens of the type PICTURE. */
export const pictureBlocks = (md: MarkdownIt): void => {
  md.block.ruler.before(
    'html_block',
    PICTURE,
    createPictureRule((value) => md.utils.unescapeAll(value)),
  )
}
