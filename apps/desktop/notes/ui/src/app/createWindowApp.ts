import { createApp } from 'vue'
import { setMessageLanguage } from '@numen/result'
import { applyLanguageChoice, getLanguage } from '@numen/ui'
import { recordUncaughtErrors } from '@numen/workbench'
import { createWorkspaceClients, type WindowTransports } from '@/shared/api/clients'
import { createMessageRecorder } from '@/shared/api/messageRecorder'
import { createRoot } from './createRoot'

/** The application of the window; it records the errors nothing handles in the application log. */
export function createWindowApp(transports: WindowTransports, target: Window) {
  applyLanguageChoice('system')
  setMessageLanguage({ getLanguage })
  const app = createApp(createRoot(transports))
  const logClient = createWorkspaceClients(transports).logClient
  recordUncaughtErrors(app, target, createMessageRecorder(logClient))
  return app
}
