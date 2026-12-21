/**
 * Takes the phone screenshots of the Google Play listing from the stories and frames each under
 * its caption.
 *
 * Usage: node tools/store-shots/make.mjs [--locale <code>] [--scene <name>]... [--frame-only]
 *
 * Each scene of `scenes.json` is drawn in its Storybook, in its theme, on a phone of 1080 by 2340
 * pixels and written to `out/raw/<locale>/`, then drawn into `frame/template.html` under its two-line
 * caption of `captions.json`, 1080 by 1920, and written to the listing folder fastlane reads. A full
 * run also draws the feature graphic, 1024 by 500, from the title and the short description of the
 * listing, and removes the pictures of the listing folder that no scene writes. `--frame-only` frames the raw pictures
 * already taken. `CHROME_PATH` names the browser; Playwright's own Chromium is used without it.
 */
import { mkdir, readFile, readdir, rm } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { parseArgs } from 'node:util'
import { chromium } from 'playwright'
import { openBooks } from '../shoot/books.mjs'
import { root } from '../shared/modules.mjs'
import {
  CANVAS,
  DEFAULT_LOCALE,
  FEATURE,
  FEATURE_GRAPHIC,
  getFaults,
  getFileName,
  getFolder,
  getStaleFiles,
  LISTING,
  METADATA,
  RAW,
  readScenes,
  SCREEN,
  SHORT_DESCRIPTION_FILE,
  TITLE_FILE,
} from './scenes.mjs'

const PATIENCE = 120_000
/** What Plex and the sliding views are given to settle once the story has played. */
const SETTLING = 2_500
const FONT = import.meta.resolve('@fontsource-variable/nunito-sans/wght.css')
const TEMPLATE = new URL('frame/template.html', import.meta.url).href

const takeScreen = async (browser, base, scene, locale, path) => {
  const theme = scene.theme ?? 'light'
  const page = await browser.newPage({
    viewport: { width: SCREEN.width, height: SCREEN.height },
    deviceScaleFactor: SCREEN.scale,
    colorScheme: theme,
    locale,
  })
  try {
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

const frameScreen = async (browser, caption, raw, path) => {
  const page = await browser.newPage({
    viewport: { width: CANVAS.width, height: CANVAS.height },
    deviceScaleFactor: CANVAS.scale,
  })
  try {
    await page.goto(TEMPLATE)
    await page.addStyleTag({ url: FONT })
    await page.locator('#caption').evaluate((node, text) => {
      node.textContent = text
    }, caption)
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
    locale: { type: 'string', default: DEFAULT_LOCALE },
    scene: { type: 'string', multiple: true, default: [] },
    'frame-only': { type: 'boolean', default: false },
  },
})
const { locale } = values

const { scenes: all, captions } = await readScenes()
const faults = getFaults(all, captions, locale)
if (faults.length > 0) {
  process.stderr.write(`store-shots: ${faults.join('\n')}\n`)
  process.exit(1)
}
const unknown = values.scene.filter((name) => !all.some((scene) => scene.name === name))
if (unknown.length > 0) {
  process.stderr.write(`store-shots: no scene named ${unknown.join(', ')}\n`)
  process.exit(1)
}

const listing = join(root, getFolder(LISTING, locale))
const raws = join(root, getFolder(RAW, locale))
await mkdir(listing, { recursive: true })
await mkdir(raws, { recursive: true })

const picked = all
  .map((scene, index) => ({ scene, file: getFileName(index, scene) }))
  .filter(({ scene }) => values.scene.length === 0 || values.scene.includes(scene.name))

const failed = []
const chrome = process.env['CHROME_PATH']
const browser = await chromium.launch(chrome ? { executablePath: chrome } : {})
try {
  if (!values['frame-only']) {
    const books = await openBooks(picked.map(({ scene }) => scene.book))
    try {
      for (const { scene, file } of picked) {
        try {
          await takeScreen(browser, books.getBase(scene.book), scene, locale, join(raws, file))
          process.stdout.write(`${getFolder(RAW, locale)}/${file}\n`)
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
        captions[scene.name][locale],
        join(raws, file),
        join(listing, file),
      )
      process.stdout.write(`${getFolder(LISTING, locale)}/${file}\n`)
    } catch (error) {
      failed.push(`${scene.name}: ${error instanceof Error ? error.message : String(error)}`)
    }
  }
  if (values.scene.length === 0) {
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
    process.stdout.write(`removed ${getFolder(LISTING, locale)}/${name}\n`)
  }
}

if (failed.length > 0) {
  process.stderr.write(`store-shots: ${failed.length} scenes failed\n${failed.join('\n')}\n`)
  process.exit(1)
}
