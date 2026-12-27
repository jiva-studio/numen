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

test('acceptance groups and E2E use the same nightly build artifact', () => {
  const { jobs } = readWorkflow('reports')
  assert.equal(jobs.build.uses, './.github/workflows/desktop-e2e-build.yml')
  assert.equal(jobs.acceptance.uses, './.github/workflows/desktop-acceptance.yml')
  assert.equal(jobs['live-sync'].uses, './.github/workflows/desktop-live.yml')
  assert.equal(jobs.stand.uses, './.github/workflows/stand.yml')
  assert.equal(jobs.e2e.uses, './.github/workflows/desktop-e2e-run.yml')
  for (const name of ['acceptance', 'live-sync', 'stand', 'e2e']) {
    assert.deepEqual(jobs[name].needs, ['build'])
    assert.equal(jobs[name].with['artifact-name'], '${{ needs.build.outputs.artifact-name }}')
  }
  for (const name of ['acceptance', 'live-sync', 'stand']) {
    assert.ok(jobs.report.needs.includes(name))
    assert.ok(jobs.summary.needs.includes(name))
  }
  assert.equal(jobs['build-macos'], undefined)
  assert.equal(jobs['build-windows'], undefined)
  assert.equal(jobs['acceptance-live'], undefined)
})

test('the reports run on no push and hand the report a boolean publish input', () => {
  const { jobs, on } = readWorkflow('reports')
  assert.equal(on.push, undefined)
  assert.equal(jobs.report.with.publish, '${{ inputs.publish == true }}')
})

test('nightly release requires success from offline acceptance, E2E, live and stand', () => {
  const { jobs, on } = readWorkflow('reports')
  const condition = readWorkflow('nightly').jobs.release.if
  for (const [result, job] of Object.entries({ linux: 'acceptance', e2e: 'e2e', live: 'live-sync', stand: 'stand' })) {
    assert.match(condition, new RegExp("&& needs\\.tests\\.outputs\\." + result + " == 'success'"))
    assert.equal(on.workflow_call.outputs[result].value, '${{ jobs.summary.outputs.' + result + ' }}')
    assert.equal(jobs.summary.outputs[result], '${{ needs.' + job + '.result }}')
  }
})

test('live tests split reusable prebuilt runs from standalone dispatch', () => {
  const reusable = readWorkflow('desktop-live')
  assert.equal(reusable.on.workflow_dispatch, undefined)
  assert.equal(reusable.on.workflow_call.inputs['artifact-name'].required, true)
  assert.equal(reusable.jobs.build, undefined)
  assert.equal(reusable.jobs.live.needs, undefined)

  const standalone = readWorkflow('live')
  assert.equal(standalone.on.workflow_call, undefined)
  assert.ok(standalone.on.workflow_dispatch)
  assert.equal(standalone.jobs.build.uses, './.github/workflows/desktop-e2e-build.yml')
  assert.deepEqual(standalone.jobs.live.needs, ['build'])
  assert.equal(standalone.jobs.live.uses, './.github/workflows/desktop-live.yml')
  assert.equal(standalone.jobs.live.with['artifact-name'], '${{ needs.build.outputs.artifact-name }}')
})

test('E2E planning separates prebuilt runs from the standalone and PR entry point', () => {
  const runner = readWorkflow('desktop-e2e-run')
  assert.equal(runner.on.workflow_dispatch, undefined)
  assert.equal(runner.on.workflow_call.inputs['artifact-name'].required, true)
  assert.equal(runner.jobs.build, undefined)
  assert.equal(runner.jobs.plan.name, 'Plan E2E')
  assert.deepEqual(runner.jobs.desktop.needs, ['plan'])
  assert.deepEqual(runner.jobs.flashcards.needs, ['plan'])

  const entry = readWorkflow('desktop-e2e')
  assert.ok(entry.on.workflow_call)
  assert.ok(entry.on.workflow_dispatch)
  assert.equal(entry.jobs.build.uses, './.github/workflows/desktop-e2e-build.yml')
  assert.deepEqual(entry.jobs.specs.needs, ['build'])
  assert.equal(entry.jobs.specs.uses, './.github/workflows/desktop-e2e-run.yml')
  assert.deepEqual(entry.jobs.acceptance.needs, ['build'])
  assert.equal(entry.jobs.acceptance.uses, './.github/workflows/desktop-acceptance.yml')
  assert.deepEqual(entry.jobs.e2e.needs, ['build', 'specs', 'acceptance'])
})

test('guest live runs live in a dedicated workflow invoked by nightly and manual dispatch', () => {
  const guests = readWorkflow('live-guests')
  assert.ok(guests.on.workflow_dispatch)
  assert.ok(guests.on.workflow_call)
  assert.ok(guests.jobs['build-macos'])
  assert.ok(guests.jobs['build-windows'])
  assert.deepEqual(guests.jobs['acceptance-live'].needs, ['build-macos', 'build-windows'])

  const nightly = readWorkflow('nightly')
  assert.equal(nightly.jobs['live-guests'].uses, './.github/workflows/live-guests.yml')
  assert.deepEqual(nightly.jobs['live-guests'].needs, ['changes', 'release'])
  assert.match(nightly.jobs['live-guests'].with['installers-run'], /needs.release.result == 'success' && github.run_id/u)
  assert.equal(nightly.jobs.report.uses, './.github/workflows/acceptance-report.yml')
  assert.ok(nightly.jobs.report.needs.includes('tests'))
  assert.ok(nightly.jobs.report.needs.includes('live-guests'))
  assert.equal(nightly.jobs.tests.with['skip-report'], true)
})

test('real acceptance jobs download the build and publish separate reports on failure', () => {
  for (const [workflow, job, name] of [
    ['desktop-live', 'live', 'acceptance-blobs-live-linux'],
    ['stand', 'acceptance', 'acceptance-blobs-stand-linux-${{ matrix.shard }}'],
  ]) {
    const { jobs } = readWorkflow(workflow)
    const steps = jobs[job].steps
    assert.ok(steps.some((step) => step.uses === './.github/actions/fetch-e2e-build'))
    const blob = steps.find((step) => step.with?.name === name)
    assert.match(blob?.if ?? '', /!cancelled\(\)/u)
  }
})

test('live acceptance runs without a stand and stand keeps both Go suites in a job of their own', () => {
  const { jobs: live } = readWorkflow('desktop-live')
  const { jobs: stand } = readWorkflow('stand')
  const { on } = readWorkflow('reports')

  assert.equal(live.stand, undefined)
  assert.doesNotMatch(JSON.stringify(live.live.steps), /docker|sync_stack|syncaccount|setup-go/u)
  assert.match(JSON.stringify(live.live.steps), /NUMEN_ACCEPTANCE_TESTS_OPENROUTER_KEY/u)
  assert.equal(on.pull_request, undefined)

  assert.deepEqual(stand.go.needs, ['plan'])
  const steps = stand.go.steps
  const shared = steps.find((step) => step.run?.includes('" ./...'))
  const isolated = steps.find((step) => step.env?.NUMEN_SYNC_OWN_STACK_REQUIRED === '1')
  assert.doesNotMatch(shared?.run ?? '', /NUMEN_SYNC_OWN_STACK_URL/u)
  assert.match(isolated?.run ?? '', /export NUMEN_SYNC_OWN_STACK_URL=\$NUMEN_SYNC_TEST_STAND_URL/u)
  assert.match(isolated?.if ?? '', /!cancelled\(\)/u)
  assert.doesNotMatch(JSON.stringify(stand.acceptance.steps), /live-go-tests/u)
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

test('offline acceptance runs in shards and merges their blobs into one failure report', () => {
  const { jobs } = readWorkflow('desktop-acceptance')
  assert.equal(jobs.acceptance.strategy['fail-fast'], false)
  assert.equal(jobs.acceptance.strategy.matrix, '${{ fromJSON(needs.plan.outputs.matrix) }}')
  const run = jobs.acceptance.steps.find((step) => step.name === 'Run the scenarios')
  assert.match(run.run, /--shard=\$SHARD/u)
  assert.match(run.env.PLAYWRIGHT_BLOB_OUTPUT_NAME, /matrix\.engine.*matrix\.shard/u)
  const blob = jobs.acceptance.steps.find((step) => step.with?.name?.startsWith('acceptance-blobs-linux-'))
  assert.match(blob?.if ?? '', /failure\(\)/u)
  assert.match(blob.with.name, /matrix\.engine.*matrix\.shard/u)
  assert.match(jobs.report.if, /needs\.acceptance\.result == 'failure'/u)
  assert.ok(jobs.report.steps.some((step) => step.with?.name === 'playwright-report-acceptance'))
})

test('stand acceptance runs in shards, each on a stack of its own', () => {
  const { jobs } = readWorkflow('stand')
  assert.deepEqual(jobs.acceptance.needs, ['plan'])
  assert.equal(jobs.acceptance.strategy['fail-fast'], false)
  assert.equal(jobs.acceptance.strategy.matrix, '${{ fromJSON(needs.plan.outputs.matrix) }}')
  const steps = jobs.acceptance.steps
  const stack = steps.findIndex((step) => step.run?.includes('stack.sh fresh'))
  const run = steps.findIndex((step) => step.run?.includes('run-real-acceptance.sh acceptance:stand'))
  assert.ok(stack >= 0 && run > stack)
  assert.match(steps[run].run, /--shard="\$SHARD"/u)
  assert.match(steps[run].env.SHARD, /matrix\.shard.*matrix\.shards/u)
  assert.match(steps[run].env.PLAYWRIGHT_BLOB_OUTPUT_NAME, /matrix\.shard/u)
  assert.match(steps[run].env.PLAYWRIGHT_JSON_OUTPUT_NAME, /matrix\.shard/u)
  assert.ok(steps.some((step) => step.run?.includes('stack.sh down') && step.if === 'always()'))
})

test('stand acceptance keeps one worker on each stack', () => {
  const { scripts } = JSON.parse(readFileSync(new URL('../../tests/acceptance/desktop/package.json', import.meta.url), 'utf8'))
  assert.match(scripts['acceptance:stand'], /--workers=1(\s|$)/u)
})

test('stand pins the server images once for every stack of the run', () => {
  const { jobs } = readWorkflow('stand')
  const pin = jobs.plan.steps.find((step) => step.run?.includes('stack.sh resolve'))
  assert.match(pin?.run ?? '', /GITHUB_OUTPUT/u)
  assert.match(pin.run, /GITHUB_STEP_SUMMARY/u)
  assert.doesNotMatch(JSON.stringify(jobs.plan.steps), /stack\.sh (fresh|up)/u)
  for (const job of ['go', 'acceptance']) {
    assert.equal(jobs[job].env.NUMEN_SYNC_IMAGE, '${{ needs.plan.outputs.server-image }}')
    assert.equal(jobs[job].env.NUMEN_SYNC_DEVTOOLS_IMAGE, '${{ needs.plan.outputs.devtools-image }}')
    assert.equal(jobs[job].env.NUMEN_MIGRATE_IMAGE, '${{ needs.plan.outputs.migrate-image }}')
    assert.equal(jobs[job].env.NUMEN_ACCOUNT_IMAGE, '${{ needs.plan.outputs.account-image }}')
    assert.doesNotMatch(JSON.stringify(jobs[job].steps), /stack\.sh resolve/u)
  }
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

test('stand saves the Go server diagnostics before the next suite resets the stack', () => {
  const { jobs } = readWorkflow('stand')
  const steps = jobs.go.steps
  const stop = steps.findIndex((step) => step.run?.includes('stack.sh down'))
  for (const [suite, next] of [['go-tests-shared', 'go-tests-own'], ['go-tests-own', undefined]]) {
    const start = steps.findIndex((step) => step.id === suite)
    const end = next === undefined ? stop : steps.findIndex((step) => step.id === next)
    assert.ok(start >= 0 && end > start)
    const log = steps.slice(start + 1, end).find((step) => step.run?.includes('print-sync-rpc-log.sh'))
    assert.ok(log?.if.includes('steps.' + suite + ".outcome == 'failure'"))
  }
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
