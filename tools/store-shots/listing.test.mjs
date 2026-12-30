/**
 * What the check of the App Store listing refuses, and that the committed listing passes it.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { getScreenshotFaults, getTextFaults, readListing, readPicture } from './listing.mjs'
import { getFileName, readScenes } from './scenes.mjs'

const TEXTS = {
  name: 'Numen Notes',
  subtitle: 'Linked Markdown notes',
  promotional_text: 'Notes on your phone.',
  description: 'Notes. Terms: https://numen.md/terms/ Privacy: https://numen.md/privacy/',
  keywords: 'markdown,notes',
  support_url: 'https://numen.md/support/',
  marketing_url: 'https://numen.md/',
  privacy_url: 'https://numen.md/privacy/',
  copyright: '2026 Jiva Studio',
}

const PICTURE = { name: '01-plex.png', width: 1320, height: 2868, hasAlpha: false }

const createPng = (width, height, colorType) => {
  const png = Buffer.alloc(33)
  png.write('\x89PNG\r\n\x1a\n', 'latin1')
  png.write('IHDR', 12, 'latin1')
  png.writeUInt32BE(width, 16)
  png.writeUInt32BE(height, 20)
  png[25] = colorType
  return png
}

test('a listing with every text within its limit has no faults', () => {
  assert.deepEqual(getTextFaults(TEXTS), [])
})

test('the text check refuses a missing text and one longer than App Store Connect takes', () => {
  const limits = { name: 30, subtitle: 30, promotional_text: 170, description: 4000, keywords: 100 }
  for (const [name, limit] of Object.entries(limits)) {
    const longest = 'x'.repeat(limit)
    assert.deepEqual(getTextFaults({ ...TEXTS, [name]: longest }), [], name)
    assert.deepEqual(getTextFaults({ ...TEXTS, [name]: `${longest}x` }), [
      `${name}: ${limit + 1} characters, at most ${limit}`,
    ])
  }
  assert.deepEqual(getTextFaults({ ...TEXTS, subtitle: ' \n' }), ['subtitle: no text'])
  assert.deepEqual(getTextFaults({ ...TEXTS, copyright: undefined }), ['copyright: no text'])
})

test('the text check refuses the name of another shop or phone system', () => {
  for (const [text, name] of [
    ['Also on Android.', 'Android'],
    ['Get it on google play.', 'Google'],
    ['Paid with Paddle.', 'Paddle'],
  ]) {
    assert.deepEqual(getTextFaults({ ...TEXTS, description: text }), [`description: names ${name}`])
  }
})

test('the text check refuses an address that is not a page of numen.md', () => {
  assert.deepEqual(getTextFaults({ ...TEXTS, support_url: 'http://numen.md/support/' }), [
    'support_url: not a page of https://numen.md',
  ])
  assert.deepEqual(getTextFaults({ ...TEXTS, privacy_url: 'https://numen.md.example/privacy' }), [
    'privacy_url: not a page of https://numen.md',
  ])
})

test('the picture check refuses another size, transparency, no picture and more than ten', () => {
  assert.deepEqual(getScreenshotFaults([PICTURE]), [])
  assert.deepEqual(getScreenshotFaults([{ ...PICTURE, width: 1080, height: 1920 }]), [
    '01-plex.png: 1080 by 1920, not 1320 by 2868',
  ])
  assert.deepEqual(getScreenshotFaults([{ ...PICTURE, hasAlpha: true }]), [
    '01-plex.png: has transparency',
  ])
  assert.deepEqual(getScreenshotFaults([]), ['0 screenshots, from 1 to 10'])
  assert.deepEqual(getScreenshotFaults(Array(11).fill(PICTURE)), ['11 screenshots, from 1 to 10'])
})

test('the size and the transparency of a picture are read from its header', () => {
  assert.deepEqual(readPicture('a.png', createPng(1320, 2868, 2)), { ...PICTURE, name: 'a.png' })
  assert.equal(readPicture('a.png', createPng(1320, 2868, 6)).hasAlpha, true)
  assert.throws(() => readPicture('a.png', Buffer.from('GIF89a')), /a\.png is not a PNG/)
})

test('the committed listing passes the check and has a picture of every scene', async () => {
  const { texts, pictures } = await readListing('en-US')
  assert.deepEqual(getTextFaults(texts), [])
  assert.deepEqual(getScreenshotFaults(pictures), [])
  const { scenes } = await readScenes()
  assert.deepEqual(
    pictures.map(({ name }) => name),
    scenes.map((scene, index) => getFileName(index, scene)),
  )
})

test('no caption or badge of the pictures names another shop or phone system', async () => {
  const { captions, badges } = await readScenes()
  const written = JSON.stringify([captions, badges])
  assert.deepEqual(
    getTextFaults({ ...TEXTS, promotional_text: written }).filter((fault) => /names/.test(fault)),
    [],
  )
})
