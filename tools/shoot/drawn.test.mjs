/** When a story counts as drawn, and what the wait says when it does not. */
import assert from 'node:assert/strict'
import { EventEmitter } from 'node:events'
import test from 'node:test'
import { trackRequests, waitUntilDrawn } from './drawn.mjs'

const DRAWN = { unfinished: [], hasFailed: false, isEmpty: false, drawing: '<main>Peas</main>' }

/** A page that gives the readings in turn and then its last one; a function among them runs first. */
const buildPage = (...readings) => {
  const page = new EventEmitter()
  let taken = 0
  page.getTaken = () => taken
  page.evaluate = async () => {
    const reading = readings[Math.min(taken, readings.length - 1)]
    taken += 1
    return typeof reading === 'function' ? reading() : { ...reading, unfinished: [...reading.unfinished] }
  }
  page.waitForTimeout = () => new Promise((resolve) => setImmediate(resolve))
  return page
}

const waitFor = (page, patience = 5_000) =>
  waitUntilDrawn(page, trackRequests(page), 'plugins-shed--tools', patience)

test('a page that stays the same is drawn', async () => {
  const page = buildPage(DRAWN)
  await waitFor(page)
  assert.ok(page.getTaken() > 1)
})

test('an icon that arrives late starts the count again', async () => {
  const still = buildPage(DRAWN)
  await waitFor(still)
  const late = buildPage(...Array(5).fill(DRAWN), { ...DRAWN, drawing: '<main>Peas<svg/></main>' })
  await waitFor(late)
  assert.equal(late.getTaken(), still.getTaken() + 5)
})

test('a request under way holds the picture back until it ends', async () => {
  const request = {}
  const readings = Array(30).fill(DRAWN)
  readings[0] = () => {
    page.emit('request', request)
    return { ...DRAWN, unfinished: [] }
  }
  readings[29] = () => {
    page.emit('requestfinished', request)
    return { ...DRAWN, unfinished: [] }
  }
  const page = buildPage(...readings, DRAWN)
  await waitFor(page)
  assert.ok(page.getTaken() > 30)
})

test('a page Vite reloads is read again', async () => {
  const page = buildPage(() => {
    throw new Error('page.evaluate: Execution context was destroyed, most likely because of a navigation')
  }, DRAWN)
  await waitFor(page)
})

test('another error of the page is passed on', async () => {
  const page = buildPage(() => {
    throw new Error('page.evaluate: Target crashed')
  })
  await assert.rejects(waitFor(page), /Target crashed/)
})

for (const [what, reading, said] of [
  ['a story that fails', { ...DRAWN, hasFailed: true }, /plugins-shed--tools failed to draw/],
  ['a story without content', { ...DRAWN, isEmpty: true }, /plugins-shed--tools drew nothing/],
]) {
  test(`the wait refuses ${what}`, async () => {
    await assert.rejects(waitFor(buildPage(reading)), said)
  })
}

test('the wait ends with what is unfinished', async () => {
  const page = buildPage({ ...DRAWN, unfinished: ['a font is loading', 'a font is loading'] })
  await assert.rejects(waitFor(page, 50), /was still drawing after 0.05 s: a font is loading$/)
})

test('the wait ends on a document that keeps changing', async () => {
  let turn = 0
  const page = buildPage(() => ({ ...DRAWN, unfinished: [], drawing: String((turn += 1)) }))
  await assert.rejects(waitFor(page, 50), /its document keeps changing$/)
})
