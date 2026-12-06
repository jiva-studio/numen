import { win } from '@numen/ui'

/**
 * The menu the webview opens on a right-click: Reload, Back, Forward and
 * Inspect Element belong to a website, and the window is an application.
 */

/**
 * Refuses the webview's menu everywhere until the returned function is called.
 * The click is read before anything on the page sees it, so a view that stops the event cannot let the menu through.
 * The menus the application draws still receive the event.
 */
export const refuseBrowserMenu = (root: Document = win.document): (() => void) => {
  const onContextMenu = (event: MouseEvent) => event.preventDefault()
  root.addEventListener('contextmenu', onContextMenu, true)
  return () => root.removeEventListener('contextmenu', onContextMenu, true)
}
