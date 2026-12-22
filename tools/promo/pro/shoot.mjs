/**
 * Takes the app screens of the agent scene, from the stories that draw them, into public/screens.
 *
 * Usage: PLUGINS=http://127.0.0.1:6231 PHONE=http://127.0.0.1:6232 node shoot.mjs [name...]
 *
 * PLUGINS and PHONE are running Storybooks: the plugins' (libs/plugin/sdk-ts) and the phone's (apps/mobile/notes/ui).
 */
import { mkdir } from 'node:fs/promises'
import { chromium } from 'playwright'
import sharp from 'sharp'

const WINDOW = { base: process.env.PLUGINS, width: 1180, height: 740, scale: 2.5 }
const PHONE = { base: process.env.PHONE, width: 390, height: 844, scale: 3 }

const SCREENS = {
  'agent-asked-mac': [WINDOW, 'agent-tab--asked-about-entropy'],
  'agent-answered-mac': [WINDOW, 'agent-tab--about-entropy'],
  'agent-phone': [PHONE, 'phone-home-screen-agent--the-vault'],
  'agent-phone-starting': [PHONE, 'phone-home-screen-agent--starting-to-speak'],
  'agent-phone-speaking': [PHONE, 'phone-home-screen-agent--speaking'],
  'agent-phone-send': [PHONE, 'phone-home-screen-agent--ready-to-send'],
  'agent-phone-answered': [PHONE, 'phone-home-screen-agent--answered'],
}

/** How long a story is given to draw and to play through its steps. */
const PATIENCE = 90_000
const SETTLING = 1_500

const into = new URL('./public/screens/', import.meta.url).pathname
await mkdir(into, { recursive: true })

const takeScreen = async (browser, name) => {
  const [{ base, width, height, scale }, story] = SCREENS[name]
  const page = await browser.newPage({
    viewport: { width, height },
    deviceScaleFactor: scale,
    colorScheme: 'light',
  })
  try {
    await page.addInitScript(() => {
      const timer = setInterval(() => {
        const channel = globalThis.__STORYBOOK_ADDONS_CHANNEL__
        if (!channel) return
        clearInterval(timer)
        channel.on('playFunctionThrewException', (error) => {
          globalThis.__finished = error.message
        })
        channel.on('storyFinished', (report) => {
          globalThis.__finished ??= report.status
        })
      }, 5)
    })
    await page.goto(`${base}/iframe.html?id=${story}&viewMode=story&globals=theme:light`)
    await page.waitForFunction('globalThis.__finished', undefined, { timeout: PATIENCE })
    const status = await page.evaluate('globalThis.__finished')
    if (status !== 'success') throw new Error(`${story} ended as ${status}`)
    // A touch leaves no focus ring on a button; the click of a story does.
    await page.evaluate(() => {
      if (document.activeElement instanceof HTMLButtonElement) document.activeElement.blur()
    })
    await page.waitForTimeout(SETTLING)
    const taken = await page.screenshot({ caret: 'initial' })
    await sharp(taken).webp({ quality: 90 }).toFile(`${into}${name}-light.webp`)
    process.stdout.write(`${name}\n`)
  } finally {
    await page.close()
  }
}

const names = process.argv.length > 2 ? process.argv.slice(2) : Object.keys(SCREENS)
const browser = await chromium.launch()
const results = await Promise.allSettled(names.map((name) => takeScreen(browser, name)))
await browser.close()
for (const [index, result] of results.entries()) {
  if (result.status === 'rejected') {
    process.stderr.write(`${names[index]}: ${result.reason}\n`)
    process.exitCode = 1
  }
}
