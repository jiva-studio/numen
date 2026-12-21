// `npm run assets` runs this after @capacitor/assets, which insets both adaptive-icon layers by 16.7%. A launcher moves
// the background layer for its motion effects, so an inset background shows an unpainted strip inside the mask; the
// background is drawn full-bleed.
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const DIR = fileURLToPath(new URL('../../android/app/src/main/res/mipmap-anydpi-v26/', import.meta.url))
const INSET_BACKGROUND = /<background>\s*<inset android:drawable="([^"]+)"[^>]*\/>\s*<\/background>/

for (const name of ['ic_launcher.xml', 'ic_launcher_round.xml']) {
  const path = DIR + name
  const xml = readFileSync(path, 'utf8')
  if (!INSET_BACKGROUND.test(xml)) {
    throw new Error(`${path} holds no inset background`)
  }
  writeFileSync(path, xml.replace(INSET_BACKGROUND, '<background android:drawable="$1" />'))
}
