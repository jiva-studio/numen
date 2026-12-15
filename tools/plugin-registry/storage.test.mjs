/**
 * Tests for the upload order of a published folder and for looking up a served path.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { createPublishedCheck, orderUploads } from './storage.mjs'

test('a folder is uploaded with the files of its subfolders before those at its top', () => {
  const files = [
    '2026-12-15.json',
    'latest.json',
    'org.someone.word-count/screenshots/main-dark.webp',
    'org.someone.word-count/screenshots/main-light.webp',
  ]

  assert.deepEqual(orderUploads(files), [
    'org.someone.word-count/screenshots/main-dark.webp',
    'org.someone.word-count/screenshots/main-light.webp',
    '2026-12-15.json',
    'latest.json',
  ])
})

test('a served path is looked up with HEAD under the served root, and a 404 is not published', async () => {
  const requests = []
  const fetcher = async (url, init) => {
    requests.push([url, init.method])
    return new Response(null, { status: url.endsWith('gone.webp') ? 404 : 200 })
  }
  const isPublished = createPublishedCheck('https://dl.numen.md/', fetcher)

  assert.equal(await isPublished('plugins/registry/a/screenshots/main-light.webp'), true)
  assert.equal(await isPublished('plugins/registry/a/screenshots/gone.webp'), false)
  assert.deepEqual(requests, [
    ['https://dl.numen.md/plugins/registry/a/screenshots/main-light.webp', 'HEAD'],
    ['https://dl.numen.md/plugins/registry/a/screenshots/gone.webp', 'HEAD'],
  ])
})

test('a lookup that fails or is refused counts as published', async () => {
  const refused = createPublishedCheck(
    'https://dl.numen.md',
    async () => new Response(null, { status: 503 }),
  )
  const failed = createPublishedCheck('https://dl.numen.md', async () => {
    throw new Error('connection reset')
  })

  assert.equal(await refused('plugins/registry/a/screenshots/main-light.webp'), true)
  assert.equal(await failed('plugins/registry/a/screenshots/main-light.webp'), true)
})
