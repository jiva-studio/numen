import type { Ref } from 'vue'
import type { Result } from '@numen/result'
import type { LicenseInfo } from '@/entities/license'

/**
 * The licenses declared by the installed plugins, and their activation state on this machine.
 */
export interface InstallationLicenses {
  readonly list: Readonly<Ref<readonly LicenseInfo[]>>
  load(): Promise<void>
  watch(signal: AbortSignal): Promise<void>
  activate(licenseId: string, key: string): Promise<Result<LicenseInfo, string>>
  deactivate(licenseId: string): Promise<Result<LicenseInfo, string>>
}
