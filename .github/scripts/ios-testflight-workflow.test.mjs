// The TestFlight workflow: what starts it, where its secrets go, which commit it takes and how it names the build.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { load } from 'js-yaml'

const WORKFLOWS = new URL('../workflows/', import.meta.url)
const NAME_BUILD = fileURLToPath(new URL('./name-mobile-build.sh', import.meta.url))
const HEAD = 'a'.repeat(40)
const OLDER = 'b'.repeat(40)

function readWorkflow(name) {
  return load(readFileSync(new URL(name, WORKFLOWS), 'utf8'))
}

const workflow = readWorkflow('notes-ios-testflight.yml')
const build = readWorkflow('notes-ios.yml')
const jobs = Object.entries(workflow.jobs)
const uploadJob = workflow.jobs.testflight
const isSecret = (value) => JSON.stringify(value ?? null).includes('secrets.')

function getStep(job, name) {
  const step = workflow.jobs[job]?.steps.find((one) => one.name === name)
  assert.ok(step, `job ${job} has no step "${name}"`)
  return step
}

function readOutputs(text) {
  return Object.fromEntries(
    text
      .trim()
      .split('\n')
      .map((line) => line.split('=')),
  )
}

// Runs the step that picks the commit, with GitHub answering `status` for the comparison.
function pickCommit({ commit, status, sha }) {
  const directory = mkdtempSync(join(tmpdir(), 'numen-testflight-'))
  try {
    writeFileSync(join(directory, 'gh'), `#!/bin/sh\necho "${status} ${sha}"\n`)
    chmodSync(join(directory, 'gh'), 0o755)
    writeFileSync(join(directory, 'outputs'), '')
    const run = spawnSync(
      'bash',
      ['--noprofile', '--norc', '-c', getStep('source', 'Pick the commit').run],
      {
        encoding: 'utf8',
        env: {
          PATH: `${directory}:${process.env.PATH}`,
          GITHUB_OUTPUT: join(directory, 'outputs'),
          GITHUB_REPOSITORY: 'jiva-studio/numen',
          GITHUB_SHA: HEAD,
          COMMIT: commit,
        },
      },
    )
    return { status: run.status, outputs: readFileSync(join(directory, 'outputs'), 'utf8').trim() }
  } finally {
    rmSync(directory, { recursive: true, force: true })
  }
}

function nameBuild(env) {
  const run = spawnSync('bash', [NAME_BUILD], {
    encoding: 'utf8',
    env: { PATH: process.env.PATH, ...env },
  })
  assert.equal(run.status, 0, run.stderr)
  return readOutputs(run.stdout)
}

describe('the TestFlight workflow', () => {
  it('starts only by hand', () => {
    assert.deepEqual(Object.keys(workflow.on), ['workflow_dispatch'])
    for (const file of readdirSync(WORKFLOWS)) {
      assert.ok(
        !readFileSync(new URL(file, WORKFLOWS), 'utf8').includes(
          'uses: ./.github/workflows/notes-ios-testflight.yml',
        ),
        file,
      )
    }
  })

  it('gives the secrets to the steps that sign and upload, and to nothing else', () => {
    assert.ok(!isSecret(workflow.env))
    for (const [name, job] of jobs) {
      const { steps = [], ...rest } = job
      assert.ok(!isSecret(rest), name)
      const holders = steps.filter(isSecret).map((step) => step.name)
      assert.deepEqual(
        holders,
        name === 'testflight'
          ? [
              'Import the certificate and the profile',
              'Sign the app',
              'Upload the app to TestFlight',
            ]
          : [],
        name,
      )
      for (const step of steps.filter(isSecret))
        assert.ok(!isSecret(step.run) && !isSecret(step.with), step.name)
    }
  })

  it('runs no code of the chosen commit beside the secrets', () => {
    const checkouts = uploadJob.steps.filter(({ uses }) => uses?.startsWith('actions/checkout@'))
    assert.equal(checkouts.length, 1)
    assert.equal(checkouts[0].with.ref, undefined)
  })

  it('removes the keychain and the profile after a failure too', () => {
    const last = uploadJob.steps.at(-1)
    assert.equal(last.if, 'always()')
    assert.match(last.run, /security delete-keychain/)
    assert.match(last.run, /mobileprovision/)
  })

  it('builds the page and the libraries with notes-ios.yml, for a device', () => {
    const job = workflow.jobs.build
    assert.equal(job.uses, './.github/workflows/notes-ios.yml')
    assert.equal(job.with.targets, 'ios/arm64')
    assert.equal(job.with.test, false)
    for (const input of Object.keys(job.with))
      assert.ok(input in build.on.workflow_call.inputs, input)
  })

  it('does one upload at a time', () => {
    assert.equal(workflow.concurrency['cancel-in-progress'], false)
  })

  it('sends the build to TestFlight and to nobody outside the team', () => {
    const fastfile = readFileSync(
      new URL('../../apps/mobile/notes/fastlane/Fastfile', import.meta.url),
      'utf8',
    )
    const ios = fastfile.slice(fastfile.indexOf('platform :ios do'))
    const [, lane] = getStep('testflight', 'Upload the app to TestFlight').run.match(
      /fastlane ios (\w+)/,
    )
    assert.ok(ios.includes(`lane :${lane} do`), `the Fastfile has no lane ${lane}`)
    const body = ios.slice(ios.indexOf(`lane :${lane} do`)).split('\n  end\n')[0]
    assert.match(body, /upload_to_testflight\(/)
    assert.match(body, /skip_submission: true/)
    assert.match(body, /distribute_external: false/)
    assert.doesNotMatch(body, /upload_to_app_store|deliver|submit_for_review|groups:|changelog:/)
  })
})

describe('the commit of a TestFlight build', () => {
  it('is the head of the branch when none is given', () => {
    assert.deepEqual(pickCommit({ commit: '', status: 'identical', sha: HEAD }), {
      status: 0,
      outputs: `sha=${HEAD}`,
    })
  })

  it('is an older commit of the branch', () => {
    assert.deepEqual(pickCommit({ commit: OLDER.slice(0, 9), status: 'ahead', sha: OLDER }), {
      status: 0,
      outputs: `sha=${OLDER}`,
    })
  })

  it('is refused when the branch does not hold it', () => {
    for (const status of ['diverged', 'behind']) {
      assert.deepEqual(
        pickCommit({ commit: OLDER, status, sha: OLDER }),
        { status: 1, outputs: '' },
        status,
      )
    }
  })

  it('is refused when it is not a hash', () => {
    assert.deepEqual(pickCommit({ commit: 'main', status: 'identical', sha: HEAD }), {
      status: 1,
      outputs: '',
    })
  })
})

describe('the name of a mobile build', () => {
  it('is the month and the number of the run', () => {
    const now = new Date()
    assert.equal(nameBuild({ RUN: '7' }).name, `${now.getUTCFullYear()}.${now.getUTCMonth() + 1}.7`)
  })

  it('is the given name when there is one', () => {
    assert.equal(
      nameBuild({ RUN: '7', VERSION_NAME: '2026.12.1-nightly.2430' }).name,
      '2026.12.1-nightly.2430',
    )
  })

  it('has the minutes since 2026 as its code', () => {
    const minutes = Math.floor((Date.now() - Date.UTC(2026, 0, 1)) / 60000)
    const code = Number(nameBuild({ RUN: '7' }).code)
    assert.ok(code >= minutes && code <= minutes + 1, String(code))
  })

  it('is taken from one script by Android and iOS', () => {
    for (const file of ['notes-android-google-play.yml', 'notes-ios-testflight.yml']) {
      assert.match(
        readFileSync(new URL(file, WORKFLOWS), 'utf8'),
        /\.github\/scripts\/name-mobile-build\.sh/,
        file,
      )
    }
  })
})

describe('the iOS build', () => {
  it('keeps the speech library of each target apart', () => {
    const cache = build.jobs.libraries.steps.find(({ id }) => id === 'speech')
    assert.match(cache.with.key, /inputs\.targets/)
  })

  it('checks out the commit it is given in every job', () => {
    for (const [name, job] of Object.entries(build.jobs)) {
      const checkout = job.steps.find(({ uses }) => uses?.startsWith('actions/checkout@'))
      assert.equal(checkout.with.ref, '${{ inputs.ref }}', name)
    }
  })

  it('tests the app in the simulator unless it is told not to', () => {
    assert.equal(build.on.workflow_call.inputs.test.default, true)
    assert.equal(build.on.workflow_call.inputs.targets.default, 'iossimulator/arm64')
    assert.equal(build.jobs.app.if, 'inputs.test')
  })
})
