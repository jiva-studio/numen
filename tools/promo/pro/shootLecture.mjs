/**
 * Puts a long lecture into the recording of the lecture scene: the tab is drawn by its story, and laid over the tab of
 * the recorded window.
 *
 * Usage: PLUGINS=http://127.0.0.1:6231 node shootLecture.mjs <recording.mp4> <result.mp4>
 *
 * PLUGINS is the running Storybook of the plugins (libs/plugin/sdk-ts).
 */
import { execFileSync } from 'node:child_process'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { webkit } from '@playwright/test'

/** The tab in the recording, in pixels; the recording has two for one of the page. */
const TAB = { x: 616, y: 109, width: 1944, height: 1332 }
const SCALE = 2
const FPS = 60

/** When each state of the tab begins, in milliseconds of the recording. */
const STATES = { hovered: 800, asked: 1100, transcribed: 1700, scrolled: 2500, end: 5300 }
const SCROLL_FRAMES = 160
const SCROLL_BY = 760

/** The screen the window was recorded on draws the same colours a little darker and warmer. */
const SCREEN_COLOURS = 'lutyuv=y=val-3*val/226:u=val-1:v=val+1'

const [recording, result] = process.argv.slice(2)
const folder = await mkdtemp(join(tmpdir(), 'lecture-'))
const browser = await webkit.launch()
try {
  const page = await browser.newPage({
    viewport: { width: TAB.width / SCALE, height: TAB.height / SCALE },
    deviceScaleFactor: SCALE,
    colorScheme: 'light',
  })
  const pictures = []
  const save = async (seconds) => {
    const file = join(folder, `${String(pictures.length).padStart(3, '0')}.png`)
    await page.screenshot({ path: file })
    pictures.push(`file '${file}'\nduration ${seconds}`)
  }
  await page.goto(`${process.env.PLUGINS}/iframe.html?id=screenshots-desktop-video-recording--transcribed&viewMode=story`)
  const button = page.getByRole('button', { name: 'Transcribe' })
  await button.waitFor({ timeout: 25_000 })
  await page.waitForTimeout(1_500)
  await save(STATES.hovered / 1000)
  await button.hover()
  await page.waitForTimeout(400)
  await save((STATES.asked - STATES.hovered) / 1000)
  await button.click()
  await page.waitForTimeout(400)
  await save((STATES.transcribed - STATES.asked) / 1000)
  await page.evaluate(() => globalThis.dispatchEvent(new CustomEvent('story:transcribed')))
  await page.locator('.cm-time').first().waitFor()
  await page.waitForTimeout(700)
  await save((STATES.scrolled - STATES.transcribed) / 1000)
  await page.mouse.move(TAB.width / SCALE / 2, 400)
  let scrolled = 0
  for (let index = 1; index <= SCROLL_FRAMES; index += 1) {
    const share = index / SCROLL_FRAMES
    const to = Math.round(SCROLL_BY * share * share * (3 - 2 * share))
    await page.mouse.wheel(0, to - scrolled)
    scrolled = to
    await page.waitForTimeout(40)
    await save(1 / FPS)
  }
  await writeFile(join(folder, 'list.txt'), `ffconcat version 1.0\n${pictures.join('\n')}\n${pictures.at(-1)}\n`)
  execFileSync('ffmpeg', [
    ...['-v', 'error', '-y', '-ss', '0.2', '-i', recording, '-f', 'concat', '-safe', '0'],
    ...['-i', join(folder, 'list.txt'), '-filter_complex'],
    `[0:v]trim=end_frame=1,loop=-1:1,setpts=N/${FPS}/TB,fps=${FPS}[window];` +
      `[1:v]fps=${FPS},scale=out_color_matrix=bt601:out_range=tv,format=yuv420p,${SCREEN_COLOURS},tpad=stop_mode=clone:stop_duration=5[tab];` +
      `[window][tab]overlay=${TAB.x}:${TAB.y}[out]`,
    ...['-map', '[out]', '-t', String(STATES.end / 1000), '-c:v', 'libx264', '-crf', '14', '-g', '30'],
    // The recording has the colours of BT.601 and does not say so.
    ...['-pix_fmt', 'yuv420p', '-bsf:v', 'h264_metadata=matrix_coefficients=2', result],
  ])
} finally {
  await browser.close()
  await rm(folder, { recursive: true, force: true })
}
