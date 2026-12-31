import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { load } from 'js-yaml'

function readWorkflow(name) {
  return load(readFileSync(new URL('../workflows/' + name + '.yml', import.meta.url), 'utf8'))
}

test('nightly release requires success from offline acceptance, E2E, live and stand', () => {
  const { jobs, on } = readWorkflow('reports')
  const condition = readWorkflow('nightly').jobs.release.if
  for (const [result, job] of Object.entries({ linux: 'acceptance', e2e: 'e2e', live: 'live-sync', stand: 'stand' })) {
    assert.match(condition, new RegExp("&& needs\\.tests\\.outputs\\." + result + " == 'success'"))
    assert.equal(on.workflow_call.outputs[result].value, '${{ jobs.summary.outputs.' + result + ' }}')
    assert.equal(jobs.summary.outputs[result], '${{ needs.' + job + '.result }}')
  }
})

test('the stand runs the tests that need a stack of their own once, by the names the shared run skipped', (context) => {
  const directory = mkdtempSync(join(tmpdir(), 'numen-own-stack-'))
  context.after(() => rmSync(directory, { recursive: true, force: true }))
  const skip = '    ownstack.go:58: no own sync stack: set NUMEN_SYNC_OWN_STACK_URL to the stand control API\n'
  const events = [
    { Action: 'output', Package: 'numen/pull', Test: 'TestPullAfterARestore', Output: skip },
    { Action: 'skip', Package: 'numen/pull', Test: 'TestPullAfterARestore' },
    { Action: 'output', Package: 'numen/share', Test: 'TestShare/after_a_restore', Output: skip },
    { Action: 'output', Package: 'numen/share', Test: 'TestShare/before_a_restore', Output: skip },
    { Action: 'output', Package: 'numen/share', Test: 'TestOther', Output: '    a_test.go:1: no database\n' },
    { Action: 'pass', Package: 'numen/share', Test: 'TestInvite' },
  ]
  writeFileSync(join(directory, 'events'), events.map((event) => JSON.stringify(event)).join('\n'))
  writeFileSync(join(directory, 'go'), `#!/usr/bin/env bash\ncat "${directory}/events"\n`, { mode: 0o700 })
  const list = join(directory, 'own-stack-tests.tsv')
  const run = spawnSync('bash', ['.github/scripts/live-go-tests.sh', 'label', './...'], {
    cwd: fileURLToPath(new URL('../..', import.meta.url)),
    encoding: 'utf8',
    env: { PATH: directory + ':' + process.env.PATH, RUNNER_TEMP: directory, OWN_STACK_TESTS: list },
  })
  assert.equal(run.status, 0, run.stderr)
  assert.equal(readFileSync(list, 'utf8'), 'numen/pull\tTestPullAfterARestore\nnumen/share\tTestShare\n')

  const support = new URL('../../plugins/numen-sync/backend/testsupport/ownstacktest/ownstack.go', import.meta.url)
  assert.match(readFileSync(support, 'utf8'), /t\.Skip\("no own sync stack: set " \+ Env \+/u)
})

test('the live runner works without stand settings', (context) => {
  const directory = mkdtempSync(join(tmpdir(), 'numen-live-runner-'))
  context.after(() => rmSync(directory, { recursive: true, force: true }))
  writeFileSync(join(directory, 'make'), '#!/usr/bin/env bash\nexit 92\n', { mode: 0o700 })
  writeFileSync(join(directory, 'npm'), '#!/usr/bin/env bash\nprintf "%s\\n" "$@"\n', { mode: 0o700 })
  const script = fileURLToPath(new URL('run-real-acceptance.sh', import.meta.url))
  const run = spawnSync('bash', [script, 'acceptance:live'], {
    encoding: 'utf8',
    env: {
      PATH: directory + ':' + process.env.PATH,
      FEATURES: '',
      GITHUB_WORKSPACE: directory,
      PLAYWRIGHT_JSON_OUTPUT_NAME: join(directory, 'result.json'),
    },
  })
  assert.equal(run.status, 0, run.stderr)
  assert.match(run.stdout, /^run\nacceptance:live\n/u)
})

test('stand plans one shard for named features', () => {
  const { jobs } = readWorkflow('stand')
  const step = jobs.plan.steps.find((one) => one.id === 'matrix')
  const plan = (features) => {
    const directory = mkdtempSync(join(tmpdir(), 'numen-stand-plan-'))
    try {
      const output = join(directory, 'output')
      const run = spawnSync('bash', ['-eo', 'pipefail', '-c', step.run], {
        encoding: 'utf8',
        env: { ...process.env, FEATURES: features, GITHUB_OUTPUT: output },
      })
      assert.equal(run.status, 0, run.stderr)
      return JSON.parse(readFileSync(output, 'utf8').replace(/^matrix=/u, '')).include
    } finally {
      rmSync(directory, { recursive: true, force: true })
    }
  }
  const all = plan('')
  assert.ok(all.length > 1)
  assert.deepEqual(all.map((one) => one.shard), all.map((_, index) => index + 1))
  assert.ok(all.every((one) => one.shards === all.length))
  assert.deepEqual(plan('features/editor/sync/sign-in.feature'), [{ shard: 1, shards: 1 }])
})

test('the real acceptance runner passes extra arguments and names the failed scenarios', (context) => {
  const directory = mkdtempSync(join(tmpdir(), 'numen-stand-runner-'))
  context.after(() => rmSync(directory, { recursive: true, force: true }))
  const result = join(directory, 'result.json')
  const summary = join(directory, 'summary')
  writeFileSync(result, JSON.stringify({
    stats: { expected: 1, unexpected: 1, flaky: 0, skipped: 0 },
    suites: [{
      title: 'features/editor/sync/sign-in.feature',
      specs: [],
      suites: [{
        title: 'Sign in',
        specs: [
          { title: 'Sign in with a new key', file: 'features/editor/sync/sign-in.feature', ok: true },
          { title: 'Sign in after the server was restored', file: 'features/editor/sync/sign-in.feature', ok: false },
        ],
      }],
    }],
  }))
  writeFileSync(join(directory, 'npm'), '#!/usr/bin/env bash\nprintf "%s\\n" "$@"\nexit 1\n', { mode: 0o700 })
  const script = fileURLToPath(new URL('run-real-acceptance.sh', import.meta.url))
  const run = spawnSync('bash', [script, 'acceptance:stand', '--shard=2/6'], {
    encoding: 'utf8',
    env: {
      PATH: directory + ':' + process.env.PATH,
      FEATURES: '',
      GITHUB_STEP_SUMMARY: summary,
      PLAYWRIGHT_JSON_OUTPUT_NAME: result,
    },
  })
  assert.equal(run.status, 1)
  assert.match(run.stdout, /^--shard=2\/6$/mu)
  const text = readFileSync(summary, 'utf8')
  assert.match(text, /features\/editor\/sync\/sign-in\.feature: Sign in after the server was restored/u)
  assert.doesNotMatch(text, /Sign in with a new key/u)
})
