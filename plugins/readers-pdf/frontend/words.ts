/**
 * Strings of the PDF document reader: page turning, zoom, and loading state.
 */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  back: 'Previous page',
  next: 'Next page',
  page: 'Page',
  pages: 'Pages',
  zoomIn: 'Zoom in',
  zoomOut: 'Zoom out',
  /** The document is being read, and how many pages it has is not known yet. */
  loading: 'Loading…',
  unavailable: 'PDF reader unavailable or no pages',
}
