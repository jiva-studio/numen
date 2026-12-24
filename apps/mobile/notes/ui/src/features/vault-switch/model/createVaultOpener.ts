import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { Vault, VaultApi } from '@/entities/vault'
import type { createFailureReporter } from '@/shared/lib/actionFailure'

interface VaultOpenerDeps {
  readonly api: VaultApi
  readonly isBusy: Ref<boolean>
  readonly onOpen: (vault: Vault) => void
  readonly reportFailed: ReturnType<typeof createFailureReporter>
}

/** The titles of a failure: the vault was not made on the phone, or was made and not opened. */
interface FailureTitles {
  readonly notMade: string
  readonly notOpened: string
}

/** Opens the vault whose id `make` gives, one at a time, and hands the vault the core shows then to `onOpen`. */
export function createVaultOpener({ api, isBusy, onOpen, reportFailed }: VaultOpenerDeps) {
  return async (
    make: () => Promise<Result<string, string>>,
    titles: FailureTitles,
  ): Promise<void> => {
    if (isBusy.value) return
    isBusy.value = true
    try {
      const made = await make()
      if (!made.ok) {
        reportFailed(titles.notMade, made.error)
        return
      }
      const opened = await api.openVault(made.value)
      const shown = opened.ok ? await api.getOpenVault() : opened
      if (shown.ok) onOpen(shown.value)
      else reportFailed(titles.notOpened, shown.error)
    } finally {
      isBusy.value = false
    }
  }
}
