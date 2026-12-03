import type { App, ComponentPublicInstance } from 'vue'
import { createErrorRecord, type ErrorPlace, type ErrorRecord } from '../lib/errorRecord'

/** Writes an uncaught error of the window to the application log. */
type ErrorRecorder = (record: ErrorRecord) => unknown

const getComponentName = (instance: ComponentPublicInstance | null): string =>
  instance?.$options.name ?? instance?.$options.__name ?? ''

/**
 * Records in the application log every error the window does not handle: one a component raises,
 * one an event listener throws, and a rejection no one awaits. An error of a component is reported
 * to `target` as uncaught, so the console shows it as before. A record that fails is dropped,
 * as the log is where it would be reported.
 */
export function recordUncaughtErrors(app: App, target: Window, record: ErrorRecorder): void {
  const write = (error: unknown, place?: ErrorPlace): void => {
    Promise.resolve()
      .then(() => record(createErrorRecord(error, place)))
      .catch(() => undefined)
  }
  const places = new Map<unknown, ErrorPlace>()
  app.config.errorHandler = (error, instance, info) => {
    places.set(error, { info, component: getComponentName(instance) })
    target.reportError(error)
  }
  target.addEventListener('error', (event) => {
    const error: unknown = event.error ?? event.message
    const place = places.get(error)
    places.delete(error)
    write(error, place)
  })
  target.addEventListener('unhandledrejection', (event) => {
    write(event.reason)
  })
}
