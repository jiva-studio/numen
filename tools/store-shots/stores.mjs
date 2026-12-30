/**
 * The stores the pictures are made for: the phone, the picture and the folders of each. It imports nothing, so the check
 * of the listing runs without the packages of the repository.
 */

/** The folder of a locale fastlane reads the Google Play listing from, relative to the repository. */
export const METADATA = 'apps/mobile/notes/fastlane/metadata/android/{locale}'

const NO_INSETS = { top: 0, bottom: 0 }

/**
 * What each store takes. `screen` is the phone a scene is drawn on and `canvas` the framed picture, both in CSS pixels
 * with the device pixels of one; `insets` are the parts of the screen the system draws over. `raw` holds the unframed
 * screens and `listing` is the folder fastlane reads the framed ones from, relative to the repository. `frame` is the
 * query the frame template is opened with.
 *
 * Google Play: a phone of 1080 by 2340 pixels in a picture of 1080 by 1920.
 * App Store: an iPhone of 1206 by 2622 pixels in a picture of 1320 by 2868, the size of the 6.9-inch iPhone.
 */
export const STORES = {
  'google-play': {
    screen: { width: 396, height: 858, scale: 30 / 11 },
    insets: NO_INSETS,
    canvas: { width: 360, height: 640, scale: 3 },
    raw: 'tools/store-shots/out/raw/google-play/{locale}',
    listing: `${METADATA}/images/phoneScreenshots`,
    frame: '',
    hasFeatureGraphic: true,
  },
  'app-store': {
    screen: { width: 402, height: 874, scale: 3 },
    insets: { top: 62, bottom: 34 },
    canvas: { width: 330, height: 717, scale: 4 },
    raw: 'tools/store-shots/out/raw/app-store/{locale}',
    listing: 'apps/mobile/notes/fastlane/screenshots/ios/{locale}',
    frame: '?app-store',
    hasFeatureGraphic: false,
  },
}

export const DEFAULT_STORE = 'google-play'

/** The folder of a pattern for one locale. */
export const getFolder = (pattern, locale) => pattern.replaceAll('{locale}', locale)
