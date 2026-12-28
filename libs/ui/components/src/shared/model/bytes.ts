import { t } from './t'
import { getLanguage } from './translator'

const BYTE_UNITS = ['bytes', 'kilobytes', 'megabytes', 'gigabytes', 'terabytes'] as const
const BYTES_PER_UNIT = 1024

function getUnit(bytes: number): number {
  let size = Math.max(0, bytes)
  let unit = 0
  while (Number(size.toFixed(1)) >= BYTES_PER_UNIT && unit < BYTE_UNITS.length - 1) {
    size /= BYTES_PER_UNIT
    unit += 1
  }
  return unit
}

function formatFigure(bytes: number, unit: number): string {
  return new Intl.NumberFormat(getLanguage(), {
    maximumFractionDigits: unit === 0 ? 0 : 1,
  }).format(Math.max(0, bytes) / BYTES_PER_UNIT ** unit)
}

function formatInUnit(size: string, unit: number): string {
  return t(`size.${BYTE_UNITS[unit] ?? 'bytes'}`, { size })
}

/** A size in bytes in the largest unit that keeps the figure at one or more, with up to one decimal. */
export function formatBytes(bytes: number): string {
  const unit = getUnit(bytes)
  return formatInUnit(formatFigure(bytes, unit), unit)
}

/** A part of a size, such as "12 of 41 MB": both figures in the unit of the whole, with up to one decimal. */
export function formatBytesOf(done: number, total: number): string {
  const unit = getUnit(total)
  const figures = { done: formatFigure(done, unit), total: formatFigure(total, unit) }
  return formatInUnit(t('size.part', figures), unit)
}
