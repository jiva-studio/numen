import { createApp } from 'vue'
import { createOriginTransport } from '@numen/core-client'
import { reportFailure, runInBackground } from '@numen/ui'
import { createFrameRuntimeLoader, openExternalUrl } from '@numen/plugin-loader'
import { interceptExternalLinks } from './features/external-links'
import { refuseBrowserMenu } from './features/browser-menu'
import { createRoot } from './app/createRoot'
import './app/app.css'

refuseBrowserMenu()

const loadFrameRuntime = createFrameRuntimeLoader()

// The window has no address bar: an external address opens in the system browser.
interceptExternalLinks((href) => {
  runInBackground(openExternalUrl(href, loadFrameRuntime), reportFailure)
})

createApp(createRoot(createOriginTransport())).mount('#app')
