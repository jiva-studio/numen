/**
 * Checks the App Store listing before it is sent, and exits with 1 when something is wrong with it.
 *
 * Usage: node tools/store-shots/checkListing.mjs
 */
import { readdir } from 'node:fs/promises'
import { join } from 'node:path'
import { getScreenshotFaults, getTextFaults, readListing, TEXTS } from './listing.mjs'
import { root } from '../shared/modules.mjs'

const entries = await readdir(join(root, TEXTS), { withFileTypes: true })
const locales = entries.filter((entry) => entry.isDirectory()).map(({ name }) => name)
const faults = locales.length === 0 ? ['no locale'] : []
for (const locale of locales) {
  const { texts, pictures } = await readListing(locale)
  for (const fault of [...getTextFaults(texts), ...getScreenshotFaults(pictures)]) {
    faults.push(`${locale}: ${fault}`)
  }
}
if (faults.length > 0) {
  process.stderr.write(`store-shots: ${faults.join('\n')}\n`)
  process.exit(1)
}
process.stdout.write(`store-shots: the App Store listing is complete in ${locales.join(', ')}\n`)
