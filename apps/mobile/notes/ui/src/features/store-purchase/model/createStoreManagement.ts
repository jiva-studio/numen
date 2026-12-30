import { reportFailure, runInBackground } from '@numen/ui'
import type { StoreApi } from '../api/store'

/** Opens the pages of the store of the phone for the product `getProductId` gives, empty while it is not known. */
export function createStoreManagement(store: StoreApi, getProductId: () => string) {
  async function openPage(open: (productId: string) => ReturnType<StoreApi['openManagement']>) {
    const opened = await open(getProductId())
    if (!opened.ok) throw new Error(opened.error)
  }

  return {
    openManagement: (): void =>
      runInBackground(
        openPage((productId) => store.openManagement(productId)),
        reportFailure,
      ),
    openPaymentMethod: (): void =>
      runInBackground(
        openPage((productId) => store.openPaymentMethod(productId)),
        reportFailure,
      ),
  }
}
