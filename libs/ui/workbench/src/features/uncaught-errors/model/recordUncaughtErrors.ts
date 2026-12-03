import type { App, ComponentPublicInstance } from 'vue'
import { createErrorRecord, type ErrorPlace, type ErrorRecord } from '../lib/errorRecord'

/** Writes an uncaught error of the window to the application log. */
type ErrorRecorder = (record: ErrorRecord) => unknown

const getComponentName = (instance: ComponentPublicInstance | null): string =>
  instance?.$options.name ?? instance?.$options.__name ?? ''

/**
 * Records in the application log every error the window does not handle: one a component raises,
 * one an event listener throws, and a rejection no one awaits. The console still shows each one.
 * A recorder that fails is shown on the console only, so its failure is not recorded in turn.
 */
export function recordUncaughtErrors(app: App, target: Window, record: ErrorRecorder): void {
  const write = (error: unknown, place?: ErrorPlace): void => {
    try {
      Promise.resolve(record(createErrorRecord(error, place))).catch(console.error)
    } catch (failure) {
      console.error(failure)
    }
  }
  app.config.errorHandler = (error, instance, info) => {
    console.error(error)
    write(error, { info, component: getComponentName(instance) })
  }
  target.addEventListener('error', (event) => {
    write(event.error ?? event.message)
  })
  target.addEventListener('unhandledrejection', (event) => {
    write(event.reason)
  })
}
