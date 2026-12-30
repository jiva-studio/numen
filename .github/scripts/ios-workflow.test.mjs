// The iOS build in ci.yml: the job that calls it and the check that waits for it.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { load } from 'js-yaml'

const { jobs } = load(readFileSync(new URL('../workflows/ci.yml', import.meta.url), 'utf8'))
const [name, job] = Object.entries(jobs).find(([, { uses }]) => uses === './.github/workflows/notes-ios.yml') ?? []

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
