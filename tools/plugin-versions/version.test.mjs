import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { readVersionsById, stampPlugins } from './stamp.mjs'
import { isCodeFile, listPluginVersions, numberChanges, readPluginVersion } from './version.mjs'

const git = (root, args, date = '2026-12-01T10:00:00Z') =>
  execFileSync('git', args, {
    cwd: root,
    encoding: 'utf8',
    env: {
      ...process.env,
      GIT_AUTHOR_NAME: 'Test',
      GIT_AUTHOR_EMAIL: 'test@example.com',
      GIT_COMMITTER_NAME: 'Test',
      GIT_COMMITTER_EMAIL: 'test@example.com',
      GIT_AUTHOR_DATE: date,
      GIT_COMMITTER_DATE: date,
    },
  })

const writeFile = (root, path, text) => {
  mkdirSync(dirname(join(root, path)), { recursive: true })
  writeFileSync(join(root, path), text)
}

const commit = (root, files, subject, date) => {
  for (const [path, text] of Object.entries(files)) writeFile(root, path, text)
  git(root, ['add', '-A'])
  git(root, ['commit', '-q', '-m', subject], date)
}

const MANIFEST = (id) => `${JSON.stringify({ id, name: id, version: '0.0.0' }, null, 2)}\n`

const withRepository = (run) => {
  const root = mkdtempSync(join(tmpdir(), 'plugin-versions-'))
  try {
    git(root, ['init', '-q', '-b', 'main'])
    commit(
      root,
      {
        'plugins/notes/manifest.json': MANIFEST('md.numen.notes'),
        'plugins/notes/backend/main.go': 'package main\n',
        'plugins/todos/manifest.json': MANIFEST('md.numen.todos'),
      },
      'feat: add the plugins',
      '2026-11-20T10:00:00Z',
    )
    return run(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

test('a file of markdown, a test or a lint configuration leaves the plugin as it was', () => {
  for (const file of [
    'plugins/a/README.md',
    'plugins/a/x.test.ts',
    'plugins/a/y_test.go',
    'plugins/a/.golangci.yml',
    'plugins/a/.golangci-structure.yml',
  ]) {
    assert.equal(isCodeFile(file), false, file)
  }
  assert.equal(isCodeFile('plugins/a/y.go'), true)
  assert.equal(isCodeFile('plugins/a/manifest.json'), true)
})

test('changes are numbered within their month, from 1 in a new month', () => {
  const versions = numberChanges([
    { hash: 'a', date: '2026-11-30T23:59:00Z', subject: '' },
    { hash: 'b', date: '2026-12-01T00:01:00Z', subject: '' },
    { hash: 'c', date: '2026-12-09T00:00:00Z', subject: '' },
    { hash: 'd', date: '2027-01-02T00:00:00Z', subject: '' },
  ]).map((one) => one.version)

  assert.deepEqual(versions, ['2026.11.1', '2026.12.1', '2026.12.2', '2027.1.1'])
})

test('the version counts the commits that changed the plugin in the month of the last one', () =>
  withRepository((root) => {
    commit(
      root,
      { 'plugins/notes/backend/main.go': 'package main\n// one\n' },
      'fix: one',
      '2026-12-02T10:00:00Z',
    )
    commit(root, { 'plugins/notes/README.md': '# Notes\n' }, 'docs: readme', '2026-12-03T10:00:00Z')
    commit(
      root,
      { 'plugins/notes/backend/main_test.go': 'package main\n' },
      'test: one',
      '2026-12-04T10:00:00Z',
    )
    commit(
      root,
      { 'plugins/todos/manifest.json': MANIFEST('md.numen.todo') },
      'fix: todos',
      '2026-12-05T10:00:00Z',
    )
    commit(
      root,
      { 'plugins/notes/backend/main.go': 'package main\n// two\n' },
      'feat: two',
      '2026-12-06T10:00:00Z',
    )

    assert.equal(readPluginVersion(root, 'notes'), '2026.12.2')
    assert.equal(readPluginVersion(root, 'todos'), '2026.12.1')
    assert.equal(readPluginVersion(root, 'notes', 'HEAD~1'), '2026.12.1')
    assert.deepEqual(
      listPluginVersions(root, 'notes').map((one) => [one.version, one.subject]),
      [
        ['2026.11.1', 'feat: add the plugins'],
        ['2026.12.1', 'fix: one'],
        ['2026.12.2', 'feat: two'],
      ],
    )
  }))

test('a merge counts once, as its diff against the first parent', () =>
  withRepository((root) => {
    git(root, ['checkout', '-q', '-b', 'side'])
    commit(
      root,
      { 'plugins/notes/backend/a.go': 'package main\n' },
      'feat: a',
      '2026-12-02T10:00:00Z',
    )
    commit(
      root,
      { 'plugins/notes/backend/b.go': 'package main\n' },
      'feat: b',
      '2026-12-03T10:00:00Z',
    )
    git(root, ['checkout', '-q', 'main'])
    git(root, ['merge', '-q', '--no-ff', '-m', 'Merge side', 'side'], '2026-12-04T10:00:00Z')

    assert.deepEqual(
      listPluginVersions(root, 'notes').map((one) => [one.version, one.subject]),
      [
        ['2026.11.1', 'feat: add the plugins'],
        ['2026.12.1', 'Merge side'],
      ],
    )
  }))

test('a shallow clone is refused', () =>
  withRepository((root) => {
    commit(
      root,
      { 'plugins/notes/backend/main.go': 'package main\n// one\n' },
      'fix: one',
      '2026-12-02T10:00:00Z',
    )
    const shallow = mkdtempSync(join(tmpdir(), 'plugin-versions-shallow-'))
    try {
      execFileSync('git', ['clone', '-q', '--depth', '1', `file://${root}`, shallow])
      assert.throws(() => readPluginVersion(shallow, 'notes'), /shallow clone/)
    } finally {
      rmSync(shallow, { recursive: true, force: true })
    }
  }))

test('a build stamps the manifests and the index it ships', () =>
  withRepository((root) => {
    commit(
      root,
      { 'plugins/notes/backend/main.go': 'package main\n// one\n' },
      'fix: one',
      '2026-12-02T10:00:00Z',
    )
    const shipped = mkdtempSync(join(tmpdir(), 'plugin-versions-shipped-'))
    try {
      writeFile(shipped, 'notes/manifest.json', MANIFEST('md.numen.notes'))
      writeFile(
        shipped,
        'plugins-index.json',
        JSON.stringify({
          plugins: [
            { id: 'md.numen.notes', version: '0.0.0' },
            { id: 'md.numen.todos', version: '0.0.0' },
          ],
        }),
      )

      const stamped = stampPlugins(shipped, readVersionsById(root))

      assert.deepEqual(stamped, [{ name: 'notes', version: '2026.12.1' }])
      assert.equal(
        JSON.parse(readFileSync(join(shipped, 'notes/manifest.json'), 'utf8')).version,
        '2026.12.1',
      )
      assert.deepEqual(
        JSON.parse(readFileSync(join(shipped, 'plugins-index.json'), 'utf8')).plugins.map(
          (one) => one.version,
        ),
        ['2026.12.1', '2026.11.1'],
      )
    } finally {
      rmSync(shipped, { recursive: true, force: true })
    }
  }))

test('a shipped plugin the repository does not have is refused', () =>
  withRepository((root) => {
    const shipped = mkdtempSync(join(tmpdir(), 'plugin-versions-shipped-'))
    try {
      writeFile(shipped, 'other/manifest.json', MANIFEST('md.numen.other'))
      assert.throws(
        () => stampPlugins(shipped, readVersionsById(root)),
        /other under .* is no plugin/,
      )
    } finally {
      rmSync(shipped, { recursive: true, force: true })
    }
  }))
