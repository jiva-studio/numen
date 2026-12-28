import { onScopeDispose, watch, type Ref } from 'vue'
import { getMonotonicNow } from '@numen/ui'
import type { Timer } from '@/shared/api/timer'
import type { PreviewLetter, PreviewPart } from '../lib/preview'

/** How long before its first letter a line gets its room, in milliseconds, so that a late timer hides no letter. */
const LINE_LEAD = 60

/** A letter and the element it is drawn in. */
interface DrawnLetter {
  readonly letter: PreviewLetter
  readonly element: HTMLElement
}

/** The height a text has from the moment the first letter of its last line starts to appear. */
interface TextGrowth {
  readonly startAt: number
  readonly height: number
}

/** `grow` is called with the height of the lines that have begun to appear, or with nothing once all have. */
interface TypedLinesOptions {
  readonly getParts: () => readonly PreviewPart[]
  readonly isWide: () => boolean
  readonly timer: Timer
  readonly grow: (height: number | undefined) => void
}

/** Keeps the letters of a dictation to their planned times, and tells the height of the text as its lines appear. */
export function useTypedLines(
  text: Readonly<Ref<HTMLElement | null>>,
  { getParts, isWide, timer, grow }: TypedLinesOptions,
): void {
  let handle = 0

  // A page that was busy past the time of several lines shows all of them at once.
  function showLines(growth: readonly TextGrowth[]): void {
    const shownUntil = getMonotonicNow() + LINE_LEAD
    const next = growth.findIndex(({ startAt }, index) => index > 0 && startAt > shownUntil)
    grow(growth[next - 1]?.height)
    const line = growth[next]
    if (!line) return
    handle = timer.start(() => showLines(growth.slice(next - 1)), line.startAt - shownUntil)
  }

  watch(
    [text, getParts, isWide],
    ([element, parts]) => {
      timer.stop(handle)
      if (!element) return
      const letters = findLetters(element, parts)
      showLines(measureGrowth(element, letters, getMonotonicNow()))
      alignAnimations(element, letters)
    },
    { flush: 'post', immediate: true },
  )
  onScopeDispose(() => timer.stop(handle))
}

function findLetters(text: HTMLElement, parts: readonly PreviewPart[]): readonly DrawnLetter[] {
  const elements = text.querySelectorAll<HTMLElement>(':scope > span > span')
  return parts
    .flatMap(({ letters }) => letters)
    .flatMap((letter, index) => {
      const element = elements[index]
      return element && letter.delay !== undefined ? [{ letter, element }] : []
    })
}

function measureGrowth(
  text: HTMLElement,
  letters: readonly DrawnLetter[],
  now: number,
): readonly TextGrowth[] {
  const lineHeight = parseFloat(getComputedStyle(text).lineHeight)
  if (!(lineHeight > 0)) return []
  const growth: TextGrowth[] = []
  for (const { letter, element } of letters) {
    const startAt = letter.createdAt + (letter.delay ?? 0)
    if (startAt <= now) continue
    const middle = element.offsetTop + element.offsetHeight / 2
    const height = (Math.floor(middle / lineHeight) + 1) * lineHeight
    if (height > (growth.at(-1)?.height ?? 0)) growth.push({ startAt, height })
  }
  return growth
}

function alignAnimations(text: HTMLElement, letters: readonly DrawnLetter[]): void {
  if (!('getAnimations' in text)) return
  const arrivals = new Map<unknown, number>(
    letters.map(({ letter, element }) => [element, letter.createdAt]),
  )
  // An animation counts its delay from the first paint of its element, which a busy page paints late, so letters of a
  // later frame would overtake those of an earlier one. Counted from the arrival of the letter they keep the plan.
  for (const animation of text.getAnimations({ subtree: true })) {
    const { effect } = animation
    const createdAt = effect instanceof KeyframeEffect ? arrivals.get(effect.target) : undefined
    if (createdAt !== undefined && animation.startTime !== createdAt)
      animation.startTime = createdAt
  }
}
