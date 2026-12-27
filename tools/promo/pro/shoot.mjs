/**
 * Records the agent scene from the stories that draw it: a question typed and answered in the window, and a request
 * spoken on the phone. The first picture of each device is the whole screen; the next ones hold only the part that
 * changes, and src/agentShots.json says where that part is and how many pictures there are.
 *
 * Usage: PLUGINS=http://127.0.0.1:6231 PHONE=http://127.0.0.1:6232 node shoot.mjs
 *
 * PLUGINS and PHONE are running Storybooks: the plugins' (libs/plugin/sdk-ts) and the phone's (apps/mobile/notes/ui).
 */
import { mkdir, rm, writeFile } from 'node:fs/promises'
import { chromium, expect } from '@playwright/test'
import sharp from 'sharp'

const WINDOW = { base: process.env.PLUGINS, width: 1180, height: 740, scale: 2.5 }
const PHONE = { base: process.env.PHONE, width: 390, height: 844, scale: 3 }

const QUESTION = 'What do my notes say about entropy?'
const REQUEST = 'Add a note on black holes under Entropy'
const ANSWER_WORDS = 91

/**
 * How many pictures of the answer arriving on the phone, and the time of the page between them: less than one frame of
 * the video, so that the new note comes in slowly enough to be seen.
 */
const ADDED_FRAMES = 60
const FRAME_MS = 1000 / 150

/** The top of the part of the phone the message and the answer take. */
const PHONE_PART_TOP = 560
const PHONE_PART = { x: 0, y: PHONE_PART_TOP, width: PHONE.width, height: PHONE.height - PHONE_PART_TOP }
const PATIENCE = 25_000
const SETTLING = 1_500

const into = new URL('./public/screens/agent/', import.meta.url).pathname
await rm(into, { recursive: true, force: true })
await mkdir(into, { recursive: true })

const openStory = async (browser, device, story, prepare) => {
  const page = await browser.newPage({
    viewport: { width: device.width, height: device.height },
    deviceScaleFactor: device.scale,
    colorScheme: 'light',
  })
  if (prepare) await page.addInitScript(prepare)
  await page.goto(`${device.base}/iframe.html?id=${story}&viewMode=story`)
  return page
}

const save = async (page, name, clip) => {
  const taken = await page.screenshot({ caret: 'initial', ...(clip && { clip }) })
  await sharp(taken).webp({ quality: 88 }).toFile(`${into}${name}.webp`)
}

const getName = (part, index) => `${part}-${String(index).padStart(2, '0')}`

const recordWindow = async (browser) => {
  const page = await openStory(browser, WINDOW, 'screenshots-desktop-video-agent--ready-for-a-question')
  const field = page.getByPlaceholder('Ask about the vault')
  await field.waitFor({ timeout: PATIENCE })
  await page.waitForTimeout(SETTLING)
  await save(page, 'window')
  const part = await field.evaluate((element) => {
    const { left, top, right, bottom } = element
      .closest('[style*="width: 100%"]')
      .getBoundingClientRect()
    // Even numbers are whole pixels at the scale of the window.
    const x = Math.ceil(left / 2) * 2
    const y = Math.ceil(top / 2) * 2
    return { x, y, width: Math.floor((right - x) / 2) * 2, height: Math.floor((bottom - y) / 2) * 2 }
  })
  await field.click()
  for (const [index, letter] of [...QUESTION].entries()) {
    await page.keyboard.type(letter)
    await page.waitForTimeout(40)
    await save(page, getName('typed', index), part)
  }
  await page.keyboard.press('Enter')
  await page.waitForTimeout(500)
  await save(page, 'asked', part)
  for (let index = 0; index < ANSWER_WORDS; index += 1) {
    await page.evaluate(() => globalThis.dispatchEvent(new CustomEvent('story:next-word')))
    await page.waitForTimeout(250)
    await save(page, getName('answer', index), part)
  }
  await page.close()
  return { part, typed: QUESTION.length, answer: ANSWER_WORDS }
}

/** One picture for each word. The words are heard slower than in the story, so that a picture has time for each. */
const recordSpeech = async (browser) => {
  const page = await openStory(browser, PHONE, 'screenshots-phone-video-agent--speaking', () => {
    const start = globalThis.setInterval
    globalThis.setInterval = (call, delay, ...rest) => start(call, delay === 380 ? 1100 : delay, ...rest)
  })
  const field = page.getByRole('textbox', { name: 'Message to Numen' })
  const words = REQUEST.split(' ')
  for (let index = 0; index < words.length; index += 1) {
    const heard = words.slice(0, index + 1).join(' ')
    await expect(field).toHaveValue(heard, { timeout: PATIENCE })
    await page.waitForTimeout(250)
    await save(page, getName('spoken', index), PHONE_PART)
    await expect(field).toHaveValue(heard, { timeout: 1 })
  }
  await page.close()
  return { part: PHONE_PART, spoken: words.length }
}

const recordVault = async (browser) => {
  const page = await openStory(browser, PHONE, 'screenshots-phone-video-agent--the-vault')
  await expect(page.getByLabel('Entropy, focus')).toBeVisible({ timeout: PATIENCE })
  await page.waitForTimeout(SETTLING)
  await page.evaluate(() => document.activeElement?.blur())
  await save(page, 'phone')
  await page.close()
}

/** Lets the recorder hold the time of the page and move it on by one frame of the video. */
const holdTime = () => {
  const request = globalThis.requestAnimationFrame.bind(globalThis)
  const cancel = globalThis.cancelAnimationFrame.bind(globalThis)
  let waiting = new Map()
  let handle = 1e9
  let now
  globalThis.requestAnimationFrame = (call) => {
    if (now === undefined) return request(call)
    handle += 1
    waiting.set(handle, call)
    return handle
  }
  globalThis.cancelAnimationFrame = (one) => {
    if (!waiting.delete(one)) cancel(one)
  }
  globalThis.holdFrames = () => {
    now = performance.now()
  }
  globalThis.nextFrame = (ms) => {
    now += ms
    const calls = [...waiting.values()]
    waiting = new Map()
    for (const call of calls) call(now)
    for (const one of document.getAnimations()) {
      one.pause()
      one.currentTime = Number(one.currentTime ?? 0) + ms
      if (one.currentTime >= Number(one.effect?.getComputedTiming().endTime)) one.finish()
    }
  }
}

/** The message ready to send, then sent: the new note comes into the plex and the answer comes up. */
const recordAnswer = async (browser) => {
  const page = await openStory(browser, PHONE, 'screenshots-phone-video-agent--ready-to-send', holdTime)
  await expect(page.getByRole('textbox', { name: 'Message to Numen' })).toHaveValue(REQUEST, {
    timeout: PATIENCE,
  })
  const send = page.getByRole('button', { name: 'Send to Numen', exact: true })
  await expect(send).toBeVisible()
  await page.waitForTimeout(SETTLING)
  await page.evaluate(() => document.activeElement?.blur())
  await save(page, 'ready', PHONE_PART)
  const { x, y, width, height } = await send.boundingBox()
  await page.evaluate(() => globalThis.holdFrames())
  await page.mouse.click(x + width / 2, y + height / 2)
  await page.waitForTimeout(400)
  for (let index = 0; index < ADDED_FRAMES; index += 1) {
    await page.evaluate((ms) => globalThis.nextFrame(ms), FRAME_MS)
    await save(page, getName('added', index))
  }
  await expect(page.getByLabel(/^Black holes, /u)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Undo' })).toBeVisible()
  await page.close()
  return ADDED_FRAMES
}

const browser = await chromium.launch()
try {
  const [window, speech, added] = await Promise.all([
    recordWindow(browser),
    recordSpeech(browser),
    recordAnswer(browser),
    recordVault(browser),
  ])
  const shots = { window, phone: { ...speech, added } }
  await writeFile(
    new URL('./src/agentShots.json', import.meta.url),
    `${JSON.stringify(shots, null, 2)}\n`,
  )
  process.stdout.write(`${JSON.stringify(shots)}\n`)
} finally {
  await browser.close()
}
