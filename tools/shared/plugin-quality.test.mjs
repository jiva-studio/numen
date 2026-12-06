/**
 * Tests for per-plugin quality path resolution, grouping, reading, and merging.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  getPluginQualityPath,
  groupEntriesByPlugin,
  mergePluginQualityFile,
  readQualityFile,
  resolvePluginTarget,
} from './plugin-quality.mjs'

test('a plugin quality file is stored under plugins/catalog', () => {
  assert.equal(
    getPluginQualityPath('md.numen.todos'),
    'plugins/catalog/md.numen.todos/quality.json',
  )
})

test('resolvePluginTarget resolves plain, -go, and -ts targets against known plugin folders', () => {
  const idsByFolder = new Map([
    ['notes', 'md.numen.notes'],
    ['todos', 'md.numen.todos'],
    ['custom-go', 'md.numen.custom.go'],
  ])

  assert.deepEqual(resolvePluginTarget('plugins-notes', idsByFolder), {
    pluginId: 'md.numen.notes',
    folder: 'notes',
    kind: null,
  })
  assert.deepEqual(resolvePluginTarget('plugins-todos-go', idsByFolder), {
    pluginId: 'md.numen.todos',
    folder: 'todos',
    kind: 'go',
  })
  assert.deepEqual(resolvePluginTarget('plugins-todos-ts', idsByFolder), {
    pluginId: 'md.numen.todos',
    folder: 'todos',
    kind: 'ts',
  })
  assert.deepEqual(resolvePluginTarget('plugins-custom-go', idsByFolder), {
    pluginId: 'md.numen.custom.go',
    folder: 'custom-go',
    kind: null,
  })
  assert.equal(resolvePluginTarget('libs-core-kernel', idsByFolder), null)
  assert.equal(resolvePluginTarget('plugins-unknown', idsByFolder), null)
})

test('groupEntriesByPlugin groups targets by plugin id and omits unknown targets', () => {
  const idsByFolder = new Map([
    ['notes', 'md.numen.notes'],
    ['todos', 'md.numen.todos'],
  ])
  const entries = [
    { target: 'plugins-todos-ts', mutationScore: 80, measuredAt: '2026-12-06T01:00:00Z' },
    { target: 'plugins-notes', mutationScore: 90, measuredAt: '2026-12-06T01:00:00Z' },
    { target: 'plugins-todos-go', mutationScore: 85, measuredAt: '2026-12-06T01:00:00Z' },
    { target: 'plugins-removed', mutationScore: 70, measuredAt: '2026-12-06T01:00:00Z' },
  ]

  const grouped = groupEntriesByPlugin(entries, idsByFolder)
  assert.deepEqual([...grouped.keys()], ['md.numen.notes', 'md.numen.todos'])
  assert.deepEqual(
    grouped.get('md.numen.notes').map((one) => [one.target, one.kind]),
    [['plugins-notes', null]],
  )
  assert.deepEqual(
    grouped.get('md.numen.todos').map((one) => [one.target, one.kind]),
    [
      ['plugins-todos-ts', 'ts'],
      ['plugins-todos-go', 'go'],
    ],
  )
})

test('mergePluginQualityFile keeps the other number of a measured target and every unmeasured target', () => {
  const initial = mergePluginQualityFile(
    'md.numen.todos',
    'mutation',
    null,
    [
      {
        target: 'plugins-todos-go',
        kind: 'go',
        mutationScore: 85.2,
        measuredAt: '2026-12-06T01:00:00Z',
      },
    ],
    '2026-12-06T01:00:00Z',
  )
  const withCoverage = mergePluginQualityFile(
    'md.numen.todos',
    'coverage',
    initial,
    [
      {
        target: 'plugins-todos-go',
        kind: 'go',
        coverage: 78.4,
        measuredAt: '2026-12-06T04:00:00Z',
      },
    ],
    '2026-12-06T04:00:00Z',
  )
  const withSecondMutation = mergePluginQualityFile(
    'md.numen.todos',
    'mutation',
    withCoverage,
    [
      {
        target: 'plugins-todos-ts',
        kind: 'ts',
        mutationScore: 81,
        measuredAt: '2026-12-07T01:00:00Z',
      },
    ],
    '2026-12-07T01:00:00Z',
  )

  assert.deepEqual(withSecondMutation, {
    pluginId: 'md.numen.todos',
    measuredAt: '2026-12-07T01:00:00Z',
    targets: [
      { kind: 'go', mutationScore: 85.2, coverage: 78.4, measuredAt: '2026-12-06T04:00:00Z' },
      { kind: 'ts', mutationScore: 81, coverage: null, measuredAt: '2026-12-07T01:00:00Z' },
    ],
  })
})

test('mergePluginQualityFile refuses a kind that is not measured', () => {
  assert.throws(
    () => mergePluginQualityFile('md.numen.todos', 'tests', null, [], '2026-12-06T01:00:00Z'),
    /no quality kind called tests/,
  )
})

test('readQualityFile keeps the targets and tests the format allows', () => {
  const document = {
    pluginId: 'org.example.a',
    targets: [
      { kind: 'ts', mutationScore: 101, coverage: 40, measuredAt: 'yesterday' },
      { kind: 'go', mutationScore: 70, coverage: null, measuredAt: '2026-12-01T00:00:00Z' },
      { kind: 'go', mutationScore: 10, coverage: 10, measuredAt: '2026-12-02T00:00:00Z' },
      { kind: 'rust', mutationScore: 90, coverage: 90 },
      { kind: null, mutationScore: '80', coverage: -1 },
      'plugins-a',
    ],
    tests: { go: 3, typescript: 1.5, stories: -2 },
    extra: true,
  }

  assert.deepEqual(readQualityFile(document, 'org.example.a'), {
    pluginId: 'org.example.a',
    measuredAt: '2026-12-01T00:00:00Z',
    targets: [
      { kind: 'go', mutationScore: 70, coverage: null, measuredAt: '2026-12-01T00:00:00Z' },
      { kind: 'ts', mutationScore: null, coverage: 40, measuredAt: null },
    ],
    tests: { go: 3, typescript: 0, stories: 0 },
  })
})

test('readQualityFile refuses a file of another plugin, and one that reports nothing', () => {
  const targets = [{ kind: null, mutationScore: 80, coverage: 80 }]

  assert.equal(readQualityFile({ pluginId: 'org.example.b', targets }, 'org.example.a'), null)
  assert.equal(readQualityFile({ targets }, 'org.example.a'), null)
  assert.equal(readQualityFile([], 'org.example.a'), null)
  assert.equal(readQualityFile(null, 'org.example.a'), null)
  assert.equal(
    readQualityFile({ pluginId: 'org.example.a', targets: [], tests: { go: 0 } }, 'org.example.a'),
    null,
  )
})
