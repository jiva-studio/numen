/** The visibility of the page, which jsdom does not change by itself. */

export function setVisibility(state: DocumentVisibilityState): void {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

/** Hides the app and shows it again. */
export function returnToApp(): void {
  setVisibility('hidden')
  setVisibility('visible')
}
