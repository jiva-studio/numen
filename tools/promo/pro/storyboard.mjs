/**
 * Renders one still of each scene of the video, in the state it settles in, into out/storyboard,
 * and a contact sheet of them all.
 *
 * Usage: node storyboard.mjs
 */
import { fileURLToPath } from 'node:url'
import { bundle } from '@remotion/bundler'
import { renderStill, selectComposition } from '@remotion/renderer'
import sharp from 'sharp'

const FPS = 60

/** The second of the video each still is taken at. */
const STILLS = [
  { file: '1-away', at: 4 },
  { file: '2-everywhere', at: 11 },
  { file: '3-ask', at: 22 },
  { file: '4-arrives-a-equal', at: 27, layout: 'equal' },
  { file: '4-arrives-b-window-first', at: 27, layout: 'windowFirst' },
  { file: '4-arrives-c-phone-first', at: 27, layout: 'phoneFirst' },
  { file: '5-answers', at: 32 },
  { file: '6-encrypted', at: 37 },
  { file: '7-end', at: 43 },
]

const getPath = (path) => fileURLToPath(new URL(path, import.meta.url))

const serveUrl = await bundle({ entryPoint: getPath('./src/index.ts') })
for (const { file, at, layout = 'equal' } of STILLS) {
  const inputProps = { layout }
  const composition = await selectComposition({ serveUrl, id: 'NumenProPromo', inputProps })
  await renderStill({
    serveUrl,
    composition,
    inputProps,
    frame: at * FPS,
    output: getPath(`./out/storyboard/${file}.png`),
    imageFormat: 'png',
    overwrite: true,
  })
  process.stdout.write(`${file}\n`)
}

const COLUMNS = 3
const CELL = { width: 960, height: 540, label: 56, gap: 24 }
const rows = Math.ceil(STILLS.length / COLUMNS)
const cells = STILLS.map(({ file }, index) => ({
  file,
  left: CELL.gap + (index % COLUMNS) * (CELL.width + CELL.gap),
  top: CELL.gap + Math.floor(index / COLUMNS) * (CELL.height + CELL.label + CELL.gap),
}))
const sheet = {
  width: COLUMNS * (CELL.width + CELL.gap) + CELL.gap,
  height: rows * (CELL.height + CELL.label + CELL.gap) + CELL.gap,
}
const labels = cells
  .map(({ file, left, top }) => `<text x="${left}" y="${top + CELL.height + 40}">${file}</text>`)
  .join('')
await sharp({ create: { ...sheet, channels: 3, background: '#ffffff' } })
  .composite([
    ...(await Promise.all(
      cells.map(async ({ file, left, top }) => ({
        input: await sharp(getPath(`./out/storyboard/${file}.png`))
          .resize(CELL.width, CELL.height)
          .toBuffer(),
        left,
        top,
      })),
    )),
    {
      input: Buffer.from(
        `<svg xmlns="http://www.w3.org/2000/svg" width="${sheet.width}" height="${sheet.height}" font-family="Helvetica" font-size="28" fill="#221E1B">${labels}</svg>`,
      ),
      left: 0,
      top: 0,
    },
  ])
  .png()
  .toFile(getPath('./out/storyboard/contact-sheet.png'))
