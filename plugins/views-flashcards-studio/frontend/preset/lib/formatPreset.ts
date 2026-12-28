/** The texts of the preset tab that depend on the goal, on a figure or on an error. */
import { formatPercent } from '@numen/ui'
import { t } from '../../lib/t'
import type { Goal } from '../../lib/presets'
import type { StopReason } from '../../lib/stop'
import { getErrorWords } from '../../lib/wire/errors'
import { formatStopReasonMessage } from '../../lib/wire/stop'
import type { ErrorCode } from '../../types'
import type { GoalIdleReason } from './curve'
import {
  getBuyFacts,
  getLearningFacts,
  getMaterialFacts,
  type BuyInput,
  type MaterialCounts,
} from './facts'
import {
  count,
  formatBuyFact,
  formatLearningFact,
  formatMaterialFact,
  sayAsSentence,
} from './formatFacts'

/** Axis titles of the curve, one per axis. */
export const getAxisYName = (goal: Goal): string =>
  goal === 'minutes' ? t('preset.cardsInSession') : t('preset.goals.minutes')

export const getAxisXName = (goal: Goal): string =>
  goal === 'date' ? t('preset.daysFromToday') : t(`preset.goals.${goal}`)

/** One height of the backlog, and one day along it. */
export const formatBacklogCards = (value: number): string =>
  t('preset.cards', { count: Math.round(value) })

export const formatBacklogDays = (days: number): string =>
  t('preset.daysShort', { count: count(days) })

/**
 * Lines of the bubble above the knob: the current value, and below it what that
 * value buys. Each line is short enough to read at a glance.
 *
 * A goal of a date has no overdue line: every card is scheduled by that day, so
 * the day the backlog clears carries no information. No overdue line appears when
 * nothing is overdue.
 */
export const formatBuys = (goal: Goal, input: BuyInput): readonly string[] =>
  getBuyFacts(goal, input).map(formatBuyFact)

/** Formats one vertical-axis value of the curve in the unit of the goal. */
export const formatGoalCost = (goal: Goal, value: number): string =>
  goal === 'minutes'
    ? t('preset.cards', { count: Math.round(value) })
    : t('preset.minutesShort', { count: count(value) })

/** Formats one horizontal-axis value of the curve in the units of the goal's grid. */
export const formatGoalValue = (goal: Goal, value: number): string => {
  if (goal === 'retention') return formatPercent(value)
  if (goal === 'date') return t('preset.daysShort', { count: count(value) })
  return t('preset.minutesShort', { count: count(value) })
}

/**
 * Lines describing what the control acts on: the decks that point at the preset
 * and the material they hold in total.
 */
export const formatMaterial = (counts: MaterialCounts) =>
  getMaterialFacts(counts).map(formatMaterialFact)

/**
 * Lines stating when the material is learned and how much is learned now, taken
 * from the run the curve is drawn from. When no day exists on which the whole
 * material is learned, no day is stated and the line gives the count learned
 * today. A pace whose days run out with a card still unlearned states that the
 * learned day is not reached.
 */
export const formatLearnedCounts = (learns: number | undefined, learned: number, cards: number) =>
  getLearningFacts(learns, learned, cards).map(formatLearningFact)

/** A share in hundredths, read out beside the track it is moved along. */
export const formatHundredths = (value: number): string => `${count(value)}%`

/**
 * The suggested mark, named for what it is under each goal. Under minutes it
 * is where the clock stops being the limit.
 */
export const getMarkName = (goal: Goal): string => {
  if (goal === 'retention') return t('preset.bestRetention')
  if (goal === 'date') return t('preset.earliestDate')
  return t('preset.enoughTime')
}

export const formatKnobValue = (goal: Goal, value: number, day: string): string => {
  if (goal === 'retention') return t('preset.remembered', { share: formatPercent(value) })
  if (goal === 'date') return t('preset.daysTo', { count: Math.round(value), day })
  return t('preset.minutesADay', { count: Math.round(value) })
}

/** Why the preset schedules nothing on the day it was read in. */
export const formatStopReason = (why: StopReason): string => {
  const reason = formatStopReasonMessage(why)
  return reason ? t('preset.stopped', { reason }) : ''
}

/** What a read failed for. */
export const formatReadError = (error: ErrorCode): string => sayAsSentence(getErrorWords(error))

export const formatWriteError = (error: ErrorCode): string =>
  t('preset.notSaved', { problem: sayAsSentence(getErrorWords(error)) })

/** Formats the explanation shown in place of the curve when the goal has nothing to work on. */
export function getEmptyGoalExplanation(reason: GoalIdleReason, decks: number): string {
  if (reason === 'noCards') return t('preset.noCards', { count: Math.round(decks) })
  if (reason === 'unpointed') return t('preset.unpointed')
  return reason === 'beginsNothing' ? t('preset.beginsNothing') : ''
}
