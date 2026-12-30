// The iOS build in ci.yml and nightly.yml: the jobs that call it and the jobs that wait for it.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { load } from 'js-yaml'

const readJobs = (file) => load(readFileSync(new URL(`../workflows/${file}`, import.meta.url), 'utf8')).jobs
const findBuild = (jobs) => Object.entries(jobs).find(([, { uses }]) => uses === './.github/workflows/notes-ios.yml') ?? []

const jobs = readJobs('ci.yml')
const [name, job] = findBuild(jobs)

describe('the iOS build of CI', () => {
  it('runs for the area mobile_ios', () => {
    assert.ok(job, 'no job of ci.yml calls notes-ios.yml')
    assert.ok([job.needs].flat().includes('changes'))
    assert.match(JSON.stringify(job), /outputs\.areas\)\.mobile_ios\b/)
  })

  it('fails the required check when it fails', () => {
    assert.ok(jobs.ci.needs.includes(name), 'the job CI does not wait for the iOS build')
  })
})

describe('the iOS build of the nightly', () => {
  const nightly = readJobs('nightly.yml')
  const [nightlyName, nightlyJob] = findBuild(nightly)

  it('runs when the mobile app changed since the latest upload', () => {
    assert.ok(nightlyJob, 'no job of nightly.yml calls notes-ios.yml')
    assert.match(nightlyJob.if, /needs\.changes\.outputs\.mobile == 'true'/)
    assert.equal(nightlyJob.with.mobile_ios, true)
  })

  it('is reported when it fails', () => {
    assert.ok(nightly.notify.needs.includes(nightlyName))
  })
})
