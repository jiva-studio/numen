/**
 * Tests for per-plugin quality path resolution, grouping, and merging.
 */
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  QUALITY_FILES,
  getPluginQualityPath,
  groupEntriesByPlugin,
  mergePluginQualityFile,
  resolvePluginTarget,
} from './plugin-quality.mjs'

test('storage paths place aggregated indexes under plugins/registry and per-plugin files under plugins/catalog', () => {
  assert.deepEqual(QUALITY_FILES, {
    mutation: 'plugins/registry/mutation.json',
    coverage: 'plugins/registry/coverage.json',
  })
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
  assert.equal(grouped.get('md.numen.notes').length, 1)
  assert.equal(grouped.get('md.numen.todos').length, 2)
})

test('mergePluginQualityFile preserves the other quality kind and unmeasured targets', () => {
  const initial = mergePluginQualityFile(
    'md.numen.todos',
    'mutation',
    null,
    [{ target: 'plugins-todos-go', mutationScore: 85.2, measuredAt: '2026-12-06T01:00:00Z' }],
    '2026-12-06T01:00:00Z',
  )
  const withCoverage = mergePluginQualityFile(
    'md.numen.todos',
    'coverage',
    initial,
    [{ target: 'plugins-todos-go', coverage: 78.4, measuredAt: '2026-12-06T04:00:00Z' }],
    '2026-12-06T04:00:00Z',
  )
  const withSecondMutation = mergePluginQualityFile(
    'md.numen.todos',
    'mutation',
    withCoverage,
    [{ target: 'plugins-todos-ts', mutationScore: 81.0, measuredAt: '2026-12-07T01:00:00Z' }],
    '2026-12-07T01:00:00Z',
  )

  assert.equal(withSecondMutation.pluginId, 'md.numen.todos')
  assert.equal(withSecondMutation.measuredAt, '2026-12-07T01:00:00Z')
  assert.deepEqual(
    withSecondMutation.mutation.targets.map((one) => [one.target, one.mutationScore]),
    [
      ['plugins-todos-go', 85.2],
      ['plugins-todos-ts', 81.0],
    ],
  )
  assert.deepEqual(
    withSecondMutation.coverage.targets.map((one) => [one.target, one.coverage]),
    [['plugins-todos-go', 78.4]],
  )
})
