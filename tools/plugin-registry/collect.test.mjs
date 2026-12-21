/**
 * How the plugin registry is collected: from a repository written here, and from a GitHub
 * release served by a fake fetch. Nothing goes to the network.
 */
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { execTool } from '../shared/tools.mjs'
import { countContributors, isBot, listChangelog } from './changelog.mjs'
import { createCheck } from './checks.mjs'
import { collectRegistry } from './collect.mjs'
import { describeDownloads, fetchSize } from './downloads.mjs'
import {
  describeManifest,
  getIcon,
  listAddedPermissions,
  pairScreenshots,
  resolveReadmeLinks,
  splitReadme,
} from './entry.mjs'
import { INTERNAL_REPO, RELEASE_FEED, listCommitAccounts } from './internal.mjs'
import { collectExternal, createGitHub, readArtifactPlatform } from './external.mjs'
import { getQuality } from './quality.mjs'
import { readQualityFile } from '../shared/plugin-quality.mjs'
import { assertNoCollision, getContentHash, readSources } from './registry.mjs'
import { createSourceReaders } from './source.mjs'
import { countTests } from './tests.mjs'

const writeAudits = (dir, recordsById) => {
  for (const [id, records] of Object.entries(recordsById)) {
    mkdirSync(join(dir, 'catalog', id), { recursive: true })
    writeFileSync(join(dir, 'catalog', id, 'audit.json'), JSON.stringify({ pluginId: id, records }))
  }
  return dir
}

const manifest = (version, extra = {}) => ({
  id: 'org.example.notes',
  name: 'Example Notes',
  version,
  description: 'Notes for the tests',
  targets: ['desktop.notes'],
  permissions: ['vault:read'],
  contributes: { feature: 'notes', category: 'views' },
  ...extra,
})

const README = '# Example Notes\n\nWrites notes.\n\n<!-- more -->\n\n## Settings\n\nNone.\n'

const createRepository = () => {
  const root = mkdtempSync(join(tmpdir(), 'plugin-registry-'))
  const git = (args, date) =>
    execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', ...args], {
      cwd: root,
      encoding: 'utf8',
      env: { ...process.env, GIT_COMMITTER_DATE: date, GIT_AUTHOR_DATE: date },
    })
  const write = (path, text) => {
    mkdirSync(join(root, path, '..'), { recursive: true })
    writeFileSync(join(root, path), text)
  }
  const commit = (subject, date) => {
    git(['add', '-A'], date)
    git(['commit', '--quiet', '-m', subject], date)
  }
  git(['init', '--quiet'], '2026-11-01T00:00:00Z')
  write('LICENSE', 'GNU AFFERO GENERAL PUBLIC LICENSE\nVersion 3, 19 November 2007\n')
  write('plugins/notes/manifest.json', JSON.stringify(manifest('0.0.0')))
  write('plugins/notes/README.md', README)
  write('plugins/notes/screenshots/editor-light.webp', 'light')
  write('plugins/notes/screenshots/editor-dark.webp', 'dark')
  commit('feat(notes): add notes', '2026-11-01T10:00:00Z')
  write('plugins/notes/main.ts', 'export {}\n')
  commit('test(notes): cover the editor', '2026-11-02T10:00:00Z')
  write('plugins/notes/main.ts', 'export const a = 1\n')
  write(
    'plugins/notes/manifest.json',
    JSON.stringify(manifest('0.0.0', { permissions: ['vault:read', 'link:open'] })),
  )
  commit('feat(notes): open links', '2026-11-03T10:00:00Z')
  write('plugins/notes/main.ts', 'export const a = 2\n')
  commit('fix(notes): keep the cursor', '2026-11-04T10:00:00Z')
  write('tools/plugin-registry/registry.json', JSON.stringify({ external: [] }))
  return root
}

const withRepository = async (check) => {
  const root = createRepository()
  try {
    await check(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

const collectOffline = (root, extra = {}) =>
  collectRegistry({
    root,
    outDir: join(root, 'out'),
    previous: null,
    quality: null,
    sources: join(root, 'tools', 'plugin-registry', 'registry.json'),
    isOffline: true,
    generatedAt: '2026-11-26T00:00:00.000Z',
    ...extra,
  })

test('an internal plugin takes its manifest, README, screenshots and license', async () => {
  await withRepository(async (root) => {
    const [plugin] = (await collectOffline(root)).plugins

    assert.equal(plugin.id, 'org.example.notes')
    assert.equal(plugin.version, '2026.11.4')
    assert.equal(plugin.isOfficial, false)
    assert.equal(plugin.isPaid, false)
    assert.deepEqual(plugin.legal, [])
    assert.equal(plugin.license, 'AGPL-3.0')
    assert.equal(plugin.readme.intro, 'Writes notes.')
    assert.deepEqual(plugin.screenshots, [
      {
        name: 'editor',
        light: 'plugins/notes/screenshots/editor-light.webp',
        dark: 'plugins/notes/screenshots/editor-dark.webp',
      },
    ])
    assert.deepEqual(
      plugin.permissions.map((one) => one.id),
      ['vault:read', 'link:open'],
    )
    assert.equal(plugin.permissions[1].description, 'Open links in your browser.')
  })
})

test('each commit that changed the plugin is a version, and the changelog lists its features and fixes', async () => {
  await withRepository(async (root) => {
    const [plugin] = (await collectOffline(root)).plugins

    assert.deepEqual(plugin.changelog, [
      { version: '2026.11.4', date: '2026-11-04T10:00:00Z', changes: ['keep the cursor'] },
      { version: '2026.11.3', date: '2026-11-03T10:00:00Z', changes: ['open links'] },
      { version: '2026.11.1', date: '2026-11-01T10:00:00Z', changes: ['add notes'] },
    ])
    assert.equal(plugin.updatedAt, '2026-11-04T10:00:00Z')
  })
})

test('a commit to a workspace package the plugin depends on is a version in its changelog', async () => {
  await withRepository(async (root) => {
    const run = (args, date) =>
      execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', ...args], {
        cwd: root,
        env: { ...process.env, GIT_COMMITTER_DATE: date, GIT_AUTHOR_DATE: date },
      })
    const write = (path, text) => {
      mkdirSync(join(root, path, '..'), { recursive: true })
      writeFileSync(join(root, path), text)
    }
    write('package.json', JSON.stringify({ private: true, workspaces: ['libs/sdk-ts'] }))
    write('libs/sdk-ts/package.json', JSON.stringify({ name: '@example/sdk' }))
    write('libs/sdk-ts/index.ts', 'export {}\n')
    write('plugins/notes/package.json', JSON.stringify({ name: '@example/notes', dependencies: { '@example/sdk': '*' } }))
    run(['add', '-A'], '2026-11-05T10:00:00Z')
    run(['commit', '--quiet', '-m', 'feat(notes): build on the sdk'], '2026-11-05T10:00:00Z')
    write('libs/sdk-ts/index.ts', 'export const a = 1\n')
    run(['add', '-A'], '2026-11-06T10:00:00Z')
    run(['commit', '--quiet', '-m', 'fix(sdk-ts): keep the selection'], '2026-11-06T10:00:00Z')

    const [plugin] = (await collectOffline(root)).plugins

    assert.equal(plugin.version, '2026.11.6')
    assert.deepEqual(plugin.changelog[0], {
      version: '2026.11.6',
      date: '2026-11-06T10:00:00Z',
      changes: ['keep the selection'],
    })
    assert.equal(plugin.updatedAt, '2026-11-06T10:00:00Z')
  })
})

test('a commit to the markdown or the tests of a plugin is no version', async () => {
  await withRepository(async (root) => {
    writeFileSync(join(root, 'plugins/notes/README.md'), `${README}\nMore.\n`)
    writeFileSync(join(root, 'plugins/notes/notes_test.go'), GO_TESTS)
    execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', 'add', '-A'], { cwd: root })
    execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', 'commit', '--quiet', '-m', 'fix(notes): reword the readme'], {
      cwd: root,
      env: { ...process.env, GIT_COMMITTER_DATE: '2026-11-05T10:00:00Z', GIT_AUTHOR_DATE: '2026-11-05T10:00:00Z' },
    })

    const [plugin] = (await collectOffline(root)).plugins

    assert.equal(plugin.version, '2026.11.4')
    assert.equal(plugin.changelog[0].version, '2026.11.4')
    assert.equal(plugin.updatedAt, '2026-11-05T10:00:00Z')
  })
})

test('the permissions a new version adds are listed until the next version', async () => {
  await withRepository(async (root) => {
    const first = await collectOffline(root)
    const previous = {
      ...first,
      plugins: [{ ...first.plugins[0], version: '1.0.0', permissions: [{ id: 'vault:read' }] }],
    }
    const second = await collectOffline(root, { previous })

    assert.deepEqual(second.plugins[0].permissionsAdded, ['link:open'])
    assert.equal(
      second.plugins[0].checks.find((one) => one.id === 'permissions').status,
      'warn',
    )
    const third = await collectOffline(root, { previous: second })
    assert.deepEqual(third.plugins[0].permissionsAdded, ['link:open'])
  })
})

test('a registry collected again from the same tree has the same content hash', async () => {
  await withRepository(async (root) => {
    const first = await collectOffline(root)
    const second = await collectOffline(root, { generatedAt: '2026-11-27T00:00:00.000Z' })

    assert.equal(second.contentHash, first.contentHash)
  })
})

test('the quality of an internal plugin is read from its own quality file', async () => {
  await withRepository(async (root) => {
    const quality = join(root, 'quality')
    mkdirSync(join(quality, 'catalog', 'org.example.notes'), { recursive: true })
    writeFileSync(
      join(quality, 'catalog', 'org.example.notes', 'quality.json'),
      JSON.stringify({
        pluginId: 'org.example.notes',
        measuredAt: '2026-11-26T00:00:00Z',
        targets: [
          { kind: 'go', mutationScore: 81.5, coverage: 72.3, measuredAt: '2026-11-26T00:00:00Z' },
          { kind: 'ts', mutationScore: null, coverage: 64, measuredAt: '2026-11-25T00:00:00Z' },
        ],
        tests: { go: 99, typescript: 99, stories: 99 },
      }),
    )
    writeFileSync(join(root, 'plugins/notes/notes_test.go'), GO_TESTS)
    const [plugin] = (await collectOffline(root, { quality })).plugins

    assert.deepEqual(plugin.quality, {
      reportedBy: 'numen',
      targets: [
        { kind: 'go', mutationScore: 81.5, coverage: 72.3, measuredAt: '2026-11-26T00:00:00Z' },
        { kind: 'ts', mutationScore: null, coverage: 64, measuredAt: '2026-11-25T00:00:00Z' },
      ],
      tests: { go: 2, typescript: 0, stories: 0 },
    })
  })
})

const GO_TESTS = `package notes

import "testing"

func TestSave(t *testing.T) {}

func TestMain(m *testing.M) {}

func FuzzParse(f *testing.F) {}

func testHelper(t *testing.T) {}
`

const TS_TESTS = `import { describe, expect, it, test } from 'vitest'

describe('notes', () => {
  it('saves', () => expect(1).toBe(1))
  it.each([1, 2, 3])('keeps %i', () => {})
  test.skip('waits', () => {})
  const unit = 'it'
})
`

const STORIES = `import type { Meta, StoryObj } from '@storybook/vue3'

const meta = {} satisfies Meta
export default meta
type Story = StoryObj<typeof meta>

export const Empty: Story = {}
export const Filled: Story = {}
export const fixture = {}
`

test('the tests of a plugin folder are counted from its sources', () => {
  const dir = mkdtempSync(join(tmpdir(), 'plugin-tests-'))
  try {
    const write = (path, text) => {
      mkdirSync(join(dir, path, '..'), { recursive: true })
      writeFileSync(join(dir, path), text)
    }
    write('backend/notes_test.go', GO_TESTS)
    write('backend/notes.go', 'package notes\n\nfunc TestLike(t *testing.T) {}\n')
    write('backend/testdata/fixture_test.go', GO_TESTS)
    write('frontend/model/notes.test.ts', TS_TESTS)
    write('frontend/ui/Notes.stories.ts', STORIES)
    write('node_modules/lib/lib.test.ts', TS_TESTS)

    assert.deepEqual(countTests(dir), { go: 2, typescript: 3, stories: 2 })
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

const COMMENTED_GO_TESTS = `package notes

import "testing"

func TestSave(t *testing.T) {}

/*
func TestRemoved(t *testing.T) {}
*/

// func TestDisabled(t *testing.T) {}

const sample = \`
func TestQuoted(t *testing.T) {}
\`
`

const COMMENTED_TS_TESTS = `import { it } from 'vitest'

it('saves', () => {})
/*
it('was removed', () => {})
*/
// it.skip('is disabled', () => {})
const sample = "it('is quoted', () => {})"
`

const COMMENTED_STORIES = `export const Filled = {}
/*
export const Removed = {}
*/
// export const Disabled = {}
`

test('a commented-out test or story is not counted', () => {
  const dir = mkdtempSync(join(tmpdir(), 'plugin-tests-'))
  try {
    const write = (path, text) => {
      mkdirSync(join(dir, path, '..'), { recursive: true })
      writeFileSync(join(dir, path), text)
    }
    write('backend/notes_test.go', COMMENTED_GO_TESTS)
    write('frontend/model/notes.test.ts', COMMENTED_TS_TESTS)
    write('frontend/ui/Notes.stories.ts', COMMENTED_STORIES)

    assert.deepEqual(countTests(dir), { go: 1, typescript: 1, stories: 1 })
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('an internal plugin with tests and no measurement lists its test counts', async () => {
  await withRepository(async (root) => {
    writeFileSync(join(root, 'plugins/notes/notes_test.go'), GO_TESTS)
    const [plugin] = (await collectOffline(root)).plugins

    assert.deepEqual(plugin.quality, {
      reportedBy: 'numen',
      targets: [],
      tests: { go: 2, typescript: 0, stories: 0 },
    })
  })
})

test('an internal plugin with no tests and no measurement has no quality', async () => {
  await withRepository(async (root) => {
    const [plugin] = (await collectOffline(root)).plugins

    assert.equal(plugin.quality, null)
  })
})

test('an author who reports only test counts has no measured target', () => {
  const file = readQualityFile({ pluginId: 'org.example.a', tests: { stories: 4 } }, 'org.example.a')

  assert.deepEqual(getQuality(file, 'author', file?.tests), {
    reportedBy: 'author',
    targets: [],
    tests: { go: 0, typescript: 0, stories: 4 },
  })
  assert.equal(
    readQualityFile({ pluginId: 'org.example.a', tests: { go: 1.5 } }, 'org.example.a'),
    null,
  )
})

test('the contributions a person sees are read from the manifest', () => {
  const fields = describeManifest(
    manifest('1.0.0', {
      contributes: {
        category: 'readers',
        tabKinds: [{ kind: 'reader:reader-pdf', title: 'PDF Reader' }],
        readers: [{ id: 'reader-pdf', contentTypes: ['application/pdf'] }],
        textKinds: [{ kind: 'page-text', title: 'Text layer' }],
        themes: [{ id: 'amber', name: 'Amber', file: 'themes/amber.css' }],
        commands: [{ id: 'tree.open', title: 'Open the file tree' }],
        handlers: [{ command: 'app:file.createText', title: 'Recognize text' }],
        slots: [
          { slot: 'fileTree.context', command: 'app:file.createText' },
          { slot: 'titleBar.commands', command: 'tree.open' },
          { slot: 'titleBar.status', view: 'sync', title: 'Sync status' },
        ],
        connectionTypes: [{ id: 'openai', title: 'OpenAI', description: 'Models from OpenAI.' }],
        searchFunctions: { version: 1, functions: [{ name: 'hasOpenTask', description: 'open tasks' }] },
      },
    }),
  )

  assert.deepEqual(fields.tabKinds, [{ kind: 'reader:reader-pdf', title: 'PDF Reader' }])
  assert.deepEqual(fields.fileTypes, [{ contentType: 'application/pdf', title: 'PDF Reader' }])
  assert.deepEqual(fields.textKinds, [{ kind: 'page-text', title: 'Text layer' }])
  assert.deepEqual(fields.themes, [{ id: 'amber', name: 'Amber' }])
  assert.deepEqual(fields.slots, [
    { slot: 'fileTree.context', title: 'Recognize text', target: 'app:file.createText' },
    { slot: 'titleBar.commands', title: 'Open the file tree', target: 'tree.open' },
    { slot: 'titleBar.status', title: 'Sync status', target: 'sync' },
  ])
  assert.deepEqual(fields.connectionTypes, [
    { id: 'openai', title: 'OpenAI', description: 'Models from OpenAI.' },
  ])
  assert.deepEqual(fields.searchFunctions, [{ name: 'hasOpenTask', description: 'open tasks' }])
})

test('a slot entry that runs a shared command the plugin does not handle takes the title of the shared command', () => {
  const fields = describeManifest(
    manifest('1.0.0', {
      contributes: {
        category: 'tools',
        slots: [
          { slot: 'fileTree.context', command: 'app:file.createText' },
          { slot: 'plexGraph.context', command: 'app:file.copyPath' },
        ],
      },
    }),
  )

  assert.deepEqual(fields.slots, [
    { slot: 'fileTree.context', title: 'Create text', target: 'app:file.createText' },
    { slot: 'plexGraph.context', title: '', target: 'app:file.copyPath' },
  ])
})

/** A fetch that answers each method of a URL from `routes`, and records what it was asked. */
const createSizeFetcher = (routes, requests = []) => async (url, init) => {
  const method = init?.method ?? 'GET'
  requests.push(`${method} ${url}${init?.headers?.Range ? ` ${init.headers.Range}` : ''}`)
  const route = routes[`${method} ${url}`]
  if (!route) return new Response(null, { status: 404 })
  return new Response(method === 'HEAD' ? null : (route.body ?? 'x'), {
    status: route.status ?? 200,
    headers: route.headers ?? {},
  })
}

const ARCHIVE = 'https://example.org/releases/runtime-linux-x64.tgz'
const MIRROR = 'https://mirror.example.org/runtime-linux-x64.tgz'

test('the size of a file is the Content-Length its server answers a HEAD request with', async () => {
  const fetcher = createSizeFetcher({ [`HEAD ${ARCHIVE}`]: { headers: { 'content-length': '8257032' } } })

  assert.equal(await fetchSize(ARCHIVE, fetcher), 8257032)
})

test('a server that answers HEAD without a length is asked for the first byte, and the range total is the size', async () => {
  const requests = []
  const fetcher = createSizeFetcher(
    {
      [`HEAD ${ARCHIVE}`]: {},
      [`GET ${ARCHIVE}`]: { status: 206, headers: { 'content-range': 'bytes 0-0/13060028' } },
    },
    requests,
  )

  assert.equal(await fetchSize(ARCHIVE, fetcher), 13060028)
  assert.deepEqual(requests, [`HEAD ${ARCHIVE}`, `GET ${ARCHIVE} bytes=0-0`])
})

test('a server that ignores the range answers with the whole file, whose length is the size', async () => {
  const fetcher = createSizeFetcher({
    [`HEAD ${ARCHIVE}`]: { status: 405 },
    [`GET ${ARCHIVE}`]: { body: 'archive', headers: { 'content-length': '7' } },
  })

  assert.equal(await fetchSize(ARCHIVE, fetcher), 7)
})

test('a file its server does not have, or a server that cannot be reached, has no size', async () => {
  const refuse = async () => {
    throw new TypeError('fetch failed')
  }

  assert.equal(await fetchSize(ARCHIVE, createSizeFetcher({})), null)
  assert.equal(await fetchSize(ARCHIVE, refuse), null)
})

test('a download whose first URL answers with no size is asked at its mirror', async () => {
  const fetcher = createSizeFetcher({ [`HEAD ${MIRROR}`]: { headers: { 'content-length': '8257032' } } })
  const dependencies = [
    {
      id: 'onnxruntime',
      kind: 'runtime',
      version: '1.23.0',
      sources: [{ platform: 'linux/amd64', sourceUrls: [ARCHIVE, MIRROR], checksumSha256: 'aa' }],
    },
    { id: 'model', kind: 'model', version: '1', sourceUrl: ARCHIVE, checksumSha256: 'bb' },
  ]

  const downloads = await describeDownloads(dependencies, new Map([['bb', 42]]), (url) =>
    fetchSize(url, fetcher),
  )

  assert.deepEqual(downloads, [
    {
      id: 'onnxruntime',
      kind: 'runtime',
      version: '1.23.0',
      platforms: [{ platform: 'linux/amd64', size: 8257032, sha256: 'aa' }],
    },
    { id: 'model', kind: 'model', version: '1', platforms: [{ platform: 'any', size: 42, sha256: 'bb' }] },
  ])
})

const commitAs = (root, name, email, date) => {
  writeFileSync(join(root, 'plugins/notes/main.ts'), `export const by = ${JSON.stringify(name)}\n`)
  const env = { ...process.env, GIT_COMMITTER_DATE: date, GIT_AUTHOR_DATE: date }
  execTool('git', ['add', '-A'], { cwd: root, env })
  execTool('git', ['-c', `user.name=${name}`, '-c', `user.email=${email}`, 'commit', '--quiet', '-m', 'fix(notes): x'], {
    cwd: root,
    env,
  })
}

test('an internal plugin takes its contributors from the history of its folder', async () => {
  await withRepository(async (root) => {
    const [plugin] = (await collectOffline(root)).plugins

    assert.deepEqual(plugin.contributors, [
      { name: 'Test', commits: 4, login: null, avatarUrl: null },
    ])
  })
})

test('one person with two spellings of their name is one contributor, named as in their newest commit', async () => {
  await withRepository(async (root) => {
    commitAs(root, 'Tést Person', 'TEST@example.org', '2026-11-05T10:00:00Z')
    commitAs(root, 'dependabot[bot]', '49699333+dependabot[bot]@users.noreply.github.com', '2026-11-06T10:00:00Z')
    const registry = await collectOffline(root)

    assert.deepEqual(registry.plugins[0].contributors, [
      { name: 'Tést Person', commits: 5, login: null, avatarUrl: null },
    ])
    assert.doesNotMatch(JSON.stringify(registry), /test@example\.org/i)
  })
})

test('contributors are ordered by their commits, then by name', () => {
  const authors = [
    ['1', 'Bea', 'bea@example.org'],
    ['2', 'Ann', 'ann@example.org'],
    ['3', 'Cid', 'cid@example.org'],
    ['4', 'Cid', 'cid@example.org'],
    ['5', 'Bea', 'bea@example.org'],
    ['6', 'Cid', 'cid@example.org'],
  ].map(([hash, name, email]) => ({ hash, name, email }))

  assert.deepEqual(
    countContributors(authors).map(({ name, commits }) => ({ name, commits })),
    [
      { name: 'Cid', commits: 3 },
      { name: 'Bea', commits: 2 },
      { name: 'Ann', commits: 1 },
    ],
  )
})

test('a contributor takes the GitHub account of their newest commit that has one', () => {
  const authors = [
    { hash: 'c3', name: 'Ann B', email: 'ann@example.org' },
    { hash: 'c2', name: 'Ann', email: 'Ann@Example.org' },
    { hash: 'c1', name: 'Ann', email: 'ann@example.org' },
  ]
  const accounts = new Map([
    ['c2', { login: 'ann-new', avatarUrl: 'https://avatars.githubusercontent.com/u/2?v=4' }],
    ['c1', { login: 'ann-old', avatarUrl: 'https://avatars.githubusercontent.com/u/1?v=4' }],
  ])

  assert.deepEqual(countContributors(authors, accounts), [
    {
      name: 'Ann B',
      commits: 3,
      login: 'ann-new',
      avatarUrl: 'https://avatars.githubusercontent.com/u/2?v=4',
    },
  ])
})

test('a bot is a GitHub App author, by its name or its noreply address', () => {
  assert.equal(isBot({ name: 'dependabot[bot]', email: 'support@github.com' }), true)
  assert.equal(
    isBot({ name: 'Renovate', email: '29139614+renovate[bot]@users.noreply.github.com' }),
    true,
  )
  assert.equal(isBot({ name: 'Claude', email: 'noreply@anthropic.com' }), false)
  assert.equal(isBot({ name: 'Ann', email: '12+ann@users.noreply.github.com' }), false)
})

test('the icon is the first one the manifest declares on a tab kind, a command, a slot or a setting', () => {
  assert.equal(
    getIcon({
      contributes: {
        category: 'views',
        slots: [{ icon: 'waypoints' }],
        commands: [{ id: 'a' }, { id: 'b', icon: 'message-square' }],
        tabKinds: [{ id: 'chat', icon: 'bot' }],
      },
    }),
    'bot',
  )
  assert.equal(getIcon({ contributes: { slots: [{ icon: 'waypoints' }] } }), 'waypoints')
  assert.equal(
    getIcon({ settings: [{ key: 'model', icon: 'audio-lines' }], contributes: { category: 'engines' } }),
    'audio-lines',
  )
})

test('the icon of contributes is shown before the icon of a tab kind', () => {
  assert.equal(
    getIcon({ contributes: { icon: 'cloud', tabKinds: [{ id: 'chat', icon: 'bot' }] } }),
    'cloud',
  )
})

test('an icon lucide does not have is an error', () => {
  assert.throws(
    () => describeManifest(manifest('1.0.0', { contributes: { icon: 'heading' } })),
    /"heading" is not a lucide icon/,
  )
  assert.throws(
    () => describeManifest(manifest('1.0.0', { contributes: { slots: [{ slot: 'titleBar', view: 'bar', icon: 'no-such-icon' }] } })),
    /"no-such-icon" is not a lucide icon/,
  )
})

test('a plugin that declares no icon takes the icon of its category', async () => {
  await withRepository(async (root) => {
    const [plugin] = (await collectOffline(root)).plugins

    assert.equal(plugin.icon, 'layout-panel-left')
    assert.equal(getIcon({ contributes: { category: 'engines' } }), 'cpu')
    assert.equal(getIcon({}), 'puzzle')
  })
})

test('the registry lists the featured ids of the sources file', async () => {
  await withRepository(async (root) => {
    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ featured: ['org.example.notes'], external: [] }),
    )

    assert.deepEqual((await collectOffline(root)).featured, ['org.example.notes'])
  })
})

test('a featured id that no plugin has is an error', async () => {
  await withRepository(async (root) => {
    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ featured: ['org.example.missing'], external: [] }),
    )

    await assert.rejects(collectOffline(root), /featured org\.example\.missing is not in the registry/)
  })
})

test('an external source with the id of an internal plugin is an error', () => {
  assert.throws(
    () =>
      assertNoCollision(
        [{ id: 'org.example.notes', repo: 'someone/notes-plus' }],
        [{ id: 'org.example.notes', folder: 'notes' }],
      ),
    /id of an internal plugin/,
  )
  assert.throws(
    () =>
      assertNoCollision(
        [{ id: 'org.someone.notes', repo: 'someone/notes' }],
        [{ id: 'org.example.notes', folder: 'notes' }],
      ),
    /internal plugin folder/,
  )
})

test('an external source under the official prefix from another owner is an error', async () => {
  await withRepository(async (root) => {
    const file = join(root, 'tools', 'plugin-registry', 'registry.json')
    writeFileSync(
      file,
      JSON.stringify({ external: [{ id: 'md.numen.fake', repo: 'someone/fake', author: 'Someone' }] }),
    )

    assert.throws(() => readSources(file), /md\.numen\. from outside jiva-studio/)
  })
})

test('the content hash leaves out generation and measurement times and ETags', () => {
  const registry = (time) => ({
    schema: 1,
    generatedAt: time,
    plugins: [{ id: 'a', source: { etag: time }, quality: { targets: [{ measuredAt: time }] } }],
  })

  assert.equal(getContentHash(registry('2026-11-01')), getContentHash(registry('2026-11-02')))
})

test('a README is split at the more line without its title', () => {
  assert.deepEqual(splitReadme(README), {
    intro: 'Writes notes.',
    text: 'Writes notes.\n\n\n\n## Settings\n\nNone.',
    hasIntro: true,
  })
  assert.equal(splitReadme('# T\n\nNo marker.').hasIntro, false)
  assert.equal(splitReadme(null), null)
})

test('screenshots are paired by name, and other files are left out', () => {
  assert.deepEqual(
    pairScreenshots(['b-dark.webp', 'a-light.webp', 'notes.txt'], (name) => `s/${name}`),
    [
      { name: 'a', light: 's/a-light.webp', dark: null },
      { name: 'b', light: null, dark: 's/b-dark.webp' },
    ],
  )
})

test('the changelog lists the versions of features and fixes, newest first', () => {
  const versions = [
    { version: '2026.11.1', date: '1', subject: 'chore: a' },
    { version: '2026.11.2', date: '2', subject: 'fix(pdf): b' },
    { version: '2026.11.3', date: '3', subject: 'feat!: c' },
    { version: '2026.11.4', date: '4', subject: 'refactor: d' },
  ]

  assert.deepEqual(listChangelog(versions), [
    { version: '2026.11.3', date: '3', changes: ['c'] },
    { version: '2026.11.2', date: '2', changes: ['b'] },
  ])
  assert.deepEqual(listChangelog(versions, 1), [{ version: '2026.11.3', date: '3', changes: ['c'] }])
})

test('a README loses the pictures of its screenshots', () => {
  const readme = '# T\n\nWrites.\n\n<!-- more -->\n\n<picture>\n  <img src="screenshots/a-light.webp">\n</picture>\n\n## Use'
  assert.equal(splitReadme(readme).text, 'Writes.\n\n\n\n## Use')
})

test('a version seen before keeps the permissions it added', () => {
  const previous = { version: '2.0.0', permissions: [{ id: 'a' }], permissionsAdded: ['a'] }

  assert.deepEqual(listAddedPermissions({ version: '2.0.0', permissions: [{ id: 'a' }] }, previous), ['a'])
  assert.deepEqual(listAddedPermissions({ version: '2.0.0', permissions: [] }, undefined), [])
})

test('an artifact name states its platform and architecture', () => {
  assert.deepEqual(readArtifactPlatform('plugin-darwin-arm64.tar.gz'), {
    platform: 'macos',
    arch: 'arm64',
  })
  assert.deepEqual(readArtifactPlatform('plugin_windows_x86_64.zip'), {
    platform: 'windows',
    arch: 'amd64',
  })
  assert.equal(readArtifactPlatform('checksums.txt'), null)
})

const ARTIFACT = Buffer.from('artifact')
const ARTIFACT_SHA = createHash('sha256').update(ARTIFACT).digest('hex')
const REPO = 'someone/plugin-word-count'
const ASSET_URL = `https://github.com/${REPO}/releases/download/v2.0.0/word-count-linux-amd64.tar.gz`

const createRelease = () => ({
  [`https://api.github.com/repos/${REPO}/releases/latest`]: {
    etag: '"r2"',
    json: {
      tag_name: 'v2.0.0',
      published_at: '2026-11-20T00:00:00Z',
      assets: [
        {
          name: 'word-count-linux-amd64.tar.gz',
          size: ARTIFACT.length,
          digest: `sha256:${ARTIFACT_SHA}`,
          browser_download_url: ASSET_URL,
        },
      ],
    },
  },
  [`https://raw.githubusercontent.com/${REPO}/v2.0.0/manifest.json`]: {
    text: JSON.stringify({
      ...manifest('2.0.0'),
      id: 'org.someone.word-count',
      name: 'Word Count',
      contributes: { category: 'tools', licenses: [{ id: 'pro', title: 'Pro' }] },
      legal: [{ id: 'terms', title: 'Terms', url: 'https://numen.md/word-count/terms' }],
    }),
  },
  [`https://raw.githubusercontent.com/${REPO}/v2.0.0/README.md`]: {
    text: '# Word Count\n\nCounts words.\n\n<!-- more -->\n\nMore.\n',
  },
  [`https://raw.githubusercontent.com/${REPO}/v2.0.0/quality.json`]: {
    text: JSON.stringify({
      pluginId: 'org.someone.word-count',
      measuredAt: '2026-11-19T00:00:00Z',
      targets: [
        { kind: null, mutationScore: 70, coverage: 90, measuredAt: '2026-11-19T00:00:00Z' },
        { kind: 'rust', mutationScore: 99, coverage: 99, measuredAt: '2026-11-19T00:00:00Z' },
      ],
      tests: { go: 12, typescript: -1 },
    }),
  },
  [`https://api.github.com/repos/${REPO}`]: { json: { license: { spdx_id: 'MIT' } } },
  [`https://api.github.com/repos/${REPO}/contents/screenshots?ref=v2.0.0`]: {
    json: [
      { type: 'file', name: 'main-light.webp', download_url: 'https://raw.example/main-light.webp' },
      { type: 'file', name: 'main-dark.webp', download_url: 'https://raw.example/main-dark.webp' },
    ],
  },
  'https://raw.example/main-light.webp': { text: 'L' },
  'https://raw.example/main-dark.webp': { text: 'D' },
  [ASSET_URL]: { body: ARTIFACT },
  [`https://api.github.com/repos/${REPO}/releases?per_page=30`]: {
    json: [
      { tag_name: 'v2.0.0', published_at: '2026-11-20T00:00:00Z', body: '- Counts lines', draft: false },
      { tag_name: 'v2.1.0', published_at: '2026-11-21T00:00:00Z', body: 'draft', draft: true },
    ],
  },
})

const createFetcher = (routes, requests) => async (url, init = {}) => {
  requests.push(url)
  const route = routes[url]
  if (!route) return new Response('', { status: 404 })
  if (route.etag && init.headers?.['If-None-Match'] === route.etag) {
    return new Response(null, { status: 304 })
  }
  const headers = route.etag ? { etag: route.etag } : {}
  if (route.json) return new Response(JSON.stringify(route.json), { status: 200, headers })
  return new Response(route.body ?? route.text, { status: 200, headers })
}

const VERIFIERS = {
  canVerifyAttestation: () => true,
  verifyAttestation: async () => createCheck('attestation', 'pass', 'verified'),
  inspectRelease: async () => null,
  scanRelease: async () => null,
}

const withOutput = async (check) => {
  const outDir = mkdtempSync(join(tmpdir(), 'plugin-registry-out-'))
  try {
    return await check(outDir)
  } finally {
    rmSync(outDir, { recursive: true, force: true })
  }
}

const SOURCE = { id: 'org.someone.word-count', repo: REPO, author: 'Someone' }

const getContentId = (text) => createHash('sha256').update(text).digest('hex').slice(0, 16)

test('an external plugin is read from its latest release', async () => {
  await withOutput(async (outDir) => {
    const requests = []
    const fetcher = createFetcher(createRelease(), requests)
    const entry = await collectExternal(SOURCE, {
      github: createGitHub({ fetcher }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      qualityOutDir: join(outDir, 'quality'),
      verifiers: VERIFIERS,
    })

    assert.equal(entry.version, '2.0.0')
    assert.equal(entry.isPaid, true)
    assert.deepEqual(entry.legal, [{ id: 'terms', title: 'Terms', url: 'https://numen.md/word-count/terms' }])
    assert.equal(entry.license, 'MIT')
    assert.equal(entry.author, 'Someone')
    assert.deepEqual(entry.contributors, [])
    assert.equal(entry.icon, 'wrench')
    assert.deepEqual(entry.source, {
      kind: 'external',
      repo: REPO,
      url: `https://github.com/${REPO}`,
      tag: 'v2.0.0',
      etag: '"r2"',
    })
    assert.deepEqual(entry.platforms, ['linux'])
    assert.equal(entry.artifacts[0].sha256, ARTIFACT_SHA)
    assert.equal(entry.checks.find((one) => one.id === 'attestation').status, 'pass')
    assert.equal(entry.checks.find((one) => one.id === 'vulnerabilities').status, 'skipped')
    assert.equal(entry.checks.find((one) => one.id === 'mutation').status, 'warn')
    assert.equal(entry.checks.find((one) => one.id === 'tests').status, 'pass')
    assert.deepEqual(entry.screenshots, [
      {
        name: 'main',
        light: `plugins/registry/org.someone.word-count/screenshots/${getContentId('L')}/main-light.webp`,
        dark: `plugins/registry/org.someone.word-count/screenshots/${getContentId('D')}/main-dark.webp`,
      },
    ])
    assert.equal(
      readFileSync(
        join(outDir, 'org.someone.word-count', 'screenshots', getContentId('D'), 'main-dark.webp'),
        'utf8',
      ),
      'D',
    )
    assert.deepEqual(entry.changelog, [
      { version: '2.0.0', date: '2026-11-20T00:00:00Z', notes: '- Counts lines' },
    ])
    const targets = [
      { kind: null, mutationScore: 70, coverage: 90, measuredAt: '2026-11-19T00:00:00Z' },
    ]
    const tests = { go: 12, typescript: 0, stories: 0 }
    assert.deepEqual(entry.quality, { reportedBy: 'author', targets, tests })
    assert.deepEqual(
      JSON.parse(
        readFileSync(join(outDir, 'quality', 'catalog', 'org.someone.word-count', 'quality.json'), 'utf8'),
      ),
      { pluginId: 'org.someone.word-count', measuredAt: '2026-11-19T00:00:00Z', targets, tests },
    )
  })
})

test('an external screenshot that changes under the same name is published at a new path', async () => {
  const collectLightPath = (routes) =>
    withOutput(async (outDir) => {
      const entry = await collectExternal(SOURCE, {
        github: createGitHub({ fetcher: createFetcher(routes, []) }),
        previousById: new Map(),
        knownSizes: new Map(),
        getSize: async () => null,
        outDir,
        verifiers: VERIFIERS,
      })
      return entry.screenshots[0].light
    })
  const before = await collectLightPath(createRelease())
  const after = await collectLightPath({
    ...createRelease(),
    'https://raw.example/main-light.webp': { text: 'L, redrawn' },
  })

  assert.equal(
    after,
    `plugins/registry/org.someone.word-count/screenshots/${getContentId('L, redrawn')}/main-light.webp`,
  )
  assert.notEqual(after, before)
})

test('an external quality file that names another plugin is neither shown nor published', async () => {
  await withOutput(async (outDir) => {
    const routes = createRelease()
    routes[`https://raw.githubusercontent.com/${REPO}/v2.0.0/quality.json`] = {
      text: JSON.stringify({
        pluginId: 'org.someone.other',
        targets: [{ kind: 'go', mutationScore: 90, coverage: 90 }],
      }),
    }
    const entry = await collectExternal(SOURCE, {
      github: createGitHub({ fetcher: createFetcher(routes, []) }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      qualityOutDir: join(outDir, 'quality'),
      verifiers: VERIFIERS,
    })

    assert.equal(entry.quality, null)
    assert.equal(existsSync(join(outDir, 'quality')), false)
  })
})

test('an external plugin whose manifest says isPublic false is left out of the registry', async () => {
  await withOutput(async (outDir) => {
    const routes = createRelease()
    const manifestUrl = `https://raw.githubusercontent.com/${REPO}/v2.0.0/manifest.json`
    routes[manifestUrl] = {
      text: JSON.stringify({ ...JSON.parse(routes[manifestUrl].text), isPublic: false }),
    }

    const entry = await collectExternal(SOURCE, {
      github: createGitHub({ fetcher: createFetcher(routes, []) }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      qualityOutDir: join(outDir, 'quality'),
      verifiers: VERIFIERS,
    })

    assert.equal(entry, null)
  })
})

test('an internal plugin whose manifest says isPublic false is left out, and its id and folder still collide', async () => {
  const root = createRepository()
  try {
    writeFileSync(
      join(root, 'plugins', 'notes', 'manifest.json'),
      JSON.stringify(manifest('0.0.0', { isPublic: false })),
    )

    assert.deepEqual((await collectOffline(root)).plugins, [])

    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ external: [{ id: 'org.example.notes', repo: 'someone/notes-plus', author: 'S' }] }),
    )
    await assert.rejects(collectOffline(root), /id of an internal plugin/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('an external plugin whose release has not changed is copied and scanned again', async () => {
  await withOutput(async (outDir) => {
    const routes = createRelease()
    const context = {
      github: createGitHub({ fetcher: createFetcher(routes, []) }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      verifiers: VERIFIERS,
    }
    const previous = await collectExternal(SOURCE, context)
    const requests = []
    const scans = []
    const disclosed = {
      id: 'GHSA-1111-2222-3333',
      url: 'https://osv.dev/vulnerability/GHSA-1111-2222-3333',
      summary: 'Prototype pollution',
      ecosystem: 'npm',
      name: 'aria-hidden',
      version: '1.2.4',
    }
    const entry = await collectExternal(SOURCE, {
      ...context,
      github: createGitHub({ fetcher: createFetcher(routes, requests) }),
      previousById: new Map([[SOURCE.id, previous]]),
      verifiers: {
        ...VERIFIERS,
        scanRelease: async (release) => {
          scans.push([release.repo, release.tag])
          return { vulnerabilities: [disclosed], reason: '' }
        },
      },
    })

    assert.deepEqual(requests, [`https://api.github.com/repos/${REPO}/releases/latest`])
    assert.deepEqual(scans, [[REPO, 'v2.0.0']])
    assert.deepEqual(entry.vulnerabilities, [disclosed])
    assert.deepEqual(
      entry.checks.find((one) => one.id === 'vulnerabilities'),
      createCheck('vulnerabilities', 'fail', '1 known: GHSA-1111-2222-3333.'),
    )
    const unchanged = (one) => ({
      ...one,
      vulnerabilities: undefined,
      checks: one.checks.filter((check) => check.id !== 'vulnerabilities'),
    })
    assert.deepEqual(unchanged(entry), unchanged(previous))
  })
})

test('an unchanged external release reads its screenshots again when one is not published', async () => {
  await withOutput(async (outDir) => {
    const routes = createRelease()
    const context = {
      github: createGitHub({ fetcher: createFetcher(routes, []) }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir: join(outDir, 'first'),
      verifiers: VERIFIERS,
    }
    const previous = await collectExternal(SOURCE, context)
    const [shot] = previous.screenshots
    const looked = []
    const requests = []
    const entry = await collectExternal(SOURCE, {
      ...context,
      github: createGitHub({ fetcher: createFetcher(routes, requests) }),
      previousById: new Map([[SOURCE.id, previous]]),
      outDir: join(outDir, 'second'),
      isPublished: async (path) => {
        looked.push(path)
        return path !== shot.dark
      },
    })

    assert.deepEqual(looked, [shot.light, shot.dark])
    assert.deepEqual(entry.screenshots, previous.screenshots)
    assert.ok(requests.includes('https://raw.example/main-light.webp'))
    assert.ok(requests.includes('https://raw.example/main-dark.webp'))
    assert.equal(
      readFileSync(join(outDir, 'second', shot.dark.slice('plugins/registry/'.length)), 'utf8'),
      'D',
    )
  })
})

test('an unchanged external release whose screenshots are published reads none of them', async () => {
  await withOutput(async (outDir) => {
    const routes = createRelease()
    const context = {
      github: createGitHub({ fetcher: createFetcher(routes, []) }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir: join(outDir, 'first'),
      verifiers: VERIFIERS,
    }
    const previous = await collectExternal(SOURCE, context)
    const requests = []
    const entry = await collectExternal(SOURCE, {
      ...context,
      github: createGitHub({ fetcher: createFetcher(routes, requests) }),
      previousById: new Map([[SOURCE.id, previous]]),
      outDir: join(outDir, 'second'),
      isPublished: async () => true,
    })

    assert.deepEqual(entry.screenshots, previous.screenshots)
    assert.deepEqual(requests, [`https://api.github.com/repos/${REPO}/releases/latest`])
    assert.equal(existsSync(join(outDir, 'second')), false)
  })
})

test('the GitHub accounts of the commits of a path are read page by page', async () => {
  const commitsUrl = (page) =>
    `https://api.github.com/repos/jiva-studio/numen/commits?path=plugins%2Fnotes&per_page=100&page=${page}`
  const fullPage = Array.from({ length: 100 }, (_, index) => ({
    sha: `a${index}`,
    author: index === 0 ? null : { login: 'ann', avatar_url: 'https://avatars.githubusercontent.com/u/1?v=4' },
  }))
  const requests = []
  const fetcher = createFetcher(
    {
      [commitsUrl(1)]: { json: fullPage },
      [commitsUrl(2)]: { json: [{ sha: 'b0', author: { login: 'bea', avatar_url: null } }] },
    },
    requests,
  )

  const accounts = await listCommitAccounts(createGitHub({ fetcher }), 'jiva-studio/numen', 'plugins/notes')

  assert.equal(accounts.size, 100)
  assert.equal(accounts.has('a0'), false)
  assert.deepEqual(accounts.get('b0'), { login: 'bea', avatarUrl: null })
  assert.deepEqual(requests, [commitsUrl(1), commitsUrl(2)])
})

test('an external plugin gets the audit of the version its release lists and its revocation', async () => {
  const root = mkdtempSync(join(tmpdir(), 'plugin-registry-external-audit-'))
  const record = (version, commit, status) => ({
    version,
    commit,
    auditedAt: '2026-12-06T00:00:00Z',
    status,
    mode: 'full',
    promptVersion: 'v1',
    model: null,
    summary: `${status} at ${version}`,
    findings: [],
  })
  const collect = (records, revoked = []) => {
    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ external: [SOURCE], revoked }),
    )
    return collectRegistry({
      root,
      outDir: join(root, 'out'),
      previous: null,
      quality: null,
      sources: join(root, 'tools', 'plugin-registry', 'registry.json'),
      audits: writeAudits(join(root, 'audits'), { [SOURCE.id]: records }),
      isOffline: false,
      fetcher: createFetcher(createRelease(), []),
      verifiers: VERIFIERS,
      generatedAt: '2026-12-06T00:00:00.000Z',
    })
  }
  const findPlugin = (registry) => registry.plugins.find((one) => one.id === SOURCE.id)
  try {
    mkdirSync(join(root, 'plugins'), { recursive: true })
    mkdirSync(join(root, 'tools', 'plugin-registry'), { recursive: true })

    const other = findPlugin(await collect([record('2.1.0', 'b', 'pass')]))
    assert.equal(other.audit, null)
    assert.deepEqual(
      other.checks.find((one) => one.id === 'audit'),
      {
        id: 'audit',
        status: 'skipped',
        detail: 'Not audited yet.',
      },
    )

    const audited = findPlugin(
      await collect([record('2.1.0', 'b', 'pass'), record('2.0.0', 'a', 'fail')]),
    )
    assert.equal(audited.audit.version, '2.0.0')
    assert.equal(audited.audit.commit, 'a')
    assert.deepEqual(
      audited.checks.find((one) => one.id === 'audit'),
      {
        id: 'audit',
        status: 'fail',
        detail: 'fail at 2.0.0',
      },
    )

    const revoked = findPlugin(
      await collect(
        [record('2.0.0', 'a', 'pass')],
        [{ id: SOURCE.id, version: '2.0.0', reason: 'Malicious release' }],
      ),
    )
    assert.equal(revoked.isRevoked, true)
    assert.equal(revoked.checks.find((one) => one.id === 'audit').status, 'fail')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('the quality of an internal plugin is not read from the aggregated quality files', async () => {
  await withRepository(async (root) => {
    const quality = join(root, 'quality')
    mkdirSync(quality)
    writeFileSync(
      join(quality, 'mutation.json'),
      JSON.stringify({
        targets: [
          { target: 'plugins-notes', mutationScore: 81.5, measuredAt: '2026-11-25T00:00:00Z' },
        ],
      }),
    )
    const [plugin] = (await collectOffline(root, { quality })).plugins

    assert.equal(plugin.quality, null)
  })
})

const TODOS = { repo: 'jiva-studio/numen', ref: 'main', folder: 'plugins/todos' }

test('a relative link of a README opens the file in the repository of the plugin', () => {
  assert.equal(
    resolveReadmeLinks('For contributors: see [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).', TODOS),
    'For contributors: see [docs/DEVELOPMENT.md](https://github.com/jiva-studio/numen/blob/main/plugins/todos/docs/DEVELOPMENT.md).',
  )
})

test('a link above the folder of the plugin, from the root and to a heading of a file resolve in the repository', () => {
  const readme = '[guide](../../docs/templates.md) [root](/LICENSE) [part](docs/A.md#setup) [spaced](<docs/a b.md>)'
  assert.equal(
    resolveReadmeLinks(readme, TODOS),
    '[guide](https://github.com/jiva-studio/numen/blob/main/docs/templates.md) [root](https://github.com/jiva-studio/numen/blob/main/LICENSE) [part](https://github.com/jiva-studio/numen/blob/main/plugins/todos/docs/A.md#setup) [spaced](<https://github.com/jiva-studio/numen/blob/main/plugins/todos/docs/a b.md>)',
  )
})

test('an image of a README, in Markdown or in HTML, loads from the raw file of the repository', () => {
  const readme = '![tree](shots/tree.webp)\n\n<p><img alt="tree" src="shots/tree.webp"> <a href="docs/A.md">A</a></p>\n\n[ref]: docs/B.md'
  assert.equal(
    resolveReadmeLinks(readme, { repo: 'someone/plugin', ref: 'v1.2.0', folder: '' }),
    '![tree](https://github.com/someone/plugin/raw/v1.2.0/shots/tree.webp)\n\n<p><img alt="tree" src="https://github.com/someone/plugin/raw/v1.2.0/shots/tree.webp"> <a href="https://github.com/someone/plugin/blob/v1.2.0/docs/A.md">A</a></p>\n\n[ref]: https://github.com/someone/plugin/blob/v1.2.0/docs/B.md',
  )
})

test('an absolute link, an anchor, code and a link above the repository stay as written', () => {
  const readme = '[site](https://numen.md) [mail](mailto:a@b.c) [top](#use) [up](../../../x.md) `[c](c.md)`\n\n```md\n[d](d.md)\n```'
  assert.equal(resolveReadmeLinks(readme, TODOS), readme)
  assert.equal(resolveReadmeLinks(null, TODOS), null)
})

test('an image of a reference definition loads the raw file while a link of the same definition opens it', () => {
  const readme = '![preview][shot] ![shot][] ![Shot] [see the preview][shot]\n\n[shot]: screenshots/preview.png "Preview"'
  assert.equal(
    resolveReadmeLinks(readme, TODOS),
    '![preview](https://github.com/jiva-studio/numen/raw/main/plugins/todos/screenshots/preview.png "Preview") ![shot](https://github.com/jiva-studio/numen/raw/main/plugins/todos/screenshots/preview.png "Preview") ![Shot](https://github.com/jiva-studio/numen/raw/main/plugins/todos/screenshots/preview.png "Preview") [see the preview][shot]\n\n[shot]: https://github.com/jiva-studio/numen/blob/main/plugins/todos/screenshots/preview.png "Preview"',
  )
})

test('an image of an absolute or missing reference definition stays as written', () => {
  const readme = '![logo][logo] ![lost][nowhere]\n\n[logo]: https://numen.md/logo.png'
  assert.equal(resolveReadmeLinks(readme, TODOS), readme)
})

test('an unchanged external release keeps its known vulnerabilities when the source cannot be read again', async () => {
  await withOutput(async (outDir) => {
    const disclosed = {
      id: 'GHSA-1111-2222-3333',
      url: 'https://osv.dev/vulnerability/GHSA-1111-2222-3333',
      summary: 'Prototype pollution',
      ecosystem: 'npm',
      name: 'aria-hidden',
      version: '1.2.4',
    }
    const collect = (previousById, scanRelease) =>
      collectExternal(SOURCE, {
        github: createGitHub({ fetcher: createFetcher(createRelease(), []) }),
        previousById,
        knownSizes: new Map(),
        getSize: async () => null,
        outDir,
        verifiers: { ...VERIFIERS, scanRelease },
      })
    const previous = { ...(await collect(new Map(), async () => null)), vulnerabilities: [disclosed] }

    const entry = await collect(new Map([[SOURCE.id, previous]]), async () => null)

    assert.deepEqual(entry.vulnerabilities, [disclosed])
    assert.equal(entry.checks.find((one) => one.id === 'vulnerabilities').status, 'skipped')
  })
})

test('an internal plugin is listed at the version the latest Numen release ships, with its provenance and audit', async () => {
  await withRepository(async (root) => {
    const releaseCommit = execTool('git', ['rev-parse', 'HEAD~1'], {
      cwd: root,
      encoding: 'utf8',
    }).trim()
    const signer = 'https://github.com/jiva-studio/numen/.github/workflows/release.yml@refs/heads/main'
    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ external: [], attestation: { trustedSigners: [signer] } }),
    )
    const installer = 'https://dl.numen.md/releases/v2026.11.0/numen-linux-amd64.tar.gz'
    const routes = {
      [`https://api.github.com/repos/${INTERNAL_REPO}/releases/latest`]: {
        json: { tag_name: 'v2026.11.0' },
      },
      [`https://api.github.com/repos/${INTERNAL_REPO}/git/ref/tags/v2026.11.0`]: {
        json: { object: { type: 'commit', sha: releaseCommit } },
      },
      [RELEASE_FEED]: { json: { version: '2026.11.0', files: [{ url: installer }] } },
      [installer]: { body: Buffer.from('installer') },
    }
    const provenance = {
      commit: releaseCommit,
      commitUrl: `https://github.com/${INTERNAL_REPO}/tree/${releaseCommit}`,
      runUrl: null,
      signerUri: signer,
    }
    const registry = await collectRegistry({
      root,
      outDir: join(root, 'out'),
      previous: null,
      quality: null,
      sources: join(root, 'tools', 'plugin-registry', 'registry.json'),
      audits: writeAudits(join(root, 'audits'), {
        'org.example.notes': [
          {
            version: '2026.11.3',
            commit: releaseCommit,
            auditedAt: '2026-11-04T00:00:00Z',
            status: 'pass',
            mode: 'full',
            promptVersion: 'v1',
            summary: 'pass at 2026.11.3',
            findings: [],
          },
        ],
      }),
      isOffline: false,
      fetcher: createFetcher(routes, []),
      verifiers: {
        ...VERIFIERS,
        verifyAttestation: async () => ({
          check: createCheck('attestation', 'pass', 'verified'),
          provenance,
        }),
      },
      readers: createSourceReaders({ root, isOffline: true }),
      generatedAt: '2026-11-26T00:00:00.000Z',
    })
    const [plugin] = registry.plugins
    assert.equal(plugin.version, '2026.11.3')
    assert.deepEqual(
      plugin.changelog.map((one) => one.version),
      ['2026.11.3', '2026.11.1'],
    )
    assert.deepEqual(plugin.provenance, provenance)
    assert.equal(plugin.audit.version, '2026.11.3')
    assert.equal(plugin.checks.find((one) => one.id === 'attestation').status, 'pass')
  })
})

test('an internal plugin of a release whose feed cannot be read shows the failed verification', async () => {
  await withRepository(async (root) => {
    const releaseCommit = execTool('git', ['rev-parse', 'HEAD~1'], {
      cwd: root,
      encoding: 'utf8',
    }).trim()
    const signer = 'https://github.com/jiva-studio/numen/.github/workflows/release.yml@refs/heads/main'
    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ external: [], attestation: { trustedSigners: [signer] } }),
    )
    const routes = {
      [`https://api.github.com/repos/${INTERNAL_REPO}/releases/latest`]: {
        json: { tag_name: 'v2026.11.0' },
      },
      [`https://api.github.com/repos/${INTERNAL_REPO}/git/ref/tags/v2026.11.0`]: {
        json: { object: { type: 'commit', sha: releaseCommit } },
      },
    }
    const registry = await collectRegistry({
      root,
      outDir: join(root, 'out'),
      previous: null,
      quality: null,
      sources: join(root, 'tools', 'plugin-registry', 'registry.json'),
      isOffline: false,
      fetcher: createFetcher(routes, []),
      verifiers: VERIFIERS,
      readers: createSourceReaders({ root, isOffline: true }),
      generatedAt: '2026-11-26T00:00:00.000Z',
    })
    const [plugin] = registry.plugins
    assert.equal(plugin.version, '2026.11.3')
    assert.equal(plugin.provenance, null)
    assert.deepEqual(plugin.checks.find((one) => one.id === 'attestation'), {
      id: 'attestation',
      status: 'fail',
      detail: `The release feed could not be read: ${RELEASE_FEED} was answered with 404`,
    })
  })
})

test('an internal plugin no release ships yet is listed at its version on main, without provenance', async () => {
  await withRepository(async (root) => {
    const git = (args) =>
      execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', ...args], {
        cwd: root,
        encoding: 'utf8',
      }).trim()
    const releaseCommit = git(['rev-parse', 'HEAD'])
    mkdirSync(join(root, 'plugins', 'todos'), { recursive: true })
    writeFileSync(
      join(root, 'plugins', 'todos', 'manifest.json'),
      JSON.stringify(manifest('0.0.0', { id: 'org.example.todos', name: 'Example Todos' })),
    )
    git(['add', 'plugins/todos'])
    git(['commit', '--quiet', '-m', 'feat(todos): add todos'])
    const signer = 'https://github.com/jiva-studio/numen/.github/workflows/release.yml@refs/heads/main'
    writeFileSync(
      join(root, 'tools', 'plugin-registry', 'registry.json'),
      JSON.stringify({ external: [], attestation: { trustedSigners: [signer] } }),
    )
    const installer = 'https://dl.numen.md/releases/v2026.11.0/numen-linux-amd64.tar.gz'
    const routes = {
      [`https://api.github.com/repos/${INTERNAL_REPO}/releases/latest`]: {
        json: { tag_name: 'v2026.11.0' },
      },
      [`https://api.github.com/repos/${INTERNAL_REPO}/git/ref/tags/v2026.11.0`]: {
        json: { object: { type: 'commit', sha: releaseCommit } },
      },
      [RELEASE_FEED]: { json: { version: '2026.11.0', files: [{ url: installer }] } },
      [installer]: { body: Buffer.from('installer') },
    }
    const registry = await collectRegistry({
      root,
      outDir: join(root, 'out'),
      previous: null,
      quality: null,
      sources: join(root, 'tools', 'plugin-registry', 'registry.json'),
      isOffline: false,
      fetcher: createFetcher(routes, []),
      verifiers: {
        ...VERIFIERS,
        verifyAttestation: async () => ({
          check: createCheck('attestation', 'pass', 'verified'),
          provenance: { commit: releaseCommit, commitUrl: 'u', runUrl: null, signerUri: signer },
        }),
      },
      readers: createSourceReaders({ root, isOffline: true }),
      generatedAt: '2026-11-26T00:00:00.000Z',
    })
    const todos = registry.plugins.find((one) => one.id === 'org.example.todos')
    assert.match(todos.version, /^\d{4}\.\d+\.1$/)
    assert.equal(todos.provenance, null)
    assert.equal(todos.checks.find((one) => one.id === 'attestation'), undefined)
    const notes = registry.plugins.find((one) => one.id === 'org.example.notes')
    assert.equal(notes.provenance.commit, releaseCommit)
  })
})
