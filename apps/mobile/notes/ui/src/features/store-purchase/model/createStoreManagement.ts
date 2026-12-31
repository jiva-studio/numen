import { reportFailure, runInBackground } from '@numen/ui'
import type { StoreApi, StoreFailure } from '../api/store'

/**
 * Opens the pages of the store of the phone for the product `getProductId` gives, empty while it is not known. Calls
 * `onReturn` when the store tells that the person is back from the management.
 */
export function createStoreManagement(
  store: StoreApi,
  getProductId: () => string,
  onReturn: () => void,
) {
  const createError = ({ reason, message }: StoreFailure): Error => new Error(message ?? reason)

  async function openManagement(): Promise<void> {
    const opened = await store.openManagement(getProductId())
    if (!opened.ok) throw createError(opened.error)
    if (opened.value === 'returned') onReturn()
  }

  async function openPaymentMethod(): Promise<void> {
    const opened = await store.openPaymentMethod(getProductId())
    if (!opened.ok) throw createError(opened.error)
  }

  return {
    openManagement: (): void => runInBackground(openManagement(), reportFailure),
    openPaymentMethod: (): void => runInBackground(openPaymentMethod(), reportFailure),
  }
}
