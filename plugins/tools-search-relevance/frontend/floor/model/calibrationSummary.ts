import { t } from '../../lib/t'
import type { FloorCalibration } from './types'

function formatDate(seconds: number): string {
  return new Date(Number(seconds) * 1000).toISOString().slice(0, 10)
}

export function formatCalibrationSummary(calibration: FloorCalibration): string {
  return t('noise.summary', {
    titles: calibration.queryCount,
    passages: calibration.chunkCount,
    date: formatDate(calibration.calibratedAt),
  })
}
