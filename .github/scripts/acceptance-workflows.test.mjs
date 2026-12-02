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
  for (const name of ['acceptance', 'live-sync', 'stand', 'e2e']) {
    assert.deepEqual(jobs[name].needs, ['build'])
    assert.equal(jobs[name].with['artifact-name'], '${{ needs.build.outputs.artifact-name }}')
  }
  for (const name of ['acceptance', 'live-sync', 'stand']) {
    assert.ok(jobs.report.needs.includes(name))
    assert.ok(jobs.summary.needs.includes(name))
  }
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

test('the run result includes the optional manual macOS jobs', () => {
  const { jobs } = readWorkflow('reports')
  assert.ok(jobs.summary.needs.includes('build-macos'))
  assert.ok(jobs.summary.needs.includes('acceptance-live'))
})

test('real acceptance jobs download the build and publish separate reports on failure', () => {
  for (const [workflow, job] of [['live', 'live'], ['stand', 'stand']]) {
    const { jobs } = readWorkflow(workflow)
    const steps = jobs[job].steps
    assert.ok(steps.some((step) => step.uses === './.github/actions/fetch-e2e-build'))
    const blob = steps.find((step) => step.with?.name === 'acceptance-blobs-' + workflow + '-linux')
    assert.match(blob?.if ?? '', /!cancelled\(\)/u)
  }
})

test('live acceptance runs without a stand and stand acceptance keeps both Go suites', () => {
  const { jobs: live } = readWorkflow('live')
  const { jobs: stand } = readWorkflow('stand')
  const { on } = readWorkflow('reports')

  assert.equal(live.stand, undefined)
  assert.doesNotMatch(JSON.stringify(live.live.steps), /docker|sync_stack|syncaccount|setup-go/u)
  assert.match(JSON.stringify(live.live.steps), /NUMEN_ACCEPTANCE_TESTS_OPENROUTER_KEY/u)
  assert.equal(on.pull_request, undefined)

  const steps = stand.stand.steps
  const shared = steps.find((step) => step.run?.includes('" ./...'))
  const isolated = steps.find((step) => step.env?.NUMEN_SYNC_OWN_STACK_REQUIRED === '1')
  assert.equal(shared?.['continue-on-error'], true)
  assert.match(shared.run, /env -u NUMEN_SYNC_OWN_STACK/u)
  assert.equal(isolated?.['continue-on-error'], true)
  const gate = steps.find((step) => step.name === 'Check the Go test result')
  assert.ok(gate?.if.includes('steps.' + shared.id + ".outcome == 'failure'"))
  assert.ok(gate?.if.includes('steps.' + isolated.id + ".outcome == 'failure'"))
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

test('stand pins the server images before the first stack comes up', () => {
  const { jobs } = readWorkflow('stand')
  const steps = jobs.stand.steps
  const pin = steps.findIndex((step) => step.run?.includes('stack.sh resolve'))
  const first = steps.findIndex((step) => step.run?.includes('stack.sh fresh'))
  assert.ok(pin >= 0 && first > pin)
  assert.match(steps[pin].run, /GITHUB_ENV/u)
  assert.match(steps[pin].run, /GITHUB_STEP_SUMMARY/u)
})

test('stand saves the Go server diagnostics before resetting the stack', () => {
  const { jobs } = readWorkflow('stand')
  const steps = jobs.stand.steps
  const reset = steps.findIndex((step) => step.name === 'Reset the stand for acceptance')
  for (const [suite, next] of [['go-tests-shared', 'go-tests-own'], ['go-tests-own', undefined]]) {
    const start = steps.findIndex((step) => step.id === suite)
    const end = next === undefined ? reset : steps.findIndex((step) => step.id === next)
    assert.ok(start >= 0 && end > start)
    const log = steps.slice(start + 1, end).find((step) => step.run?.includes('print-sync-rpc-log.sh'))
    assert.ok(log?.if.includes('steps.' + suite + ".outcome == 'failure'"))
  }
})
