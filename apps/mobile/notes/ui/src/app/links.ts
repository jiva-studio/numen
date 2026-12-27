import { win } from '@numen/ui'

/**
 * Opens a page of the web in the browser of the phone. The app does not list any host it may navigate to
 * (`server.allowNavigation`), so Capacitor hands every such address to the system browser and the app stays.
 */
export function openLink(url: string): void {
  win.location.assign(url)
}
