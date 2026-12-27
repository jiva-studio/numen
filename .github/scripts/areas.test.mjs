// The end-to-end scope areas.sh prints for a push and for the schedule, with `git` and `gh` answering from the test.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'

const repoRoot = fileURLToPath(new URL('../..', import.meta.url))

/** The scope of an event: `files` are the ones a push changed, `jobs` the ones of the nightly run, null when there is none. */
const readScope = (event, { files = [], jobs = null } = {}) => {
  const directory = mkdtempSync(join(tmpdir(), 'numen-areas-'))
  try {
    const writeCommand = (name, body) =>
      writeFileSync(join(directory, name), `#!/usr/bin/env bash\n${body}\n`, { mode: 0o700 })
    writeFileSync(join(directory, 'files'), files.map((file) => `${file}\n`).join(''))
    writeFileSync(join(directory, 'jobs'), JSON.stringify({ jobs: jobs ?? [] }))
    writeCommand('git', `if [ "$1" = diff ]; then cat "${directory}/files"; fi`)
    writeCommand(
      'gh',
      `case "$*" in
        */nightly.yml/runs*) echo ${jobs ? '7' : ''} ;;
        */runs/7/jobs*) jq -c "\${@: -1}" "${directory}/jobs" ;;
        *) exit 1 ;;
      esac`,
    )
    const run = spawnSync('bash', ['.github/scripts/areas.sh'], {
      cwd: repoRoot,
      encoding: 'utf8',
      env: {
        PATH: `${directory}:${process.env.PATH}`,
        EVENT: event,
        BEFORE: 'a'.repeat(40),
        FILTERS: '{}',
        GITHUB_REPOSITORY: 'jiva-studio/numen',
        GITHUB_SHA: 'b'.repeat(40),
      },
    })
    assert.equal(run.status, 0, run.stderr)
    return /^e2e=(.*)$/m.exec(run.stdout)[1]
  } finally {
    rmSync(directory, { recursive: true, force: true })
  }
}

const NIGHTLY = [
  'Tests / Acceptance / Linux chromium 1/4',
  'Tests / Acceptance / Linux webkit 1/4',
  'Tests / End-to-End / chromium 1/1',
  'Tests / End-to-End / webkit 1/1',
  'Tests / End-to-End / Flashcards',
].map((name) => ({ name, conclusion: 'success' }))

describe('the end-to-end scope', () => {
  it('holds every scenario for a push that changes what the window is built from', () => {
    assert.equal(readScope('push', { files: ['plugins/todos/manifest.json'] }).split(' ').at(-1), 'acceptance')
    assert.equal(readScope('push', { files: ['features/editor/agent/ask-agent.feature'] }), 'acceptance')
    assert.equal(readScope('push', { files: ['libs/core/kernel/domain/note.go'] }), 'all')
  })

  it('is empty for a push that changes nothing the window is built from', () => {
    assert.equal(readScope('push', { files: ['docs/plan.md', 'apps/landing/src/pages/index.astro'] }), 'none')
  })

  it('leaves the schedule the tests the nightly did not run on the same commit', () => {
    assert.equal(readScope('schedule', { jobs: NIGHTLY }), 'none')
    assert.equal(readScope('schedule', { jobs: NIGHTLY.with(0, { ...NIGHTLY[0], conclusion: 'failure' }) }), 'none')
    assert.equal(readScope('schedule'), 'all')
    assert.equal(readScope('schedule', { jobs: NIGHTLY.slice(1) }), 'all')
    assert.equal(readScope('schedule', { jobs: NIGHTLY.with(1, { ...NIGHTLY[1], conclusion: null }) }), 'all')
    assert.equal(readScope('schedule', { jobs: NIGHTLY.with(2, { ...NIGHTLY[2], conclusion: 'cancelled' }) }), 'all')
  })

  it('is every test for a run by hand', () => {
    assert.equal(readScope('workflow_dispatch', { jobs: NIGHTLY }), 'all')
  })
})
