import { getMonotonicNow } from '@numen/ui'

const PHASES = ['open-audio', 'first-frame', 'first-text', 'longest-gap'] as const

type Phase = (typeof PHASES)[number]

interface Interval {
  readonly start: number
  readonly end: number
}

/**
 * Measures one hold of dictation: from the hold to the open microphone, from the open microphone to the first frame of
 * recognition, from the hold to the first words in the field, and the longest wait between two changes of the text.
 * The measures carry no text.
 */
export function createDictationMeasurements() {
  for (const phase of PHASES) performance.clearMeasures(getMeasureName(phase))
  const holdAt = getMonotonicNow()
  let openAt: number | undefined
  let hasFrame = false
  let lastChangeAt: number | undefined
  let longestGap: Interval | undefined

  return {
    openAudio(): void {
      openAt = getMonotonicNow()
      recordMeasure('open-audio', { start: holdAt, end: openAt })
    },
    receiveFrame(): void {
      if (hasFrame || openAt === undefined) return
      hasFrame = true
      recordMeasure('first-frame', { start: openAt, end: getMonotonicNow() })
    },
    changeText(): void {
      const time = getMonotonicNow()
      if (lastChangeAt === undefined) recordMeasure('first-text', { start: holdAt, end: time })
      else if (!longestGap || time - lastChangeAt > longestGap.end - longestGap.start) {
        longestGap = { start: lastChangeAt, end: time }
      }
      lastChangeAt = time
    },
    publish(): void {
      performance.clearMeasures(getMeasureName('longest-gap'))
      if (longestGap) recordMeasure('longest-gap', longestGap)
    },
  }
}

function getMeasureName(phase: Phase): string {
  return `numen.dictation.${phase}`
}

function recordMeasure(phase: Phase, interval: Interval): void {
  performance.measure(getMeasureName(phase), interval)
}
