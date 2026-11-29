/**
 * The `test` of the acceptance suite: the `test` of playwright-bdd that `bddgen` requires, and the
 * person driver, which ends the scenario by removing its world, the world's server and its window,
 * also when it failed; a worker that is killed leaves that to the helper of drivers/reaper.ts.
 */
import { test as bdd } from 'playwright-bdd'
import fs from 'node:fs'
import path from 'node:path'
import { Person } from '../drivers/person.js'
import { createVideoRecorder, isVideoOn } from './video.js'

export const test = bdd.extend<{ person: Person }>({
  person: async ({ page, viewport }, use, testInfo) => {
    const recorder = isVideoOn() ? createVideoRecorder(testInfo, viewport) : undefined
    const isStand = testInfo.tags.includes('@stand')
    const isLive = testInfo.tags.includes('@live')
    const person = new Person(page, viewport, recorder?.videoRecording, isLive)
    try {
      if (isStand) await person.sync.prepareStand()
      await use(person)
      if (isStand && testInfo.title.includes('folder') && testInfo.status !== testInfo.expectedStatus) {
        for (const computer of ['first', 'second'] as const) {
          try {
            const { world, vault } = person.computers.getPlace(computer, undefined)
            const store = path.join(world.getFolder(vault), '.numen', 'md.numen.tools.sync')
            const read = (file: string): unknown => {
              const target = path.join(store, file)
              return fs.existsSync(target) ? JSON.parse(fs.readFileSync(target, 'utf8')) as unknown : undefined
            }
            const records = read('files.json') as { files?: readonly { path: string; size: number }[] } | undefined
            const sightings = read('notes.json') as { notes?: Record<string, { hash?: string; size?: number }> } | undefined
            console.log('stand folder move state', JSON.stringify({
              computer, food: world.countFiles(vault, 'Food'), meals: world.countFiles(vault, 'Meals'),
              records: records?.files?.map(({ path, size }) => ({ path, size })),
              sightings: Object.entries(sightings?.notes ?? {}).map(([path, snapshot]) => ({ path, hasHash: Boolean(snapshot.hash), size: snapshot.size })),
              hasPending: read('pending-deletions.json') !== undefined,
            }))
          } catch {
            console.log('stand folder move state unavailable', computer)
          }
        }
      }
      const log = person.readServerLog()
      if (log !== undefined && testInfo.status !== testInfo.expectedStatus) {
        await testInfo.attach('server.log', { body: log, contentType: 'text/plain' })
      }
    } finally {
      try {
        await person.removeNotes()
      } finally {
        await recorder?.attachVideos()
      }
    }
  },
})
