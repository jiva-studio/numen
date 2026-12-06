/**
 * Tests for reading plugin quality files, storage merging into per-plugin quality files, and
 * quality-from-run generation.
 */
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { createQualityReader } from './quality.mjs'
import { writeQualityFromRun } from './quality-from-run.mjs'
import { mergeQualityObjects } from './storage.mjs'

const withTempDir = async (run) => {
  const dir = mkdtempSync(join(tmpdir(), 'plugin-registry-quality-'))
  try {
    return await run(dir)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const createJsonResponse = (status, body = null) => ({
  status,
  ok: status >= 200 && status < 300,
  json: async () => body,
  arrayBuffer: async () => Buffer.from(body === null ? '' : JSON.stringify(body)),
})

test('the quality reader reads the quality file of a plugin at a URL, and 404 as not measured', async () => {
  const requested = []
  const document = {
    pluginId: 'md.numen.notes',
    measuredAt: '2026-12-06T01:00:00Z',
    targets: [
      { kind: null, mutationScore: 88, coverage: null, measuredAt: '2026-12-06T01:00:00Z' },
    ],
  }
  const documents = {
    'https://dl.numen.md/plugins/catalog/md.numen.notes/quality.json': document,
    'https://dl.numen.md/plugins/catalog/md.numen.tags/quality.json': {
      ...document,
      pluginId: 'md.numen.notes',
    },
  }
  const fetcher = async (url) => {
    requested.push(url)
    return url in documents ? createJsonResponse(200, documents[url]) : createJsonResponse(404)
  }

  const readQuality = createQualityReader('https://dl.numen.md/plugins/', fetcher)
  assert.deepEqual(await readQuality('md.numen.notes'), document)
  assert.equal(await readQuality('md.numen.todos'), null)
  assert.equal(await readQuality('md.numen.tags'), null)
  assert.deepEqual(requested, [
    'https://dl.numen.md/plugins/catalog/md.numen.notes/quality.json',
    'https://dl.numen.md/plugins/catalog/md.numen.todos/quality.json',
    'https://dl.numen.md/plugins/catalog/md.numen.tags/quality.json',
  ])
})

test('the quality reader fails on a URL answered with an error', async () => {
  const readQuality = createQualityReader('https://dl.numen.md/plugins', async () =>
    createJsonResponse(500),
  )
  await assert.rejects(
    readQuality('md.numen.notes'),
    /catalog\/md\.numen\.notes\/quality\.json was answered with 500/,
  )
})

test('mergeQualityObjects writes only the quality file of each measured plugin', async () => {
  await withTempDir(async (dir) => {
    const pluginsDir = join(dir, 'plugins')
    mkdirSync(join(pluginsDir, 'todos'), { recursive: true })
    writeFileSync(
      join(pluginsDir, 'todos', 'manifest.json'),
      JSON.stringify({ id: 'md.numen.todos', name: 'todos', version: '1.0.0' }),
    )
    mkdirSync(join(pluginsDir, 'notes'), { recursive: true })
    writeFileSync(
      join(pluginsDir, 'notes', 'manifest.json'),
      JSON.stringify({ id: 'md.numen.notes', name: 'notes', version: '1.0.0' }),
    )

    const store = new Map([
      [
        'plugins/registry/mutation.json',
        JSON.stringify({
          measuredAt: '2026-12-05T01:00:00Z',
          targets: [
            { target: 'plugins-notes', mutationScore: 91, measuredAt: '2026-12-05T01:00:00Z' },
          ],
        }),
      ],
      [
        'plugins/catalog/md.numen.todos/quality.json',
        JSON.stringify({
          pluginId: 'md.numen.todos',
          measuredAt: '2026-12-05T04:00:00Z',
          targets: [
            { kind: 'go', mutationScore: null, coverage: 74.5, measuredAt: '2026-12-05T04:00:00Z' },
            { kind: 'ts', mutationScore: 60, coverage: 50, measuredAt: '2026-12-05T04:00:00Z' },
          ],
        }),
      ],
    ])
    const purgedUrls = []
    const requested = []
    const storage = { base: 'https://storage.example/zone', key: 'secret' }
    const fetcher = async (url, init = {}) => {
      requested.push(`${init.method ?? 'GET'} ${url}`)
      if (url.startsWith('https://api.bunny.net/purge?url=')) {
        purgedUrls.push(decodeURIComponent(url.split('url=')[1]))
        return createJsonResponse(200)
      }
      const key = url.slice(`${storage.base}/`.length)
      if (init.method === 'PUT') {
        store.set(key, String(init.body))
        return createJsonResponse(201)
      }
      if (!store.has(key)) return createJsonResponse(404)
      return {
        status: 200,
        ok: true,
        arrayBuffer: async () => Buffer.from(store.get(key)),
      }
    }

    const result = await mergeQualityObjects({
      kind: 'mutation',
      measured: {
        measuredAt: '2026-12-06T01:00:00Z',
        targets: [
          { target: 'plugins-todos-go', mutationScore: 84.2, measuredAt: '2026-12-06T01:00:00Z' },
        ],
      },
      storage,
      pluginsDir,
      env: { BUNNY_API_KEY: 'api-key', BUNNY_SERVED_FROM: 'https://dl.numen.md' },
      fetcher,
    })

    assert.deepEqual(result.paths, ['plugins/catalog/md.numen.todos/quality.json'])
    assert.deepEqual(
      requested.filter((one) => one.includes('/plugins/registry/')),
      [],
    )
    assert.equal(
      store.get('plugins/registry/mutation.json'),
      JSON.stringify({
        measuredAt: '2026-12-05T01:00:00Z',
        targets: [
          { target: 'plugins-notes', mutationScore: 91, measuredAt: '2026-12-05T01:00:00Z' },
        ],
      }),
    )

    assert.deepEqual(JSON.parse(store.get('plugins/catalog/md.numen.todos/quality.json')), {
      pluginId: 'md.numen.todos',
      measuredAt: '2026-12-06T01:00:00Z',
      targets: [
        { kind: 'go', mutationScore: 84.2, coverage: 74.5, measuredAt: '2026-12-06T01:00:00Z' },
        { kind: 'ts', mutationScore: 60, coverage: 50, measuredAt: '2026-12-05T04:00:00Z' },
      ],
    })

    assert.deepEqual(purgedUrls, [
      'https://dl.numen.md/plugins/catalog/md.numen.todos/quality.json',
    ])
  })
})

test('writeQualityFromRun writes only the quality file of each measured plugin', async () => {
  await withTempDir(async (dir) => {
    const pluginsDir = join(dir, 'plugins')
    const reportsDir = join(dir, 'reports')
    const outDir = join(dir, 'out')
    mkdirSync(join(pluginsDir, 'todos'), { recursive: true })
    mkdirSync(reportsDir, { recursive: true })
    writeFileSync(
      join(pluginsDir, 'todos', 'manifest.json'),
      JSON.stringify({ id: 'md.numen.todos', name: 'todos', version: '1.0.0' }),
    )
    writeFileSync(
      join(reportsDir, 'plugins-todos-go.json'),
      JSON.stringify({
        files: {
          '/repo/plugins/todos/a.go': {
            source: 'a\nb\n',
            mutants: [
              {
                id: 'a.go:0',
                mutatorName: 'CONDITIONALS_BOUNDARY',
                replacement: 'r0',
                location: { start: { line: 1, column: 1 }, end: { line: 1, column: 2 } },
                status: 'Killed',
              },
            ],
          },
        },
      }),
    )
    const coverageFile = join(dir, 'coverage.json')
    writeFileSync(
      coverageFile,
      JSON.stringify({
        measuredAt: '2026-12-06T04:00:00Z',
        targets: [
          { target: 'plugins-todos-go', coverage: 82.5, measuredAt: '2026-12-06T04:00:00Z' },
        ],
      }),
    )

    const result = writeQualityFromRun({
      out: outDir,
      mutationDir: reportsDir,
      coveragePath: coverageFile,
      pluginsDir,
      targets: [{ name: 'plugins-todos-go', kind: 'go', at: 'plugins/todos', shards: 1 }],
      measuredAt: '2026-12-06T01:00:00Z',
    })

    assert.equal(result.mutationCount, 1)
    assert.deepEqual(result.pluginIds, ['md.numen.todos'])
    assert.deepEqual(readdirSync(outDir), ['catalog'])

    assert.deepEqual(
      JSON.parse(readFileSync(join(outDir, 'catalog', 'md.numen.todos', 'quality.json'), 'utf8')),
      {
        pluginId: 'md.numen.todos',
        measuredAt: '2026-12-06T04:00:00Z',
        targets: [
          { kind: 'go', mutationScore: 100, coverage: 82.5, measuredAt: '2026-12-06T04:00:00Z' },
        ],
      },
    )
  })
})

const writeManifests = (pluginsDir, idsByFolder) => {
  for (const [folder, id] of Object.entries(idsByFolder)) {
    mkdirSync(join(pluginsDir, folder), { recursive: true })
    writeFileSync(
      join(pluginsDir, folder, 'manifest.json'),
      JSON.stringify({ id, name: folder, version: '1.0.0' }),
    )
  }
}

const createStorageFetcher =
  (storage, store, { failingPut = null, failingPurge = false, purgedUrls = [] } = {}) =>
  async (url, init = {}) => {
    if (url.startsWith('https://api.bunny.net/purge?url=')) {
      if (failingPurge) return createJsonResponse(502)
      purgedUrls.push(decodeURIComponent(url.split('url=')[1]))
      return createJsonResponse(200)
    }
    const key = url.slice(`${storage.base}/`.length)
    if (init.method === 'PUT') {
      if (key === failingPut) return createJsonResponse(500)
      store.set(key, String(init.body))
      return createJsonResponse(201)
    }
    if (!store.has(key)) return createJsonResponse(404)
    return { status: 200, ok: true, arrayBuffer: async () => Buffer.from(store.get(key)) }
  }

test('mergeQualityObjects refuses a kind that is not measured', async () => {
  await assert.rejects(
    mergeQualityObjects({
      kind: 'registry',
      measured: { measuredAt: '2026-12-06T01:00:00Z', targets: [] },
      storage: { base: 'https://storage.example/zone', key: 'secret' },
      env: {},
      fetcher: async () => createJsonResponse(500),
    }),
    /no quality kind called registry/,
  )
})

const mergeTwoPlugins = ({ pluginsDir, storage, store, ...options }) =>
  mergeQualityObjects({
    kind: 'mutation',
    measured: {
      measuredAt: '2026-12-06T01:00:00Z',
      targets: [
        { target: 'plugins-notes', mutationScore: 90, measuredAt: '2026-12-06T01:00:00Z' },
        { target: 'plugins-todos-go', mutationScore: 84.2, measuredAt: '2026-12-06T01:00:00Z' },
      ],
    },
    storage,
    pluginsDir,
    env: { BUNNY_API_KEY: 'api-key', BUNNY_SERVED_FROM: 'https://dl.numen.md' },
    fetcher: createStorageFetcher(storage, store, {
      failingPut: 'plugins/catalog/md.numen.todos/quality.json',
      ...options,
    }),
  })

test('mergeQualityObjects purges the paths written before a failed plugin write and rethrows', async () => {
  await withTempDir(async (dir) => {
    const pluginsDir = join(dir, 'plugins')
    writeManifests(pluginsDir, { notes: 'md.numen.notes', todos: 'md.numen.todos' })
    const storage = { base: 'https://storage.example/zone', key: 'secret' }
    const purgedUrls = []

    await assert.rejects(
      mergeTwoPlugins({ pluginsDir, storage, store: new Map(), purgedUrls }),
      /writing plugins\/catalog\/md\.numen\.todos\/quality\.json was answered with 500/,
    )
    assert.deepEqual(purgedUrls, [
      'https://dl.numen.md/plugins/catalog/md.numen.notes/quality.json',
    ])
  })
})

test('mergeQualityObjects rethrows the failed write when its purge fails too', async () => {
  await withTempDir(async (dir) => {
    const pluginsDir = join(dir, 'plugins')
    writeManifests(pluginsDir, { notes: 'md.numen.notes', todos: 'md.numen.todos' })
    const storage = { base: 'https://storage.example/zone', key: 'secret' }

    await assert.rejects(
      mergeTwoPlugins({ pluginsDir, storage, store: new Map(), failingPurge: true }),
      /writing plugins\/catalog\/md\.numen\.todos\/quality\.json was answered with 500/,
    )
  })
})
