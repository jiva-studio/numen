import { createApp } from 'vue'
import { setMessageLanguage } from '@numen/result'
import { applyLanguageChoice, getLanguage } from '@numen/ui'
import { recordUncaughtErrors } from '@numen/workbench'
import { createLogs, type Transport } from '@/shared/api/clients'
import { createRoot } from './createRoot'

/** The application of the window; it records the errors nothing handles in the application log. */
export function createWindowApp(transport: Transport, target: Window) {
  applyLanguageChoice('system')
  setMessageLanguage({ getLanguage })
  const app = createApp(createRoot(transport))
  const logClient = createLogs(transport)
  recordUncaughtErrors(app, target, (record) => logClient.writeLog(record))
  return app
}
