/**
 * Tests for finding whether the published site is older than the published registry.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import { createGitHub } from './github.mjs'
import { getLastPublication, getLastSiteStart, isSiteBehind } from './site.mjs'

const createJsonResponse = (status, body = null) => ({
  status,
  ok: status >= 200 && status < 300,
  headers: new Headers(),
  json: async () => body,
})

test('a site built before the registry was published is behind it', () => {
  assert.equal(isSiteBehind('2026-12-15T07:31:00Z', '2026-12-14T07:35:00Z'), true)
})

test('a site built after the registry was published is not behind it', () => {
  assert.equal(isSiteBehind('2026-12-15T07:31:00Z', '2026-12-15T07:33:00Z'), false)
})

test('a site that was never built is behind the registry', () => {
  assert.equal(isSiteBehind('2026-12-15T07:31:00Z', null), true)
})

test('the last site start is the start of the newest successful Site run on main', async () => {
  const requested = []
  const fetcher = async (url) => {
    requested.push(url)
    return createJsonResponse(200, {
      workflow_runs: [{ id: 7, run_started_at: '2026-12-15T07:33:00Z' }],
    })
  }

  const started = await getLastSiteStart('jiva-studio/numen', createGitHub({ fetcher }))

  assert.equal(started, '2026-12-15T07:33:00Z')
  assert.deepEqual(requested, [
    'https://api.github.com/repos/jiva-studio/numen/actions/workflows/site.yml/runs?branch=main&status=success&per_page=1',
  ])
})

test('no successful Site run on main gives no last site start', async () => {
  const fetcher = async () => createJsonResponse(200, { total_count: 0, workflow_runs: [] })

  assert.equal(await getLastSiteStart('jiva-studio/numen', createGitHub({ fetcher })), null)
})

test('an unknown Site workflow fails the comparison', async () => {
  const fetcher = async () => createJsonResponse(404)

  await assert.rejects(
    getLastSiteStart('jiva-studio/numen', createGitHub({ fetcher })),
    /runs of site\.yml with 404/,
  )
})

const RUNS_URL =
  'https://api.github.com/repos/jiva-studio/numen/actions/workflows/plugin-registry.yml/runs?branch=main&per_page=20'

const createRunsFetcher = (jobsByRun, requested = []) => {
  const runs = Object.keys(jobsByRun)
    .map((id) => ({ id: Number(id) }))
    .reverse()
  return async (url) => {
    requested.push(url)
    if (url === RUNS_URL) return createJsonResponse(200, { workflow_runs: runs })
    const id = /\/runs\/(\d+)\/jobs$/.exec(url)?.[1]
    return id in jobsByRun
      ? createJsonResponse(200, { jobs: jobsByRun[id] })
      : createJsonResponse(404)
  }
}

const collectJob = (publish) => [
  {
    name: 'Collect',
    steps: [
      { name: 'Collect the registry', conclusion: 'success', completed_at: '2026-12-15T07:35:00Z' },
      { name: 'Publish the registry', ...publish },
    ],
  },
]

test('the last publication is when the newest registry run that uploaded the registry finished the upload', async () => {
  const requested = []
  const fetcher = createRunsFetcher(
    {
      11: collectJob({ conclusion: 'success', completed_at: '2026-12-14T07:40:00Z' }),
      12: collectJob({ conclusion: 'skipped', completed_at: null }),
    },
    requested,
  )

  const published = await getLastPublication('jiva-studio/numen', createGitHub({ fetcher }))

  assert.equal(published, '2026-12-14T07:40:00Z')
  assert.deepEqual(requested, [
    RUNS_URL,
    'https://api.github.com/repos/jiva-studio/numen/actions/runs/12/jobs',
    'https://api.github.com/repos/jiva-studio/numen/actions/runs/11/jobs',
  ])
})

test('a site that started while the registry was collected is behind the upload that followed', async () => {
  const fetcher = createRunsFetcher({
    11: collectJob({ conclusion: 'success', completed_at: '2026-12-15T07:40:00Z' }),
  })

  const published = await getLastPublication('jiva-studio/numen', createGitHub({ fetcher }))

  assert.equal(isSiteBehind(published, '2026-12-15T07:31:00Z'), true)
})

test('no recent registry run that uploaded the registry gives no last publication', async () => {
  const fetcher = createRunsFetcher({
    12: collectJob({ conclusion: 'failure', completed_at: '2026-12-15T07:40:00Z' }),
  })

  assert.equal(await getLastPublication('jiva-studio/numen', createGitHub({ fetcher })), null)
})
