import { createKeepaliveTransport, createOriginTransport } from '@numen/core-client'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFrameRuntimeLoader, openExternalUrl } from '@numen/plugin-loader'
import { interceptExternalLinks } from './features/external-links'
import { refuseBrowserMenu } from './features/browser-menu'
import { createWindowApp } from './app/createWindowApp'

refuseBrowserMenu()

const loadFrameRuntime = createFrameRuntimeLoader()

// A note can contain any link, and this window has no address bar to show the
// current location. Links stay inside the served pages, and an external
// address opens in the system browser.
interceptExternalLinks((href) => {
  runInBackground(openExternalUrl(href, loadFrameRuntime), reportFailure)
})

createWindowApp(
  { transport: createOriginTransport(), keepalive: createKeepaliveTransport() },
  window,
).mount('#app')
