/**
 * The licenses declared by the installed plugins and their activation state on this machine, as the
 * core holds them. A license key goes to the core once and is not kept here.
 */
import { shallowRef } from 'vue'
import type { Result } from '@numen/result'
import { createStreamReader } from '@/shared/api/stream'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createRemoteCalls } from '@/shared/model/remote/createRemoteCalls'
import type { LicenseApi } from '../api/licenses'
import type { LicenseFailure, LicenseInfo } from '../lib/types'
import { t } from '@/shared/lib/t'
import { describeFailure } from '../lib/describeFailure'

export function createLicenseStore(api: LicenseApi, notify: MessageWriter) {
  const licenses = shallowRef<readonly LicenseInfo[]>([])
  const remote = createRemoteCalls<LicenseFailure>(
    {
      get loadFailed() {
        return t('licenses.loadFailed')
      },
      describeFailure,
    },
    notify,
  )

  /** Reads the declared licenses again. A failed read keeps what the store held. */
  const load = async (): Promise<void> => {
    await remote.load(
      () => api.listLicenses(),
      (read) => {
        licenses.value = read
      },
    )
  }

  const replaceOne = (updated: LicenseInfo): void => {
    const existing = licenses.value
    const index = existing.findIndex((one) => one.id === updated.id)
    if (index === -1) {
      licenses.value = [...existing, updated]
      return
    }
    licenses.value = existing.map((one, at) => (at === index ? updated : one))
  }

  const run = (
    operation: () => Promise<Result<LicenseInfo, LicenseFailure>>,
  ): Promise<Result<LicenseInfo, string>> => remote.run(operation, { onValue: replaceOne })

  /** Follows the stream of license updates until `signal` is aborted, and takes it up again after it ends. */
  const watch = (signal: AbortSignal): Promise<void> =>
    createStreamReader({
      isOpen: () => !signal.aborted,
      setLost: (message) => {
        if (message !== '') notify(`${t('licenses.loadFailed')} ${message}`, 'error')
      },
    })(
      () => api.watchLicenses(signal),
      (updated) => {
        licenses.value = updated
      },
    )

  return {
    licenses,
    load,
    watch,
    activate: (licenseId: string, key: string) => run(() => api.activateLicense(licenseId, key)),
    deactivate: (licenseId: string) => run(() => api.deactivateLicense(licenseId)),
  }
}

export type LicenseStore = ReturnType<typeof createLicenseStore>
