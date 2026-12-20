/** What a book tab displays: turning its spreads, and what the book divides into. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  back: 'Previous page',
  next: 'Next page',
  page: 'Page',
  pages: 'Pages',
  zoomIn: 'Zoom in',
  zoomOut: 'Zoom out',
  /** Where in the book the current page is. */
  of: (page: number, pages: number) => `${page} of ${pages}`,
  /** How much of the chapter in front is still to come. */
  left: (pages: number) => `${pages} ${pages === 1 ? 'page' : 'pages'} left in chapter`,
  /** The book is being read, and its contents are not known yet. */
  loading: 'Loading…',
  contents: 'Contents',
  find: 'Find in contents',
  nothing: 'No table of contents.',
  /** What showing and hiding the list of what the book divides into is called. */
  showContents: 'Show contents',
  hideContents: 'Hide contents',
}
