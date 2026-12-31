// The iOS build in ci.yml and nightly.yml: the jobs that wait for it.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { load } from 'js-yaml'

const readJobs = (file) => load(readFileSync(new URL(`../workflows/${file}`, import.meta.url), 'utf8')).jobs
const findBuild = (jobs) => Object.entries(jobs).find(([, { uses }]) => uses === './.github/workflows/notes-ios.yml') ?? []

const jobs = readJobs('ci.yml')
const [name] = findBuild(jobs)

describe('the iOS build of CI', () => {
  it('fails the required check when it fails', () => {
    assert.ok(jobs.ci.needs.includes(name), 'the job CI does not wait for the iOS build')
  })
})

describe('the iOS build of the nightly', () => {
  const nightly = readJobs('nightly.yml')
  const [nightlyName] = findBuild(nightly)

  it('is reported when it fails', () => {
    assert.ok(nightly.notify.needs.includes(nightlyName))
  })
})
