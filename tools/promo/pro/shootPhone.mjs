/**
 * Films the tour of the phone: drives the story "Screenshots/Phone/Video/Tour" and saves a picture for each frame of the
 * video. The time of the page runs SLOWDOWN times slower, so that every frame has time to be taken.
 *
 * Usage: PHONE=http://127.0.0.1:6232 OUT=/tmp/tour [HEIGHT=732] [FPS=60] [SLOWDOWN=10] node shootPhone.mjs
 *
 * PHONE is the running Storybook of the phone (apps/mobile/notes/ui). src/phone/tour.json says when each step of the
 * tour begins, for the sounds of the video.
 */
import { mkdir, rm, writeFile } from 'node:fs/promises'
import { chromium } from '@playwright/test'

const { PHONE, OUT } = process.env
/** How long each recording lasts, in milliseconds: the length of its voice file and a short pause. */
const SPEECHES = [2960, 2560]
const FPS = Number(process.env.FPS ?? 60)
const SLOWDOWN = Number(process.env.SLOWDOWN ?? 10)
const SCREEN = { width: 412, height: Number(process.env.HEIGHT ?? 732) }
/** Pixels of a picture for each point of the screen; without it a picture is as small as the screen. */
const SCALE = 3
const STORY = 'screenshots-phone-video-tour--tour'

await rm(OUT, { recursive: true, force: true })
await mkdir(OUT, { recursive: true })

/** Runs in the page: a clock whose speed can change, under the timers, the dates and the frames of the page. */
const installClock = () => {
  const real = {
    now: performance.now.bind(performance),
    timeout: setTimeout.bind(globalThis),
    interval: setInterval.bind(globalThis),
    frame: requestAnimationFrame.bind(globalThis),
  }
  let speed = 1
  let since = real.now()
  let passed = since
  const now = () => passed + (real.now() - since) * speed
  const dateStart = Date.now() - now()
  performance.now = now
  Date.now = () => Math.round(dateStart + now())
  globalThis.setTimeout = (run, delay = 0, ...rest) => real.timeout(run, delay / speed, ...rest)
  globalThis.setInterval = (run, delay = 0, ...rest) => real.interval(run, delay / speed, ...rest)
  globalThis.requestAnimationFrame = (run) => real.frame(() => run(now()))
  globalThis.film = {
    now,
    setSpeed: (next) => {
      passed = now()
      since = real.now()
      speed = next
    },
    waitUntil: (time) =>
      new Promise((resolve) => {
        const check = () => {
          const left = time - now()
          if (left <= 0) resolve(now())
          else real.timeout(check, Math.max(0, left / speed - 1))
        }
        check()
      }),
    drawFinger: ({ x, y, shown, pressed }) => {
      const finger = document.querySelector('#finger')
      finger.style.transform = `translate(${x - 24}px, ${y - 24}px) scale(${1.25 - pressed * 0.3})`
      finger.style.opacity = String(shown)
      finger.style.background = `rgb(60 48 38 / ${0.16 + pressed * 0.16})`
    },
  }
}

const addOverlay = () => {
  const layer = document.createElement('div')
  layer.innerHTML = `
    <div style="position:fixed;inset:0 0 auto;height:44px;z-index:9998;pointer-events:none;display:flex;align-items:center;justify-content:space-between;padding:6px 26px 0;box-sizing:border-box;color:var(--numen-ink);font:600 14px/1 var(--numen-font-sans)">
      <span>10:24</span>
      <svg width="46" height="14" viewBox="0 0 46 14" fill="currentColor"><path d="M0 12 12 1v11z"/><rect x="19" y="1.5" width="22" height="11" rx="3.2" fill="none" stroke="currentColor" stroke-width="1.4"/><rect x="21.2" y="3.7" width="14" height="6.6" rx="1.4"/><rect x="42.4" y="5" width="1.8" height="4" rx=".9"/></svg>
    </div>
    <div id="finger" style="position:fixed;left:0;top:0;z-index:9999;width:48px;height:48px;border-radius:50%;pointer-events:none;opacity:0;border:1.5px solid rgb(255 255 255 / .7);box-sizing:border-box;box-shadow:0 1px 6px rgb(0 0 0 / .18)"></div>`
  document.body.append(layer)
}

const browser = await chromium.launch()
const page = await browser.newPage({
  viewport: SCREEN,
  deviceScaleFactor: SCALE,
  colorScheme: 'light',
  hasTouch: true,
  isMobile: true,
})
page.setDefaultTimeout(8_000)
page.on('pageerror', (error) => process.stdout.write(`page: ${error.message}\n`))
await page.addInitScript(installClock)
await page.goto(`${PHONE}/iframe.html?id=${STORY}&viewMode=story&globals=theme:light`)
await page.getByLabel('Home, focus').waitFor({ timeout: 30_000 })
await page.waitForTimeout(2_500)
await page.evaluate(addOverlay)

const devtools = await page.context().newCDPSession(page)
await devtools.send('Animation.enable')
await devtools.send('Animation.setPlaybackRate', { playbackRate: 1 / SLOWDOWN })
await page.evaluate((speed) => globalThis.film.setSpeed(speed), 1 / SLOWDOWN)

const start = await page.evaluate(() => globalThis.film.now())
const finger = { x: 330, y: 800, shown: 0, pressed: 0 }
const marks = []
let frame = 0
let latest = 0
const saving = new Set()

const ease = (t) => (t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2)

const takeFrame = async () => {
  const time = start + (frame * 1000) / FPS
  const at = await page.evaluate(
    ([until, drawn]) =>
      globalThis.film.waitUntil(until).then((now) => (globalThis.film.drawFinger(drawn), now)),
    [time, finger],
  )
  latest = Math.max(latest, at - time)
  const { data } = await devtools.send('Page.captureScreenshot', {
    format: 'jpeg',
    quality: 95,
    clip: { x: 0, y: 0, ...SCREEN, scale: SCALE },
  })
  const name = `${OUT}/${String(frame).padStart(5, '0')}.jpg`
  const saved = writeFile(name, Buffer.from(data, 'base64')).then(() => saving.delete(saved))
  saving.add(saved)
  frame += 1
}

/** Takes the frames of `ms`, calling `step` with the part of it that has passed before each. */
const play = async (ms, step = () => undefined) => {
  const count = Math.max(1, Math.round((ms * FPS) / 1000))
  for (let index = 1; index <= count; index += 1) {
    await step(index / count)
    await takeFrame()
  }
}

const mark = (name) => marks.push({ name, at: Number((frame / FPS).toFixed(3)) })

const getCenter = async (locator) => {
  const { x, y, width, height } = await locator.boundingBox()
  return { x: x + width / 2, y: y + height / 2 }
}

const moveTo = async (target, ms = 520) => {
  const { x, y, shown } = finger
  await play(ms, (t) => {
    finger.x = x + (target.x - x) * ease(t)
    finger.y = y + (target.y - y) * ease(t)
    finger.shown = Math.min(1, shown + t * 2.5)
  })
}

const press = (ms = 90) => play(ms, (t) => (finger.pressed = t))
const lift = (ms = 160) => play(ms, (t) => (finger.pressed = 1 - t))
const hideFinger = () => play(260, (t) => (finger.shown = 1 - t))

const touch = (type) =>
  devtools.send('Input.dispatchTouchEvent', {
    type,
    touchPoints: type === 'touchStart' ? [{ x: finger.x, y: finger.y }] : [],
  })

const tapHere = async () => {
  mark('tap')
  await touch('touchStart')
  await press()
  await touch('touchEnd')
  await lift()
}

const tap = async (locator, travel) => {
  await moveTo(await getCenter(locator), travel)
  await tapHere()
}

/** Opens the message, dictates for `ms` between two taps on the microphone, and sends the words. */
const speak = async (ms) => {
  await tap(page.getByRole('button', { name: 'Ask Numen', exact: true }), 400)
  await play(380)
  await tapHere()
  mark('listen')
  await play(ms)
  await tapHere()
  mark('heard')
  await play(380)
  await tapHere()
  mark('sent')
  await hideFinger()
}

const scroll = async (distance, ms) => {
  const text = page.locator('.note-page .cm-scroller')
  const from = await text.evaluate((element) => element.scrollTop)
  await moveTo({ x: 250, y: 560 }, 360)
  await press()
  const y = finger.y
  await play(ms, async (t) => {
    const drag = Math.min(1, t / 0.45)
    finger.y = y - distance * 0.75 * ease(drag)
    finger.pressed = t < 0.45 ? 1 : Math.max(0, 1 - (t - 0.45) * 8)
    finger.shown = t < 0.45 ? 1 : Math.max(0, 1 - (t - 0.45) * 6)
    // Under the finger first, then on its own, slowing down.
    const moved = t < 0.45 ? 0.75 * ease(drag) : 0.75 + 0.25 * (1 - (1 - (t - 0.45) / 0.55) ** 3)
    await text.evaluate((element, top) => (element.scrollTop = top), from + distance * moved)
  })
}

const getNode = (title) => page.getByLabel(new RegExp(`^${title}, `, 'u')).first()

try {
  await play(700)
  await tap(getNode('2027 goals'), 420)
  await play(650)
  await tap(getNode('Lisbon in April'), 380)
  await play(500)

  await speak(SPEECHES[0])
  await play(900)
  await getNode('Rainy day in Lisbon').waitFor()
  await play(3300)

  await tap(page.locator('.answer-card a').first(), 420)
  await play(650)
  await tap(page.getByRole('button', { name: 'OK', exact: true }), 380)
  await play(150)
  await scroll(420, 1300)
  await play(200)
  await tap(page.getByRole('button', { name: 'Where to eat' }).last(), 380)
  await play(700)

  await speak(SPEECHES[1])
  await play(4700)
  mark('end')
} finally {
  await Promise.all(saving)
  await browser.close()
}
await writeFile(
  new URL('./src/phone/tour.json', import.meta.url),
  `${JSON.stringify({ marks }, null, 2)}\n`,
)
process.stdout.write(`${frame} frames, the latest ${Math.round(latest)} ms late\n`)
