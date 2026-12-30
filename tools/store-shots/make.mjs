/* global document */
/**
 * Takes the phone screenshots of the Google Play or the App Store listing from the stories and frames
 * each under its caption.
 *
 * Usage: node tools/store-shots/make.mjs [--store google-play|app-store] [--locale <code>] [--scene <name>]... [--frame-only]
 *
 * Each scene of `scenes.json` is drawn in its Storybook, in its theme, on the phone of the store and
 * written to `out/raw/<store>/<locale>/`, then drawn into `frame/template.html` under its two-line
 * caption of `captions.json`, in the size of the store, and written to the listing folder fastlane
 * reads. A full run for Google Play also draws the feature graphic, 1024 by 500, from the title and the
 * short description of the listing. A full run removes the pictures of the listing folder that no scene writes. `--frame-only`
 * frames the raw pictures already taken, without starting Storybook, and stops when one is missing.
 * `CHROME_PATH` names the browser; Playwright's own Chromium is used without it.
 */
import { access, mkdir, readFile, readdir, rm } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { parseArgs } from 'node:util'
import { chromium } from 'playwright'
import { openBooks } from '../shoot/books.mjs'
import { root } from '../shared/modules.mjs'
import {
  DEFAULT_LOCALE,
  FEATURE,
  FEATURE_GRAPHIC,
  getBadgeFaults,
  getBadgeTop,
  getFaults,
  getFileName,
  getStaleFiles,
  readScenes,
  SHORT_DESCRIPTION_FILE,
  TITLE_FILE,
} from './scenes.mjs'
import { DEFAULT_STORE, getFolder, METADATA, STORES } from './stores.mjs'

const PATIENCE = 120_000
/** How many colours the badges take turns in, so that the badges of one picture differ. */
const TONES = 5
/** What Plex and the sliding views are given to settle once the story has played. */
const SETTLING = 2_500
const FONT = import.meta.resolve('@fontsource-variable/nunito-sans/wght.css')
const TEMPLATE = new URL('frame/template.html', import.meta.url).href

const takeScreen = async (browser, base, scene, { screen, insets }, locale, path) => {
  const theme = scene.theme ?? 'light'
  const page = await browser.newPage({
    viewport: { width: screen.width, height: screen.height },
    deviceScaleFactor: screen.scale,
    colorScheme: theme,
    locale,
  })
  try {
    const devtools = await page.context().newCDPSession(page)
    await devtools.send('Emulation.setSafeAreaInsetsOverride', { insets })
    await page.goto(`${base}/iframe.html?id=${scene.story}&viewMode=story&globals=theme:${theme}`, {
      waitUntil: 'networkidle',
    })
    try {
      await page.waitForFunction(
        "window.__STORYBOOK_PREVIEW__?.currentRender?.phase === 'finished'",
        undefined,
        { timeout: PATIENCE },
      )
    } catch {
      throw new Error(`${scene.story} did not finish its play function`)
    }
    if (await page.evaluate("document.body.classList.contains('sb-show-errordisplay')")) {
      throw new Error(`${scene.story} failed: ${await page.innerText('#error-message')}`)
    }
    // What a play function clicked keeps the focus: a button would show its focus ring, a node of
    // Plex its handle.
    await page.evaluate(
      'document.activeElement === document.body || document.activeElement?.blur()',
    )
    await page.waitForTimeout(SETTLING)
    await page.screenshot({ path })
  } finally {
    await page.close()
  }
}

const frameScreen = async (browser, { canvas, frame }, theme, caption, sceneBadges, raw, path) => {
  const page = await browser.newPage({
    viewport: { width: canvas.width, height: canvas.height },
    deviceScaleFactor: canvas.scale,
  })
  try {
    await page.goto(`${TEMPLATE}${frame}`)
    await page.evaluate((name) => document.body.classList.add(`is-${name}`), theme)
    await page.addStyleTag({ url: FONT })
    await page.locator('#caption').evaluate((node, text) => {
      for (const [index, part] of text.split('*').entries()) {
        if (index % 2 === 0) {
          node.append(part)
        } else {
          const stressed = document.createElement('em')
          stressed.textContent = part
          node.append(stressed)
        }
      }
    }, caption)
    await page.locator('.phone').evaluate((node, list) => {
      // A font centres the advance box of an emoji, not its drawn pixels, so the glyph is drawn,
      // cropped to its pixels and placed in the middle of the disc.
      const drawEmoji = (emoji) => {
        const size = 256
        const scratch = document.createElement('canvas')
        scratch.width = size * 2
        scratch.height = size * 2
        const context = scratch.getContext('2d', { willReadFrequently: true })
        context.font = `${size}px 'Apple Color Emoji', 'Noto Color Emoji', 'Segoe UI Emoji'`
        context.textBaseline = 'middle'
        context.textAlign = 'center'
        context.fillText(emoji, size, size)
        const { data } = context.getImageData(0, 0, scratch.width, scratch.height)
        let left = scratch.width, top = scratch.height, right = 0, bottom = 0
        for (let y = 0; y < scratch.height; y++) {
          for (let x = 0; x < scratch.width; x++) {
            if (data[(y * scratch.width + x) * 4 + 3] > 8) {
              left = Math.min(left, x)
              right = Math.max(right, x)
              top = Math.min(top, y)
              bottom = Math.max(bottom, y)
            }
          }
        }
        const width = right - left + 1
        const height = bottom - top + 1
        const side = Math.max(width, height)
        const glyph = document.createElement('canvas')
        glyph.width = side
        glyph.height = side
        glyph.getContext('2d').drawImage(
          scratch, left, top, width, height, (side - width) / 2, (side - height) / 2, width, height,
        )
        glyph.className = 'glyph'
        return glyph
      }
      for (const badge of list) {
        const element = document.createElement('span')
        element.className = `badge is-${badge.side} is-tone-${badge.tone}`
        element.style.setProperty('--top', String(badge.top))
        const disc = document.createElement('span')
        disc.className = 'disc'
        disc.append(drawEmoji(badge.emoji))
        const body = document.createElement('span')
        body.className = 'body'
        const line = document.createElement('strong')
        line.textContent = badge.text
        body.append(line)
        if (badge.sub) {
          const sub = document.createElement('small')
          sub.textContent = badge.sub
          body.append(sub)
        }
        element.append(disc, body)
        node.append(element)
      }
    }, sceneBadges)
    await page.locator('#screen').evaluate((node, source) => {
      node.src = source
    }, pathToFileURL(raw).href)
    await page.waitForFunction(
      "document.getElementById('screen').complete && document.getElementById('screen').naturalWidth > 0",
    )
    await page.evaluate('document.fonts.ready')
    await page.screenshot({ path })
  } finally {
    await page.close()
  }
}

const drawFeatureGraphic = async (browser, texts, path) => {
  const page = await browser.newPage({
    viewport: { width: FEATURE.width, height: FEATURE.height },
    deviceScaleFactor: FEATURE.scale,
  })
  try {
    await page.goto(`${TEMPLATE}?feature`)
    await page.addStyleTag({ url: FONT })
    await page.locator('#title').evaluate((node, text) => {
      node.textContent = text
    }, texts.title)
    await page.locator('#tagline').evaluate((node, text) => {
      node.textContent = text
    }, texts.tagline)
    await page.waitForFunction("document.getElementById('icon').complete")
    await page.evaluate('document.fonts.ready')
    await page.screenshot({ path })
  } finally {
    await page.close()
  }
}

const readListingText = async (locale, file) =>
  (await readFile(join(root, getFolder(METADATA, locale), file), 'utf8')).trim()

const { values } = parseArgs({
  options: {
    store: { type: 'string', default: DEFAULT_STORE },
    locale: { type: 'string', default: DEFAULT_LOCALE },
    scene: { type: 'string', multiple: true, default: [] },
    'frame-only': { type: 'boolean', default: false },
  },
})
const { locale } = values
const store = STORES[values.store]
if (!store) {
  process.stderr.write(`store-shots: no store named ${values.store}\n`)
  process.exit(1)
}

const { scenes: all, captions, badges } = await readScenes()
const faults = [...getFaults(all, captions, locale), ...getBadgeFaults(all, badges, locale)]
if (faults.length > 0) {
  process.stderr.write(`store-shots: ${faults.join('\n')}\n`)
  process.exit(1)
}
const unknown = values.scene.filter((name) => !all.some((scene) => scene.name === name))
if (unknown.length > 0) {
  process.stderr.write(`store-shots: no scene named ${unknown.join(', ')}\n`)
  process.exit(1)
}

const listing = join(root, getFolder(store.listing, locale))
const raws = join(root, getFolder(store.raw, locale))
await mkdir(listing, { recursive: true })
await mkdir(raws, { recursive: true })

const picked = all
  .map((scene, index) => ({ scene, file: getFileName(index, scene) }))
  .filter(({ scene }) => values.scene.length === 0 || values.scene.includes(scene.name))

if (values['frame-only']) {
  const missing = []
  for (const { file } of picked) {
    try {
      await access(join(raws, file))
    } catch {
      missing.push(file)
    }
  }
  if (missing.length > 0) {
    process.stderr.write(
      `store-shots: no screen taken in ${getFolder(store.raw, locale)} for ${missing.join(', ')}; run without --frame-only first\n`,
    )
    process.exit(1)
  }
}

const failed = []
const chrome = process.env['CHROME_PATH']
const browser = await chromium.launch(chrome ? { executablePath: chrome } : {})
try {
  if (!values['frame-only']) {
    const books = await openBooks(picked.map(({ scene }) => scene.book))
    try {
      for (const { scene, file } of picked) {
        try {
          await takeScreen(browser, books.getBase(scene.book), scene, store, locale, join(raws, file))
          process.stdout.write(`${getFolder(store.raw, locale)}/${file}\n`)
        } catch (error) {
          failed.push(`${scene.name}: ${error instanceof Error ? error.message : String(error)}`)
        }
      }
    } finally {
      books.close()
    }
  }
  for (const { scene, file } of picked) {
    if (failed.some((line) => line.startsWith(`${scene.name}:`))) continue
    try {
      await frameScreen(
        browser,
        store,
        scene.theme ?? 'light',
        captions[scene.name][locale],
        (badges[scene.name] ?? []).map((badge, place) => ({
          ...badge,
          top: getBadgeTop(badge, values.store),
          text: badge.text[locale],
          sub: badge.sub?.[locale],
          tone: (all.indexOf(scene) * 2 + place) % TONES,
        })),
        join(raws, file),
        join(listing, file),
      )
      process.stdout.write(`${getFolder(store.listing, locale)}/${file}\n`)
    } catch (error) {
      failed.push(`${scene.name}: ${error instanceof Error ? error.message : String(error)}`)
    }
  }
  if (values.scene.length === 0 && store.hasFeatureGraphic) {
    const feature = join(root, getFolder(FEATURE_GRAPHIC, locale))
    await mkdir(dirname(feature), { recursive: true })
    const texts = {
      title: await readListingText(locale, TITLE_FILE),
      tagline: await readListingText(locale, SHORT_DESCRIPTION_FILE),
    }
    await drawFeatureGraphic(browser, texts, feature)
    process.stdout.write(`${getFolder(FEATURE_GRAPHIC, locale)}\n`)
  }
} finally {
  await browser.close()
}

if (values.scene.length === 0) {
  const expected = all.map((scene, index) => getFileName(index, scene))
  for (const name of getStaleFiles(await readdir(listing), expected)) {
    await rm(join(listing, name))
    process.stdout.write(`removed ${getFolder(store.listing, locale)}/${name}\n`)
  }
}

if (failed.length > 0) {
  process.stderr.write(`store-shots: ${failed.length} scenes failed\n${failed.join('\n')}\n`)
  process.exit(1)
}
