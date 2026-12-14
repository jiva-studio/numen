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

const createGoMod = (path, requires = [], replaces = []) =>
  [
    `module ${path}`,
    '',
    'go 1.24',
    ...requires.map((one) => `require ${one} v0.0.0`),
    ...replaces.map(([from, to]) => `replace ${from} => ${to}`),
    '',
  ].join('\n')

const createPackageJson = (name, fields = {}) => `${JSON.stringify({ name, ...fields }, null, 2)}\n`

const SDK = 'example.org/repo/libs/sdk-go'
const SDK_HOST = 'example.org/repo/libs/sdk-go/host'
const SHARED = 'example.org/repo/libs/shared'

/** A repository whose plugins build from its modules: notes by go.mod, todos by package.json. */
const withModules = (run) =>
  withRepository((root) => {
    commit(
      root,
      {
        'go.work': [
          'go 1.24',
          '',
          'use (',
          '\t./libs/sdk-go',
          '\t./libs/sdk-go/host',
          '\t./plugins/notes',
          ')',
          '',
          `replace ${SDK} v0.0.0 => ./libs/sdk-go`,
          '',
        ].join('\n'),
        'libs/sdk-go/go.mod': createGoMod(SDK, [SHARED], [[SHARED, '../shared']]),
        'libs/sdk-go/sdk.go': 'package sdk\n',
        'libs/sdk-go/host/go.mod': createGoMod(SDK_HOST),
        'libs/sdk-go/host/host.go': 'package host\n',
        'libs/shared/go.mod': createGoMod(SHARED),
        'libs/shared/shared.go': 'package shared\n',
        'libs/other/go.mod': createGoMod('example.org/repo/libs/other'),
        'libs/other/other.go': 'package other\n',
        'plugins/notes/go.mod': createGoMod('example.org/repo/plugins/notes', [SDK]),
        'package.json': `${JSON.stringify({ private: true, workspaces: ['libs/ts/*'] })}\n`,
        'libs/ts/sdk/package.json': createPackageJson('@x/sdk', {
          dependencies: { '@x/protocol': '*' },
          devDependencies: { '@x/stories': '*' },
        }),
        'libs/ts/sdk/index.ts': 'export {}\n',
        'libs/ts/protocol/package.json': createPackageJson('@x/protocol'),
        'libs/ts/protocol/index.ts': 'export {}\n',
        'libs/ts/stories/package.json': createPackageJson('@x/stories'),
        'libs/ts/stories/index.ts': 'export {}\n',
        'plugins/todos/package.json': createPackageJson('@x/todos', {
          dependencies: { '@x/sdk': 'workspace:*' },
        }),
      },
      'feat: build the plugins from the modules',
      '2026-12-01T10:00:00Z',
    )
    return run(root)
  })

const listSubjects = (root, folder) =>
  listPluginVersions(root, folder).map((one) => [one.version, one.subject])

test('a commit to a Go module the plugin requires gives it a version, and none to the others', () =>
  withModules((root) => {
    commit(
      root,
      { 'libs/sdk-go/sdk.go': 'package sdk\n// one\n' },
      'feat(sdk-go): one',
      '2026-12-02T10:00:00Z',
    )
    commit(
      root,
      { 'libs/shared/shared.go': 'package shared\n// one\n' },
      'fix(shared): one',
      '2026-12-03T10:00:00Z',
    )
    commit(
      root,
      { 'libs/sdk-go/sdk_test.go': 'package sdk\n' },
      'test(sdk-go): one',
      '2026-12-04T10:00:00Z',
    )
    commit(
      root,
      { 'libs/sdk-go/host/host.go': 'package host\n// one\n' },
      'feat(host): one',
      '2026-12-05T10:00:00Z',
    )
    commit(
      root,
      { 'libs/other/other.go': 'package other\n// one\n' },
      'feat(other): one',
      '2026-12-06T10:00:00Z',
    )

    assert.deepEqual(listSubjects(root, 'notes'), [
      ['2026.11.1', 'feat: add the plugins'],
      ['2026.12.1', 'feat: build the plugins from the modules'],
      ['2026.12.2', 'feat(sdk-go): one'],
      ['2026.12.3', 'fix(shared): one'],
    ])
    assert.equal(readPluginVersion(root, 'todos'), '2026.12.1')
  }))

test('a commit to a workspace package the plugin depends on gives it a version, and none to the others', () =>
  withModules((root) => {
    commit(
      root,
      { 'libs/ts/sdk/index.ts': 'export const a = 1\n' },
      'feat(sdk-ts): one',
      '2026-12-02T10:00:00Z',
    )
    commit(
      root,
      { 'libs/ts/protocol/index.ts': 'export const a = 1\n' },
      'fix(protocol): one',
      '2026-12-03T10:00:00Z',
    )
    commit(
      root,
      { 'libs/ts/stories/index.ts': 'export const a = 1\n' },
      'feat(stories): one',
      '2026-12-04T10:00:00Z',
    )

    assert.deepEqual(listSubjects(root, 'todos'), [
      ['2026.11.1', 'feat: add the plugins'],
      ['2026.12.1', 'feat: build the plugins from the modules'],
      ['2026.12.2', 'feat(sdk-ts): one'],
      ['2026.12.3', 'fix(protocol): one'],
    ])
    assert.equal(readPluginVersion(root, 'notes'), '2026.12.1')
  }))

test('a commit counts against the modules its own tree declares, so no version is taken back', () =>
  withModules((root) => {
    const OTHER = 'example.org/repo/libs/other'
    const changeOther = (n, date) =>
      commit(root, { 'libs/other/other.go': `package other\n// ${n}\n` }, `feat(other): ${n}`, date)
    changeOther('one', '2026-12-02T10:00:00Z')
    commit(
      root,
      {
        'plugins/notes/go.mod': createGoMod(
          'example.org/repo/plugins/notes',
          [SDK, OTHER],
          [[OTHER, '../../libs/other']],
        ),
      },
      'feat(notes): use other',
      '2026-12-03T10:00:00Z',
    )
    changeOther('two', '2026-12-04T10:00:00Z')
    commit(
      root,
      { 'plugins/notes/go.mod': createGoMod('example.org/repo/plugins/notes', [SDK]) },
      'refactor(notes): drop other',
      '2026-12-05T10:00:00Z',
    )
    changeOther('three', '2026-12-06T10:00:00Z')

    assert.equal(readPluginVersion(root, 'notes', 'HEAD~2'), '2026.12.3')
    assert.deepEqual(listSubjects(root, 'notes'), [
      ['2026.11.1', 'feat: add the plugins'],
      ['2026.12.1', 'feat: build the plugins from the modules'],
      ['2026.12.2', 'feat(notes): use other'],
      ['2026.12.3', 'feat(other): two'],
      ['2026.12.4', 'refactor(notes): drop other'],
    ])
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
