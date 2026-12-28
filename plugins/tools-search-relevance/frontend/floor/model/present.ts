/**
 * Pure projections of a floor state into the words and numbers the panel draws.
 */
import { getLanguage } from '@numen/ui'
import { t } from '../../lib/t'
import { SLIDER_MAX, SLIDER_MIN } from '../lib/slider'
import { FLOOR_SOURCE } from './codes'
import type { FloorSource } from '../api/relevance'
import type { FloorCalibration, FloorState } from './types'
import { formatCalibrationSummary } from './calibrationSummary'

export function formatFloor(value: number): string {
  return new Intl.NumberFormat(getLanguage(), { minimumFractionDigits: 2 }).format(
    Number(value.toFixed(2)),
  )
}

export function getSourceLabel(source: FloorSource): string {
  switch (source) {
    case FLOOR_SOURCE.CALIBRATED:
      return t('source.calibrated')
    case FLOOR_SOURCE.MODEL:
      return t('source.model')
    case FLOOR_SOURCE.MANUAL:
      return t('source.manual')
    default:
      return t('source.default')
  }
}

export function formatNoise(calibration: FloorCalibration): string {
  return t('noise.value', {
    median: formatFloor(calibration.median),
    spread: formatFloor(calibration.spread),
  })
}

/** The line under the noise histogram: what was measured, or why nothing was. */
export function getCalibrationNote(state: FloorState, isTooFew: boolean): string {
  if (state.calibration !== undefined) return formatCalibrationSummary(state.calibration)
  return isTooFew ? t('noise.tooFew') : t('noise.pending')
}

export interface HistogramBar {
  heightPercent: number
  isAbove: boolean
}

/** The bins of a histogram that spans similarities from zero to one. */
export function getHistogramBars(histogram: readonly number[], floor: number): HistogramBar[] {
  const tallest = Math.max(1, ...histogram)
  return histogram.map((count, index) => ({
    heightPercent: (count / tallest) * 100,
    isAbove: (index + 1) / histogram.length > floor,
  }))
}

/** The position of a similarity along a track from zero to one, as a percentage. */
export function getMarkerPercent(value: number): number {
  return Math.min(100, Math.max(0, value * 100))
}

/** The text alternative of the histogram. */
export function describeHistogram(calibration: FloorCalibration, floor: number): string {
  return t('histogram.description', {
    median: formatFloor(calibration.median),
    spread: formatFloor(calibration.spread),
    floor: formatFloor(floor),
  })
}

/** The value the slider starts at when the user switches to the manual mode. */
export function getInitialManual(state: FloorState): number {
  const start = state.manualFloor > 0 ? state.manualFloor : state.floor
  return Math.min(SLIDER_MAX, Math.max(SLIDER_MIN, start))
}

/** The sentence under the query check. */
export function describeProbe(bestSimilarity: number, doesPass: boolean): string {
  if (bestSimilarity === 0) return t('probe.empty')
  return t(doesPass ? 'probe.above' : 'probe.below', { similarity: formatFloor(bestSimilarity) })
}
