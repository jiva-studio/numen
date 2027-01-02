import { createKeepaliveTransport, createOriginTransport } from '@numen/core-client'
import { reportFailure, runInBackground } from '@numen/ui'
import { interceptExternalLinks, refuseBrowserMenu } from '@numen/workbench'
import { createFrameRuntimeLoader, openExternalUrl, watchFileDrops } from '@numen/plugin-host'
import { createWindowApp } from './app/createWindowApp'

refuseBrowserMenu()

const loadFrameRuntime = createFrameRuntimeLoader()
runInBackground(watchFileDrops(loadFrameRuntime), reportFailure)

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
