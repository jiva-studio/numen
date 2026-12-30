/** The answers and the events of the native plugin of a store. */
import type { PluginListenerHandle } from '@capacitor/core'
import { asFailure, asValue, type Result } from '@numen/result'
import type { StoreFailure } from './store'

/** The codes a plugin rejects with: `FailureReason` of PlayBillingMapping.java, `AppStoreFailure` of AppStoreMapping.swift. */
const STORE_FAILURES: readonly StoreFailure[] = [
  'noConnection',
  'billingUnavailable',
  'notOffered',
  'failed',
]

function readFailure(rejection: unknown): StoreFailure {
  const code = rejection instanceof Error && 'code' in rejection ? rejection.code : undefined
  return STORE_FAILURES.find((one) => one === code) ?? 'failed'
}

/** The answer as a result; a rejection is the reason of the store, `failed` for one that is not known. */
export function readAnswer<T>(answer: Promise<T>): Promise<Result<T, StoreFailure>> {
  return answer.then(asValue, (rejection: unknown) => asFailure(readFailure(rejection)))
}

/** Returns the stop of a listener that is being added. Does not reject when the plugin adds no listener. */
export function createStop(adding: Promise<PluginListenerHandle>): () => void {
  adding.catch(() => undefined)
  return () => {
    adding.then((handle) => handle.remove()).catch(() => undefined)
  }
}
