import { formatFingerprint, getBytesQuery, ReportedError } from '@numen/plugin-sdk'
import type { Api, ApiError } from '@numen/plugin-sdk'
import type { Documents, PageHighlight, Rect, TextRange } from '../types'
import type {
  DocumentPlace,
  DocumentRect,
  DocumentRun,
  FileStat,
  GetDocumentRequest,
  GetDocumentResponse,
  GetHighlightsRequest,
  GetHighlightsResponse,
  Page,
  Range,
} from './types'
import { getErrorText } from '../lib/t'

/** Where the plugin's backend answers the window: the core forwards /plugin/<id>/ to it. */
const PLUGIN_ROUTE = '/plugin/md.numen.readers.pdf'

/** The code of a method that refused the request in the state of the file or the vault; its message is a sentence for the person. */
const FAILED_PRECONDITION = 'failed_precondition'

const createFailure = (error: ApiError): Error => {
  const message = getErrorText(error)
  return error.code === FAILED_PRECONDITION ? new ReportedError(message) : new Error(message)
}

const callOrThrow = async <Req, Res>(api: Api, method: string, request: Req): Promise<Res> => {
  const result = await api.call<Req, Res>(method, request)
  if (!result.ok) throw createFailure(result.error)
  return result.value
}

const toRect = (rect: DocumentRect): Rect => ({
  minX: rect.minX,
  minY: rect.minY,
  maxX: rect.maxX,
  maxY: rect.maxY,
})

const toHighlightedPage = (place: DocumentPlace): PageHighlight => ({
  page: place.page,
  rects: place.rects.map(toRect),
})

const toHighlightedPages = (run: DocumentRun): PageHighlight[] => run.places.map(toHighlightedPage)

const toPageSize = (page: Page) => ({ width: page.width, height: page.height })

const toRange = (span: TextRange): Range => ({ start: span.start, end: span.end })

const toFingerprint = (stat: FileStat | undefined) =>
  formatFingerprint(
    stat && { path: stat.path, size: BigInt(stat.size), mtime: BigInt(stat.mtime) },
  ) ?? ''

export const createDocuments = (api: Api): Documents => ({
  getDocumentLayout: async (path) => {
    const response = await callOrThrow<GetDocumentRequest, GetDocumentResponse>(
      api,
      'GetDocument',
      { path },
    )
    return {
      pages: response.pages.map(toPageSize),
      stat: toFingerprint(response.stat),
    }
  },
  getPageUrl: (...[path, pageNumber, width, stat = '']: [string, number, number, string?]) =>
    `${PLUGIN_ROUTE}/pages/${pageNumber}?path=${encodeURIComponent(path)}&wide=${width}${stat === '' ? '' : `&${getBytesQuery(stat)}`}`,
  getHighlights: async (path, spans) => {
    const response = await callOrThrow<GetHighlightsRequest, GetHighlightsResponse>(
      api,
      'GetHighlights',
      { path, ranges: spans.map(toRange) },
    )
    return spans.map((_, index) => {
      const run = response.runs[index]
      return run ? toHighlightedPages(run) : []
    })
  },
})
