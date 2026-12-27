/**
 * Pagination, table of contents, and document lookup calculations.
 */
import type { Book, BookWords, ContentsEntry, SpineDocument } from '../types'

export function getPageNumber(pageBytes: number, pages: number, offset: number): number {
  // Stryker disable next-line EqualityOperator: Math.min with pages=0 clamps to 0 either way.
  if (pages < 0 || pageBytes <= 0) return 0
  return Math.min(Math.max(Math.floor(offset / pageBytes), 1), pages)
}

export function getDocumentAtOffset(
  documents: readonly SpineDocument[],
  offset: number,
): SpineDocument | undefined {
  let found: SpineDocument | undefined = { path: '', span: { start: 0, end: 0 } }
  for (const one of documents) {
    if (one.span.start >= offset) break
    found = one
  }
  return found
}

function getDocumentTitle(document: SpineDocument): string {
  const last = document.path.split('/').pop() ?? document.path
  const dot = last.lastIndexOf('.')
  return dot > 0 ? last.slice(0, dot) : last
}

export function getContents(book: Book, words: BookWords): readonly ContentsEntry[] {
  if (book.parts.length !== 0) {
    return book.parts.map((one) => ({
      title: one.title,
      at: 0,
      level: 0,
    }))
  }
  if (book.printedPages.length !== 0) {
    return book.printedPages.map((one) => ({
      title: `${words.page} ${one.label}`,
      at: one.offset,
      level: 0,
    }))
  }
  return book.documents.map((one) => ({
    title: getDocumentTitle(one),
    at: 0,
    level: 0,
  }))
}
