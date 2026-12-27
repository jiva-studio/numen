/* global document, requestAnimationFrame, requestIdleCallback */
/** Whether a story has finished drawing, read from the document of the page and from its requests. */

/** How many readings in a row are the same before the story counts as drawn. */
const STILL = 10
/** The pause between two readings. `STILL` of them outlast the 500 ms a component waits under a resting pointer. */
const PAUSE = 100
/** How long a story is given to draw, a module graph the server has not built yet included. */
export const PATIENCE = 120_000

/** The moment endless animations are held at, in milliseconds. */
const HELD_AT = 1_000

/** Counts the requests of a page. Called before the page is opened. */
export const trackRequests = (page) => {
  const pending = new Set()
  let started = 0
  page.on('request', (request) => {
    pending.add(request)
    started += 1
  })
  for (const end of ['requestfinished', 'requestfailed']) {
    page.on(end, (request) => pending.delete(request))
  }
  return { getStarted: () => started, getPending: () => pending.size }
}

/**
 * Runs in the page: what is unfinished there, and the document.
 * It answers once the page has nothing else to run, so a slow page is read less often.
 */
const readPage = async () => {
  await new Promise((resolve) => {
    requestAnimationFrame(() => requestIdleCallback(resolve, { timeout: 5_000 }))
  })
  const unfinished = []
  const phase = globalThis.__STORYBOOK_PREVIEW__?.currentRender?.phase
  const hasFailed = phase === 'errored' || document.body.classList.contains('sb-show-errordisplay')
  if (phase !== 'finished' && !hasFailed) unfinished.push(`its render is ${phase ?? 'not started'}`)
  if (document.fonts.status !== 'loaded') unfinished.push('a font is loading')
  for (const animation of document.getAnimations()) {
    const { endTime } = animation.effect?.getComputedTiming() ?? {}
    if (animation.playState === 'running' && Number.isFinite(endTime)) {
      unfinished.push(`${animation.animationName ?? animation.transitionProperty} is moving`)
    }
  }
  if ([...document.images].some((image) => !image.complete)) {
    unfinished.push('an image is loading')
  }
  return {
    unfinished,
    hasFailed,
    isEmpty: (document.querySelector('#storybook-root')?.children.length ?? 0) === 0,
    drawing: document.documentElement.outerHTML,
  }
}

/**
 * Waits until `story` has finished drawing in `page`: Storybook has run it to its end, no request, font,
 * image or finite animation is under way, and the document stays the same for `STILL` readings.
 * Throws when the story fails, draws nothing, or is still drawing after `patience` milliseconds.
 */
export const waitUntilDrawn = async (page, requests, story, patience = PATIENCE) => {
  const until = Date.now() + patience
  let previous
  let still = 0
  let unfinished = []
  while (Date.now() < until) {
    let reading
    try {
      reading = await page.evaluate(readPage)
    } catch (error) {
      // Vite reloads the page when it finds a dependency it has not built yet.
      if (!/context was destroyed|navigation/i.test(String(error))) throw error
      reading = { unfinished: ['the page is reloading'], drawing: undefined }
    }
    unfinished = reading.unfinished
    const pending = requests.getPending()
    if (pending > 0) unfinished.push(`${pending} requests are under way`)
    const current = `${requests.getStarted()}\n${reading.drawing}`
    still = unfinished.length === 0 && current === previous ? still + 1 : 0
    previous = current
    if (still >= STILL) {
      if (reading.hasFailed) throw new Error(`${story} failed to draw`)
      if (reading.isEmpty) throw new Error(`${story} drew nothing`)
      return
    }
    await page.waitForTimeout(PAUSE)
  }
  const why = unfinished.length > 0 ? [...new Set(unfinished)].join(', ') : 'its document keeps changing'
  throw new Error(`${story} was still drawing after ${patience / 1000} s: ${why}`)
}

/** Stops the endless animations of `page` at one moment, so that each run draws the same frame of them. */
export const holdEndlessAnimations = (page) =>
  page.evaluate((time) => {
    for (const animation of document.getAnimations()) {
      if (animation.effect?.getComputedTiming().endTime !== Infinity) continue
      animation.pause()
      animation.currentTime = time
    }
  }, HELD_AT)
