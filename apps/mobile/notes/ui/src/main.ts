/**
 * The phone's application.
 *
 * A link leading out of it is the platform's: the WebView hands an address off
 * the page's own host to whatever opens one on the phone, and loads none of it
 * itself. Holding the window in the page, as the desktop windows do, would take
 * that away and put nothing in its place; `server.allowNavigation` widens it.
 */
import { createApp } from 'vue'
import { setMessageLanguage } from '@numen/result'
import { applyLanguageChoice, getLanguage, reportFailure } from '@numen/ui'
import '@numen/ui/styles.css'
import '@numen/mobile-ui/styles.css'
import './app/app.css'
import App from './app/App.vue'
import { setFailureLog } from './shared/api/errors'

// WebKit on iOS gives a pressed element :active only on a page that listens for touches.
document.addEventListener('touchstart', () => undefined, { passive: true })

applyLanguageChoice('system')
setMessageLanguage({ getLanguage })
setFailureLog((text) => reportFailure(new Error(text)))

createApp(App).mount('#app')
