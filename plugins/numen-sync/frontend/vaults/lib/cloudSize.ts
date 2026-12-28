import { t } from '../../lib/t'

const BYTES_IN_KB = 2 ** 10
const BYTES_IN_MB = 2 ** 20
const BYTES_IN_GB = 2 ** 30

const trim = (value: number): number => Number(value.toFixed(1))

/** The size a vault takes in the cloud, such as "0 MB", "512 KB", "3.5 MB" or "1.2 GB". */
export function formatCloudSize(bytes: number): string {
  if (bytes >= BYTES_IN_GB) return t('size.gigabytes', { size: trim(bytes / BYTES_IN_GB) })
  if (bytes >= BYTES_IN_MB) return t('size.megabytes', { size: trim(bytes / BYTES_IN_MB) })
  if (bytes > 0) return t('size.kilobytes', { size: Math.ceil(bytes / BYTES_IN_KB) })
  return t('size.megabytes', { size: 0 })
}
