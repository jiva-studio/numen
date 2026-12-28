/**
 * The rows of the popover: a label, a value and, where the meaning is not obvious, a one-line hint.
 */
import { formatBytes } from '@numen/ui'
import type { KindCount, Stats } from '../types'
import { formatCount, formatRate, formatTime, NO_VALUE } from './format'
import { t } from './t'

export interface Row {
  readonly id: string
  readonly label: string
  readonly value: string
  readonly hint: string
  readonly isNested: boolean
}

const row = (
  id: string,
  label: string,
  value: string,
  extra: Partial<Pick<Row, 'hint' | 'isNested'>> = {},
): Row => ({ id, label, value, hint: extra.hint ?? '', isNested: extra.isNested ?? false })

function getKindRow(one: KindCount, locale?: string): Row[] {
  if (one.sources <= 0 && one.chunks <= 0) return []
  const value = t('row.kindCount', {
    chunkCount: one.chunks,
    chunks: formatCount(one.chunks, locale),
    fileCount: one.sources,
    files: formatCount(one.sources, locale),
  })
  return [row(`kind-${one.kind}`, t(`kind.${one.kind}`), value, { isNested: true })]
}

function getActivityRows(stats: Stats, locale?: string): Row[] {
  const rows: Row[] = []
  if (stats.waiting > 0) {
    const value =
      stats.speed === undefined
        ? NO_VALUE
        : t('row.speedValue', { rate: formatRate(stats.speed, locale) })
    rows.push(row('speed', t('row.speed'), value, { hint: t('row.speedHint') }))
  }
  const changed = stats.changedAt === undefined ? '' : formatTime(stats.changedAt, locale)
  rows.push(
    row('changed-at', t('row.changedAt'), changed || NO_VALUE, { hint: t('row.changedAtHint') }),
  )
  return rows
}

/** Every row of the popover, in the order they are shown. */
export function getRows(stats: Stats, locale?: string): Row[] {
  return [
    row('vectors', t('row.vectors'), formatCount(stats.vectors, locale), {
      hint: t('row.vectorsHint'),
    }),
    row('chunks', t('row.chunks'), formatCount(stats.chunks, locale), {
      hint: t('row.chunksHint'),
    }),
    row('waiting', t('row.waiting'), formatCount(stats.waiting, locale), {
      hint: t('row.waitingHint'),
    }),
    row('sources', t('row.sources'), formatCount(stats.sources, locale), {
      hint: t('row.sourcesHint'),
    }),
    ...stats.kinds.flatMap((one) => getKindRow(one, locale)),
    row('model', t('row.model'), stats.model),
    row(
      'dimensions',
      t('row.dimensions'),
      t('row.dimensionCount', {
        count: stats.dimensions,
        shown: formatCount(stats.dimensions, locale),
      }),
    ),
    ...getActivityRows(stats, locale),
    row('database', t('row.databaseSize'), formatBytes(stats.databaseBytes, locale)),
    row('vector-size', t('row.vectorSize'), formatBytes(stats.vectorBytes, locale), {
      hint: t('row.vectorSizeHint'),
    }),
  ]
}
