/**
 * The scenes of the Google Play listing: the story each is taken from, the caption it is framed
 * under in each locale, and the folders the raw and the framed pictures are written into.
 *
 * `scenes.json` lists the scenes in the order the listing shows them, each in the light theme unless
 * it names another; `captions.json` holds the caption of each scene by locale, its words to stress between
 * asterisks; `badges.json` holds the badges beside the phone of a scene, each with its text by locale.
 */
import { readFile } from 'node:fs/promises'
import { BOOKS } from '../ci-stories/stories.mjs'

/** The folder of a locale fastlane reads the listing from, relative to the repository. */
export const METADATA = 'apps/mobile/notes/fastlane/metadata/android/{locale}'

/** The folder fastlane reads the phone screenshots of a locale from. */
export const LISTING = `${METADATA}/images/phoneScreenshots`

/** The feature graphic of a locale, which shows the title and the short description of its listing. */
export const FEATURE_GRAPHIC = `${METADATA}/images/featureGraphic.png`

/** The listing texts the feature graphic shows, in the folder of the locale. */
export const TITLE_FILE = 'title.txt'
export const SHORT_DESCRIPTION_FILE = 'short_description.txt'

/** The folder the unframed screens of a locale are written into, relative to the repository. */
export const RAW = 'tools/store-shots/out/raw/{locale}'

export const DEFAULT_LOCALE = 'en-US'

/** The phone a scene is drawn on: 396 by 858 CSS pixels, 9 by 19.5, at 30/11 device pixels, 1080 by 2340. */
export const SCREEN = { width: 396, height: 858, scale: 30 / 11 }

/** The framed picture: 360 by 640 CSS pixels at 3 device pixels, 1080 by 1920. */
export const CANVAS = { width: 360, height: 640, scale: 3 }

/** The feature graphic: 512 by 250 CSS pixels at 2 device pixels, 1024 by 500. */
export const FEATURE = { width: 512, height: 250, scale: 2 }

const KEYS = new Set(['name', 'story', 'book', 'theme'])
const THEMES = new Set(['light', 'dark'])

/** A caption reads as two lines, split at its one line break, of three to six words and at most 30 characters in all. */
const CAPTION = { words: { least: 3, most: 6 }, characters: 30 }

const getCaptionFaults = (marked) => {
  const caption = marked.replaceAll('*', '')
  const lines = caption.split('\n')
  const words = caption.split(/\s+/u).filter(Boolean)
  return [
    lines.length !== 2 || lines.some((line) => line.trim() === '') ? 'is not two lines' : '',
    words.length < CAPTION.words.least || words.length > CAPTION.words.most
      ? `has ${words.length} words`
      : '',
    words.join(' ').length > CAPTION.characters ? `has ${words.join(' ').length} characters` : '',
  ].filter(Boolean)
}

const NAME = /^[a-z0-9]+(-[a-z0-9]+)*$/

/** The folder of a pattern for one locale. */
export const getFolder = (pattern, locale) => pattern.replaceAll('{locale}', locale)

/** The file a scene is written to: its place in the listing, counted from 01, then its name. */
export const getFileName = (index, scene) =>
  `${String(index + 1).padStart(2, '0')}-${scene.name}.png`

/** What is wrong with the scenes and their captions in one locale; empty when nothing is. */
export const getFaults = (scenes, captions, locale) => {
  const faults = []
  const names = new Set()
  for (const scene of scenes) {
    for (const key of Object.keys(scene)) {
      if (!KEYS.has(key)) faults.push(`scene ${scene.name}: unknown key ${key}`)
    }
    if (typeof scene.name !== 'string' || !NAME.test(scene.name)) {
      faults.push(
        `scene ${JSON.stringify(scene.name)}: the name is not lower-case words joined by dashes`,
      )
    }
    if (names.has(scene.name)) faults.push(`scene ${scene.name}: named twice`)
    names.add(scene.name)
    if (typeof scene.story !== 'string' || scene.story === '') {
      faults.push(`scene ${scene.name}: no story`)
    }
    if (!(scene.book in BOOKS)) faults.push(`scene ${scene.name}: unknown Storybook ${scene.book}`)
    const caption = captions[scene.name]?.[locale]
    if (scene.theme !== undefined && !THEMES.has(scene.theme)) {
      faults.push(`scene ${scene.name}: unknown theme ${scene.theme}`)
    }
    if (typeof caption !== 'string' || caption.trim() === '') {
      faults.push(`scene ${scene.name}: no caption in ${locale}`)
    } else {
      for (const fault of getCaptionFaults(caption)) {
        faults.push(`scene ${scene.name}: the caption in ${locale} ${fault}`)
      }
    }
  }
  for (const name of Object.keys(captions)) {
    if (!names.has(name)) faults.push(`caption ${name}: no scene of that name`)
  }
  return faults
}

const SIDES = new Set(['left', 'right'])

/** What is wrong with the badges of the scenes in one locale; empty when nothing is. */
export const getBadgeFaults = (scenes, badges, locale) => {
  const names = new Set(scenes.map((scene) => scene.name))
  const faults = []
  for (const [name, list] of Object.entries(badges)) {
    if (!names.has(name)) faults.push(`badges ${name}: no scene of that name`)
    for (const badge of list) {
      if (!SIDES.has(badge.side)) faults.push(`badges ${name}: unknown side ${badge.side}`)
      if (typeof badge.top !== 'number' || badge.top < 0 || badge.top > 1) {
        faults.push(`badges ${name}: top is not between 0 and 1`)
      }
      if (typeof badge.text?.[locale] !== 'string' || badge.text[locale].trim() === '') {
        faults.push(`badges ${name}: no text in ${locale}`)
      }
      if (typeof badge.emoji !== 'string' || badge.emoji === '') faults.push(`badges ${name}: no emoji`)
      if (badge.sub !== undefined && (typeof badge.sub[locale] !== 'string' || badge.sub[locale].trim() === '')) {
        faults.push(`badges ${name}: a second line without a text in ${locale}`)
      }
    }
  }
  return faults
}

/** The pictures of a listing folder that no scene writes. */
export const getStaleFiles = (present, expected) =>
  present.filter((name) => name.endsWith('.png') && !expected.includes(name))

/** The scenes in listing order, the captions by scene and locale, and the badges by scene. */
export const readScenes = async () => {
  const [scenes, captions, badges] = await Promise.all(
    ['scenes.json', 'captions.json', 'badges.json'].map(async (name) =>
      JSON.parse(await readFile(new URL(name, import.meta.url), 'utf8')),
    ),
  )
  return { scenes, captions, badges }
}
