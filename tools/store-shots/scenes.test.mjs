/**
 * The file names and folders of the listing pictures, and what the scene check refuses.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { getFaults, getFileName, getFolder, getStaleFiles, LISTING, readScenes } from './scenes.mjs'

const PLEX = { name: 'plex', story: 'screenshots-phone-google-play-home-screen--a-note-in-plex', book: 'phoneScreens' }
const NOTES = { name: 'notes', story: 'screenshots-phone-google-play-home-screen--the-notes', book: 'phoneScreens' }

test('a scene file is named by its place in the listing and its name', () => {
  assert.equal(getFileName(0, PLEX), '01-plex.png')
  assert.equal(getFileName(11, NOTES), '12-notes.png')
})

test('the listing folder of a locale is the fastlane folder of its phone screenshots', () => {
  assert.equal(
    getFolder(LISTING, 'de-DE'),
    'apps/mobile/notes/fastlane/metadata/android/de-DE/images/phoneScreenshots',
  )
})

test('scenes with a caption each in the locale have no faults', () => {
  const captions = {
    plex: { 'en-US': 'See how your\nnotes connect' },
    notes: { 'en-US': 'Your notes in\nplain Markdown' },
  }
  assert.deepEqual(getFaults([PLEX, NOTES], captions, 'en-US'), [])
})

test('the scene check refuses a missing caption, a caption without a scene and a repeated name', () => {
  const captions = {
    plex: { 'en-US': 'See how your\nnotes connect' },
    notes: { 'de-DE': 'Notizen in\nreinem Markdown' },
    chat: { 'en-US': 'Ask questions\nabout your notes' },
  }
  assert.deepEqual(getFaults([PLEX, NOTES, PLEX], captions, 'en-US'), [
    'scene notes: no caption in en-US',
    'scene plex: named twice',
    'caption chat: no scene of that name',
  ])
})

test('the scene check refuses an unknown key, an unknown Storybook and a bad name', () => {
  const scene = {
    name: 'Plex View',
    story: 'screenshots-phone-google-play-home-screen--a-note-in-plex',
    book: 'phone-app',
    over: 'x',
    theme: 'sepia',
  }
  const captions = { 'Plex View': { 'en-US': 'See how your\nnotes connect' } }
  assert.deepEqual(getFaults([scene], captions, 'en-US'), [
    'scene Plex View: unknown key over',
    'scene "Plex View": the name is not lower-case words joined by dashes',
    'scene Plex View: unknown Storybook phone-app',
    'scene Plex View: unknown theme sepia',
  ])
})

test('the scene check refuses a caption of one line, of two or seven words, or of more than 30 characters', () => {
  const scenes = ['one', 'few', 'many', 'long'].map((name) => ({ ...PLEX, name }))
  const captions = {
    one: { 'en-US': 'See how your notes connect' },
    few: { 'en-US': 'Notes\nconnect' },
    many: { 'en-US': 'See how all\nof my notes go' },
    long: { 'en-US': 'Understand connections\nbetween notes' },
  }
  assert.deepEqual(getFaults(scenes, captions, 'en-US'), [
    'scene one: the caption in en-US is not two lines',
    'scene few: the caption in en-US has 2 words',
    'scene many: the caption in en-US has 7 words',
    'scene long: the caption in en-US has 36 characters',
  ])
})

test('a picture no scene writes is stale; other files are kept', () => {
  assert.deepEqual(getStaleFiles(['01-plex.png', '02-old.png', '.gitkeep'], ['01-plex.png']), [
    '02-old.png',
  ])
})

test('the committed scenes have a caption each in en-US', async () => {
  const { scenes, captions } = await readScenes()
  assert.deepEqual(getFaults(scenes, captions, 'en-US'), [])
})
