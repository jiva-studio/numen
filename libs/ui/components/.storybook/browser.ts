/**
 * The browsers a story is drawn in, wherever stories are run.
 *
 * Every package that runs stories takes its browsers from here, so each corpus
 * is drawn in the same engines with the same commands.
 */
import { accessSync, constants } from 'node:fs'
import { delimiter, join } from 'node:path'
import type { BrowserCommand } from 'vitest/node'
import { playwright } from '@vitest/browser-playwright'

/** A place on the page the browser drives the pointer to. */
interface Position {
  readonly x: number
  readonly y: number
}

const sweep: BrowserCommand<[from: Position, to: Position]> = async ({ page }, from, to) => {
  await page.mouse.move(from.x, from.y)
  await page.mouse.down()
  await page.mouse.move(to.x, to.y)
  await page.mouse.up()
}

type PointerStep = 'down' | 'up' | 'move'

const sendPointer: BrowserCommand<[step: PointerStep, at?: Position]> = async (
  { page },
  step,
  at,
) => {
  if (at) await page.mouse.move(at.x, at.y)
  if (step === 'down') await page.mouse.down()
  if (step === 'up') await page.mouse.up()
}

const DRAG_STEPS = 10

/**
 * Drags a finger as touch input of the browser, which decides by itself whether the drag scrolls the page.
 * Chromium only: the touches go through its DevTools protocol.
 */
const dragFinger: BrowserCommand<[from: Position, to: Position]> = async (
  { page, context },
  from,
  to,
) => {
  const devtools = await context.newCDPSession(page)
  await devtools.send('Input.dispatchTouchEvent', {
    type: 'touchStart',
    touchPoints: [{ x: from.x, y: from.y }],
  })
  for (let step = 1; step <= DRAG_STEPS; step += 1) {
    const part = step / DRAG_STEPS
    await devtools.send('Input.dispatchTouchEvent', {
      type: 'touchMove',
      touchPoints: [{ x: from.x + (to.x - from.x) * part, y: from.y + (to.y - from.y) * part }],
    })
  }
  await devtools.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  await devtools.detach()
}

declare module 'vitest/browser' {
  interface BrowserCommands {
    dragFinger: (from: Position, to: Position) => Promise<void>
    sendPointer: (step: PointerStep, at?: Position) => Promise<void>
    sweep: (from: Position, to: Position) => Promise<void>
  }
}

const CANDIDATES = ['google-chrome-stable', 'google-chrome', 'chromium', 'chromium-browser']

const isExecutable = (path: string): boolean => {
  try {
    accessSync(path, constants.X_OK)
    return true
  } catch {
    return false
  }
}

const findExecutablePath = (names: readonly string[]): string | undefined =>
  (process.env['PATH'] ?? '')
    .split(delimiter)
    .filter(Boolean)
    .flatMap((directory) => names.map((name) => join(directory, name)))
    .find(isExecutable)

const getSystemChrome = (): string | undefined => {
  const explicit = process.env['CHROME_PATH']
  if (explicit) return explicit
  if (process.env['CI']) return undefined
  return findExecutablePath(CANDIDATES)
}

/** The browser a test that drives real pointer events runs in: Chromium alone, with a pointer command. */
export const getPointerBrowser = () => {
  const chrome = getSystemChrome()
  return {
    enabled: true,
    headless: true,
    provider: playwright(chrome ? { launchOptions: { executablePath: chrome } } : {}),
    viewport: { width: 1200, height: 900 },
    instances: [{ browser: 'chromium' as const }],
    commands: { sendPointer },
  }
}

/**
 * The browser a story project runs in. The window is WebKit on a mac and on
 * Linux, and Chromium on Windows, so every story is rendered in both.
 */
export const getStoryBrowser = () => {
  const chrome = getSystemChrome()
  return {
    enabled: true,
    headless: true,
    provider: playwright(),
    // Storybook sets every story to 1200 by 900 unless the story names a viewport. A frame of
    // another size is resized at its first story, and that resize event can arrive after the
    // story's play has opened a menu, which closes on a resize.
    viewport: { width: 1200, height: 900 },
    instances: [
      {
        browser: 'chromium' as const,
        ...(chrome ? { provider: playwright({ launchOptions: { executablePath: chrome } }) } : {}),
      },
      { browser: 'webkit' as const },
    ],
    commands: { dragFinger, sweep },
  }
}
