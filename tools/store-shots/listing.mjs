/**
 * The App Store listing of Numen Notes: its texts and pictures in the fastlane folder, and what is wrong with them.
 */
import { readdir, readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { getFolder, STORES } from './stores.mjs'
import { root } from '../shared/modules.mjs'

/** The folder fastlane reads the texts of the App Store listing from, relative to the repository. */
export const TEXTS = 'apps/mobile/notes/fastlane/metadata/ios'

/** The localized texts and the most characters App Store Connect takes of each. */
const LIMITS = {
  name: 30,
  subtitle: 30,
  promotional_text: 170,
  description: 4000,
  keywords: 100,
  support_url: 255,
  marketing_url: 255,
  privacy_url: 255,
}

const ADDRESSES = ['support_url', 'marketing_url', 'privacy_url']
const SITE = 'https://numen.md'

/** App Review refuses a listing that names another phone system, shop or way to pay (guidelines 2.3.10 and 3.1.1). */
const FOREIGN_NAMES = [
  'Android',
  'Google',
  'Galaxy',
  'Samsung',
  'Huawei',
  'Amazon',
  'F-Droid',
  'Microsoft Store',
  'Paddle',
]

const MOST_PICTURES = 10

const isPageOfSite = (address) => URL.canParse(address) && new URL(address).origin === SITE

/** What is wrong with the texts of one locale, by the name of their file; empty when nothing is. */
export const getTextFaults = (texts) => {
  const faults = []
  for (const name of [...Object.keys(LIMITS), 'copyright']) {
    const text = (texts[name] ?? '').trim()
    if (text === '') {
      faults.push(`${name}: no text`)
      continue
    }
    const length = [...text].length
    if (length > LIMITS[name]) faults.push(`${name}: ${length} characters, at most ${LIMITS[name]}`)
    if (ADDRESSES.includes(name) && !isPageOfSite(text))
      faults.push(`${name}: not a page of ${SITE}`)
    const lower = text.toLowerCase()
    for (const foreign of FOREIGN_NAMES) {
      if (lower.includes(foreign.toLowerCase())) faults.push(`${name}: names ${foreign}`)
    }
  }
  return faults
}

/** What is wrong with the pictures of one locale; empty when nothing is. */
export const getScreenshotFaults = (pictures) => {
  const { canvas } = STORES['app-store']
  const width = canvas.width * canvas.scale
  const height = canvas.height * canvas.scale
  const faults = []
  if (pictures.length === 0 || pictures.length > MOST_PICTURES) {
    faults.push(`${pictures.length} screenshots, from 1 to ${MOST_PICTURES}`)
  }
  for (const picture of pictures) {
    if (picture.width !== width || picture.height !== height) {
      faults.push(
        `${picture.name}: ${picture.width} by ${picture.height}, not ${width} by ${height}`,
      )
    }
    if (picture.hasAlpha) faults.push(`${picture.name}: has transparency`)
  }
  return faults
}

/** The size and the transparency of a PNG, from its header. Throws when the bytes are not a PNG. */
export const readPicture = (name, bytes) => {
  if (bytes.toString('latin1', 1, 4) !== 'PNG' || bytes.toString('latin1', 12, 16) !== 'IHDR') {
    throw new Error(`${name} is not a PNG`)
  }
  const colorType = bytes[25]
  return {
    name,
    width: bytes.readUInt32BE(16),
    height: bytes.readUInt32BE(20),
    hasAlpha: colorType === 4 || colorType === 6,
  }
}

const readText = async (path) => {
  try {
    return await readFile(join(root, path), 'utf8')
  } catch (error) {
    if (error.code === 'ENOENT') return undefined
    throw error
  }
}

/** The texts of a locale by the name of their file, and its pictures in the order the listing shows them. */
export const readListing = async (locale) => {
  const texts = { copyright: await readText(`${TEXTS}/copyright.txt`) }
  for (const name of Object.keys(LIMITS)) {
    texts[name] = await readText(`${TEXTS}/${locale}/${name}.txt`)
  }
  const folder = join(root, getFolder(STORES['app-store'].listing, locale))
  const names = (await readdir(folder)).filter((name) => name.endsWith('.png')).sort()
  const pictures = await Promise.all(
    names.map(async (name) => readPicture(name, await readFile(join(folder, name)))),
  )
  return { texts, pictures }
}
