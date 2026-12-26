/** How long the parts of a turn take, as the performance measures of the page. */
import type { Clock } from '@numen/ui'
import type { LiveTurn } from '../lib/chat'

export function createFirstTextMeasurement(
  clock: Pick<Clock, 'now'>,
  startedAt: number,
  readyAt: number,
) {
  let hasText = false
  return (turn: LiveTurn): void => {
    if (hasText || turn.text.trim() === '') return
    hasText = true
    const firstTextAt = clock.now()
    recordTiming('first-text', startedAt, firstTextAt)
    recordTiming('response-first-text', readyAt, firstTextAt)
  }
}

export function recordTiming(phase: string, start: number, end: number): void {
  const name = `numen.agent.${phase}`
  performance.clearMeasures(name)
  performance.measure(name, { start, end })
}
