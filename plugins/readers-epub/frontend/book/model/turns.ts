/**
 * Reading position in a book, and the result of turning a page.
 *
 * A spread is shown by translating the columns to it, so this reads the columns
 * and the marks measured from them and changes nothing else.
 */
import { computed, ref } from 'vue'
import type { ComputedRef, Ref, ShallowRef } from 'vue'

import {
  findSpreadAt,
  getSpreadStart,
  findFirstMark,
  getLeftInDocument,
  createPages,
  type Flow,
  type Mark,
} from '../lib/spread'
import { browserClock, type Clock, type PageNavigationAction } from '@numen/ui'
import { goToPage } from '../lib/pageStep'
import type { SettledBookProps } from '../lib/props'
import type { LeavingSpread } from './leaving'
import { getEasedProgress } from './easing'

function flushLayout(element: HTMLElement): number {
  return element.offsetWidth
}

function getTurnDuration(text: HTMLElement): number {
  const motion = getComputedStyle(text).getPropertyValue('--numen-motion').trim()
  const value = Number.parseFloat(motion)
  if (!Number.isFinite(value)) return 0
  return motion.endsWith('ms') ? value : value * 1000
}

interface RunningTurn {
  frame: number
  to: string
  cancel: (handle: number) => void
}

/** The start of a turn, shared by the turns that are drawn as one. */
interface TurnStart {
  began?: number
}

interface TurnMotion {
  readonly duration: number
  readonly clock: Clock
  readonly start?: TurnStart
  readonly onEnd?: () => void
}

const runningTurns = new WeakMap<HTMLElement, RunningTurn>()

/** The `translate` in pixels a running turn of `text` goes to, or the one `text` has without a turn. */
export function getTurnTarget(text: HTMLElement): number {
  const target = Number.parseFloat(runningTurns.get(text)?.to ?? text.style.translate)
  return Number.isFinite(target) ? target : 0
}

function stopTurn(text: HTMLElement): void {
  const running = runningTurns.get(text)
  if (running) running.cancel(running.frame)
  runningTurns.delete(text)
}

function translatePaper(
  text: HTMLElement,
  to: string,
  { duration, clock, start = {}, onEnd }: TurnMotion,
): void {
  if (runningTurns.get(text)?.to === to) return
  stopTurn(text)
  const from = Number.parseFloat(text.style.translate)
  const target = Number.parseFloat(to)
  if (duration <= 0 || !Number.isFinite(from) || from === target) {
    text.style.translate = to
    flushLayout(text)
    onEnd?.()
    return
  }
  const running: RunningTurn = { frame: 0, to, cancel: clock.cancel }
  runningTurns.set(text, running)
  const draw = (now: number): void => {
    start.began ??= Math.max(now, clock.now())
    const time = Math.min(Math.max((now - start.began) / duration, 0), 1)
    if (time >= 1) {
      text.style.translate = to
      runningTurns.delete(text)
      onEnd?.()
      return
    }
    text.style.translate = `${from + (target - from) * getEasedProgress(time)}px 0`
    running.frame = clock.schedule(draw)
  }
  running.frame = clock.schedule(draw)
}

const getStep = (flow: Flow, way: 'next' | 'back'): number =>
  way === 'next' ? flow.width : -flow.width

interface Entrance {
  readonly text: HTMLElement
  readonly rest: number
  readonly step: number
  readonly leaving: LeavingSpread | undefined
  readonly getDuration: (text: HTMLElement) => number
  readonly clock: Clock
}

function startEntrance({ text, rest, step, leaving, getDuration, clock }: Entrance): void {
  const from = leaving ? Number.parseFloat(leaving.copy.style.translate) || 0 : 0
  const remaining = leaving ? from - leaving.target : 0
  const start: TurnStart = {}
  stopTurn(text)
  text.style.translate = `${rest + step + remaining}px 0`
  translatePaper(text, `${rest}px 0`, { duration: getDuration(text), clock, start })
  if (!leaving) return
  leaving.copy.style.translate = `${from}px 0`
  translatePaper(leaving.copy, `${leaving.target - step}px 0`, {
    duration: getDuration(leaving.copy),
    clock,
    start,
    onEnd: leaving.remove,
  })
}

export interface BookTurnsOptions {
  readonly paper: Readonly<ShallowRef<HTMLElement | null>>
  readonly props: SettledBookProps
  readonly flow: Readonly<Ref<Flow>>
  readonly spreadCount: ComputedRef<number>
  readonly marks: Readonly<ShallowRef<readonly Mark[]>>
  readonly onMove: (pos: number) => void
  readonly getDuration?: (text: HTMLElement) => number
  readonly clock?: Clock
}

const clampSpread = (spread: number, count: number): number =>
  Math.min(Math.max(spread, 0), Math.max(count - 1, 0))

const isOffsetInSpread = (options: BookTurnsOptions, spread: number, pos: number): boolean =>
  pos >= options.props.span.start &&
  pos < options.props.span.end &&
  findSpreadAt(options.marks.value, options.flow.value, pos) === spread

/** `onMove` is called when the current offset changes. */
export function useBookTurns(options: BookTurnsOptions) {
  const activeSpread = ref(0)
  const getDuration = options.getDuration ?? getTurnDuration
  const clock = options.clock ?? browserClock

  const front = computed(() =>
    createPages({
      book: options.props.book,
      document: options.props.span,
      flow: options.flow.value,
      spread: activeSpread.value,
      marks: options.marks.value,
    }),
  )

  const leftInChapter = computed(() =>
    getLeftInDocument(options.flow.value, activeSpread.value, options.marks.value),
  )

  const stand = (spread: number, how: 'smooth' | 'auto') => {
    activeSpread.value = clampSpread(spread, options.spreadCount.value)
    if (!options.paper.value) return
    const to = `${-getSpreadStart(options.flow.value, activeSpread.value)}px 0`
    const duration = how === 'smooth' ? getDuration(options.paper.value) : 0
    translatePaper(options.paper.value, to, { duration, clock })
  }

  const enterSpread = (
    spread: number,
    way: 'next' | 'back',
    leaving: LeavingSpread | undefined,
  ) => {
    const text = options.paper.value
    activeSpread.value = clampSpread(spread, options.spreadCount.value)
    if (!text) {
      leaving?.remove()
      return
    }
    const rest = -getSpreadStart(options.flow.value, activeSpread.value)
    const step = getStep(options.flow.value, way)
    startEntrance({ text, rest, step, leaving, getDuration, clock })
  }

  const announce = () => {
    const now = findFirstMark(options.marks.value, options.flow.value, activeSpread.value)
    if (now !== undefined && now !== options.props.at) options.onMove(now)
  }

  const goTo = (spread: number) => {
    stand(spread, 'smooth')
    announce()
  }

  let keptOffset: number | undefined
  const getKeptOffset = () => {
    if (keptOffset !== undefined && isOffsetInSpread(options, activeSpread.value, keptOffset)) {
      return keptOffset
    }
    const now = findFirstMark(options.marks.value, options.flow.value, activeSpread.value)
    if (now !== undefined) keptOffset = now
    return now ?? options.props.at
  }
  const keepOffset = (pos: number) => {
    keptOffset = pos
  }
  const getSpreadOf = (pos: number) => findSpreadAt(options.marks.value, options.flow.value, pos)

  const navigatePage = (way: PageNavigationAction): number | undefined => {
    const { span, book } = options.props
    const to = goToPage(way, {
      spread: activeSpread.value,
      count: options.spreadCount.value,
      span,
      book,
    })
    if (to.spread !== undefined) {
      goTo(to.spread)
      return undefined
    }
    if (to.offset !== undefined) options.onMove(to.offset)
    return to.offset
  }

  return {
    position: { standing: activeSpread, front, leftInChapter },
    moves: { stand, enterSpread, goTo, getKeptOffset, keepOffset, getSpreadOf, turn: navigatePage },
  }
}
