/**
 * What the keyboard reaches in a story, and what it is told when it gets
 * there. Run after every story, in the browser that drew it. What is made of
 * the answer is `reach.ts`.
 */
import { userEvent } from 'vitest/browser'
import type { Stop, Walk } from './reach'

/**
 * How many stops the walk visits before it stops.
 *
 * Every Tab is a real key struck by the browser, and the four crowded stories
 * that reach this number draw the same row over and over: whatever is wrong
 * with the fortieth of them is wrong with the first.
 */
const FURTHEST = 40

/**
 * How many parts of its own a native date or time field spends Tab on before
 * it hands it on: a year, a month, a day, an hour, a minute, a second, a
 * fraction of one, a morning or afternoon, and the picker the browser draws in
 * it. It is the length of a list the HTML date and time states fix.
 */
const PARTS = 9

/** The fields the browser walks Tab through part by part. */
const PARTED =
  'input[type="time"], input[type="date"], input[type="datetime-local"], input[type="month"], input[type="week"]'

const HELD = new Set(['textbox', 'combobox', 'searchbox', 'spinbutton', 'slider'])

const getFocusedElement = (): Element | null => {
  let focused = document.activeElement
  while (focused?.shadowRoot?.activeElement) focused = focused.shadowRoot.activeElement
  return focused
}

/** What a screen reader would call this, as far as the DOM alone can say. */
export const getName = (element: Element): string => {
  const root = element.getRootNode() as Document | ShadowRoot
  const label = element.getAttribute('aria-label')
  if (label?.trim()) return label.trim()
  const by = element.getAttribute('aria-labelledby')
  if (by) {
    const response = by
      .split(/\s+/)
      .map((id) => root.getElementById(id)?.textContent?.trim() ?? '')
      .join(' ')
      .trim()
    if (response) return response
  }
  if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    const id = element.getAttribute('id')
    const tied = id ? root.querySelector(`label[for="${CSS.escape(id)}"]`) : null
    if (tied?.textContent?.trim()) return tied.textContent.trim()
    const wrapping = element.closest('label')?.textContent?.trim()
    if (wrapping) return wrapping
    const holder = element.getAttribute('placeholder')
    if (holder?.trim()) return `(placeholder) ${holder.trim()}`
    const title = element.getAttribute('title')
    if (title?.trim()) return `(title) ${title.trim()}`
    return ''
  }
  // A box typed into is never named by what is in it: what a person has
  // written is the value, and the name has to come from outside.
  const role = element.getAttribute('role') ?? ''
  const text = (element.textContent ?? '').replace(/\s+/g, ' ').trim()
  if (text && !HELD.has(role)) return text
  const title = element.getAttribute('title')
  if (title?.trim()) return `(title) ${title.trim()}`
  const alt = element.querySelector('img[alt], [aria-label]')?.getAttribute('aria-label')
  if (alt?.trim()) return alt.trim()
  return ''
}

/** Where this stop stands, said so a person can find it in the source. */
export const getLocation = (element: Element): string => {
  const tag = element.tagName.toLowerCase()
  const role = element.getAttribute('role')
  const cls = (element.getAttribute('class') ?? '')
    .split(/\s+/)
    .filter((one) => one.includes('__'))
    .slice(0, 2)
    .join('.')
  return `${tag}${role ? `[role=${role}]` : ''}${cls ? `.${cls}` : ''}`
}

const isDisplayed = (element: Element): boolean => {
  if (element.getClientRects().length === 0) return false
  const style = getComputedStyle(element)
  return style.visibility !== 'hidden' && Number(style.opacity) > 0.01
}

/** What the browser may put the keyboard on. */
const REACHABLE =
  'a[href], area[href], button, input, select, textarea, [tabindex], [contenteditable]'

const hasStopElsewhere = (from: Element): boolean =>
  [...document.querySelectorAll(REACHABLE)].some(
    (one) =>
      !from.contains(one) &&
      !one.contains(from) &&
      (one as HTMLElement).tabIndex >= 0 &&
      !one.matches(':disabled') &&
      isDisplayed(one),
  )

const isModal = (element: Element): boolean => element.closest('[aria-modal="true"]') !== null

/**
 * Nothing moves while the census is taken, so a colour read off an element is
 * the colour it settles on and not a frame of the way there.
 */
const STILL = '*, *::before, *::after { transition: none !important; animation: none !important }'

/**
 * How long the page may go on moving before it is called restless. It bounds
 * the moving and not the waiting: still frames are taken however slowly the
 * machine draws them.
 */
const SETTLING = 500

/**
 * What Vue writes on an element for as long as it is entering or leaving. It
 * is on there a frame before the transition it describes exists, which is the
 * whole reason to read it: `getAnimations` lists what has started, and a
 * transition Vue has only just queued has not.
 */
const MOVING = '[class*="-enter-active"], [class*="-leave-active"]'

const waitForFrame = (): Promise<void> =>
  new Promise((wake) => {
    requestAnimationFrame(() => wake())
  })

const isMoving = (): boolean =>
  document.getAnimations().some((one) => one.playState === 'running') ||
  document.querySelector(MOVING) !== null

/** How many still frames running say the page is done and not between halves. */
const STILLNESS = 3

const waitForStill = async (): Promise<boolean> => {
  const until = performance.now() + SETTLING
  let still = 0
  while (still < STILLNESS) {
    await waitForFrame()
    if (!isMoving()) {
      still += 1
      continue
    }
    still = 0
    if (performance.now() >= until) return false
  }
  return true
}

const restoreScroll = async (x: number, y: number): Promise<void> => {
  window.scrollTo({ left: x, top: y, behavior: 'instant' })
  await waitForFrame()
  await waitForFrame()
}

/**
 * The keyboard walked through a story from the start, Tab by Tab, until it
 * comes back where it began or leaves the page, and every stop it made along
 * the way. A stop in a shadow root, where a plugin draws, is the element inside it: the document
 * names only the host.
 *
 * Focus scrolls the page, and the browser reports a scroll a frame later. That report would reach
 * the next story, where a scroll closes a tooltip, so the walk scrolls back and ends after it.
 */
export async function walk(): Promise<Walk> {
  const resolved = await waitForStill()
  const { scrollX, scrollY } = window

  const still = document.createElement('style')
  still.textContent = STILL
  document.head.append(still)

  document.body.setAttribute('tabindex', '-1')
  document.body.focus()

  const stops: Stop[] = []
  const observed = new Set<Element>()
  let trapped: string | null = null

  /**
   * Tab struck until the keyboard moves: the element it moved to, null once it
   * has left the page, and the element it started on where that one kept it.
   * A field with parts of its own is struck once for each of them.
   */
  const moveFocus = async (from: Element): Promise<Element | null> => {
    const strikes = from.matches?.(PARTED) ? PARTS + 1 : 1
    for (let target = 0; target < strikes; target += 1) {
      await userEvent.tab()
      const here = getFocusedElement()
      if (!here || here === document.body || here === document.documentElement) return null
      if (here !== from) return here
    }
    return from
  }

  let at: Element = document.body
  for (let step = 0; step < FURTHEST; step += 1) {
    const here = await moveFocus(at)
    if (!here) break
    if (here === at) {
      if (!isModal(here) && hasStopElsewhere(here)) trapped = getLocation(here)
      break
    }
    at = here

    if (observed.has(here)) break
    observed.add(here)

    stops.push({
      where: getLocation(here),
      name: getName(here),
      shown: isDisplayed(here),
      // The stop itself, or whatever it is drawn inside: a row on its way in
      // carries every control standing on it.
      isMoving: here.closest(MOVING) !== null,
    })
  }

  document.body.focus()
  document.body.removeAttribute('tabindex')
  still.remove()
  await restoreScroll(scrollX, scrollY)
  return { stops, trapped, settled: resolved }
}
