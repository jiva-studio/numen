import { createApp } from 'vue'
import { createLogClient } from '@numen/core-client'
import { recordUncaughtErrors } from '@numen/workbench'
import { createWorkspaceClients, type WindowTransports } from '@/shared/api/clients'
import { createMessageRecorder } from '@/shared/api/messageRecorder'
import { createRoot } from './createRoot'

/** The application of the window; it records the errors nothing handles in the application log. */
export function createWindowApp(transports: WindowTransports, target: Window) {
  const app = createApp(createRoot(transports))
  const logClient = createLogClient(createWorkspaceClients(transports).logService)
  recordUncaughtErrors(app, target, createMessageRecorder(logClient))
  return app
}
