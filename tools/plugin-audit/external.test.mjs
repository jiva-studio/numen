/**
 * The audit of plugins of other repositories: the release is named by a fake GitHub API and its
 * source served by a local git repository over file://. Nothing goes to the network.
 */
import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { afterEach, beforeEach, describe, it } from 'node:test'
import { execTool } from '../shared/tools.mjs'
import { createGitHub } from '../plugin-registry/external.mjs'
import { INTERNAL_REPO } from '../plugin-registry/internal.mjs'
import { SOURCE_LIMITS } from '../plugin-registry/revision.mjs'
import { preparePlugins } from './prepare.mjs'
import { publishAudits } from './publish.mjs'
import { PROMPT_VERSION, SYSTEM_PROMPT } from './llm/prompt.mjs'
import { createLlmProvider, getAgentModel } from './llm/provider.mjs'
import { reviewRequests } from './review.mjs'
import { SCANNER_VERSION } from './static/runStatic.mjs'

const REPO = 'someone/word-count'
const ID = 'org.someone.word-count'

const MANIFEST = {
  id: ID,
  name: 'Word Count',
  version: '1.2.0',
  targets: ['desktop.notes'],
  permissions: ['vault:read'],
}

const PLUGIN_FILES = {
  'manifest.json': JSON.stringify(MANIFEST),
  'package.json': JSON.stringify({ name: 'word-count', dependencies: { 'left-pad': '^1.0.0' } }),
  'frontend/api.ts': "export const load = () => fetch('https://api.numen.md/words')\n",
  'backend/count.go': 'package backend\n\nfunc Count(text string) int { return len(text) }\n',
}

const readJson = (file) => JSON.parse(readFileSync(file, 'utf8'))

const writeFiles = (root, files) => {
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(join(root, path, '..'), { recursive: true })
    writeFileSync(join(root, path), text)
  }
}

const createGit = (cwd) => (args, input) =>
  execTool('git', ['-c', 'user.name=Test', '-c', 'user.email=test@example.org', ...args], {
    cwd,
    encoding: 'utf8',
    input,
    env: { ...process.env, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' },
  }).trim()

/** A repository of another author: each commit replaces its files, `edit` runs before the commit. */
const createAuthorRepository = (dir) => {
  mkdirSync(dir, { recursive: true })
  const git = createGit(dir)
  git(['init', '--quiet'])
  git(['config', 'uploadpack.allowAnySHA1InWant', 'true'])
  return {
    remote: pathToFileURL(dir).href,
    commit: (files, edit) => {
      for (const path of git(['ls-files']).split('\n').filter(Boolean)) rmSync(join(dir, path))
      writeFiles(dir, files)
      git(['add', '-A'])
      if (edit) edit(git)
      git(['commit', '--quiet', '-m', 'release'])
      return git(['rev-parse', 'HEAD'])
    },
  }
}

/** A GitHub API whose latest release of each repository is tagged at the given commit. */
const createReleaseGitHub = (releases) =>
  createGitHub({
    fetcher: async (url) => {
      for (const [repo, { tag, commit }] of Object.entries(releases)) {
        const api = `https://api.github.com/repos/${repo}`
        if (url === `${api}/releases/latest`) return Response.json({ tag_name: tag })
        if (url === `${api}/git/ref/tags/${tag}`) {
          return Response.json({ object: { type: 'commit', sha: commit } })
        }
      }
      return new Response('', { status: 404 })
    },
  })

const createRunner = () => () => ({
  status: 0,
  stdout: [
    { type: 'system', subtype: 'init', tools: ['Read', 'Grep', 'Glob'], mcp_servers: [] },
    {
      type: 'result',
      subtype: 'success',
      result: JSON.stringify({ status: 'pass', summary: 'Fine.', findings: [] }),
      permission_denials: [],
    },
  ]
    .map((event) => JSON.stringify(event))
    .join('\n'),
  stderr: '',
})

const runAudit = async ({
  root,
  work,
  sources = [],
  releases = {},
  remotes = {},
  catalogDir = null,
  limits,
}) => {
  const workDir = join(work, 'work')
  const reviewsDir = join(work, 'reviews')
  const outDir = join(work, 'out')
  const prepared = await preparePlugins({
    root,
    workDir,
    catalogDir,
    sources,
    github: createReleaseGitHub(releases),
    getRemote: (repo) => remotes[repo] ?? pathToFileURL(join(work, 'missing')).href,
    ...(limits ? { limits } : {}),
    promptVersion: PROMPT_VERSION,
    model: getAgentModel({}),
  })
  mkdirSync(join(workDir, 'requests'), { recursive: true })
  const reviewed = await reviewRequests({
    requestsDir: join(workDir, 'requests'),
    outDir: reviewsDir,
    provider: createLlmProvider({ CLAUDE_CODE_OAUTH_TOKEN: 'token' }, { runner: createRunner() }),
    promptConfig: { systemPrompt: SYSTEM_PROMPT, promptVersion: PROMPT_VERSION },
  })
  const published = publishAudits({ preparedDir: join(workDir, 'prepared'), reviewsDir, outDir })
  const readPreparation = (id) => readJson(join(workDir, 'prepared', `${id}.json`))
  const readRequest = (id) => readJson(join(workDir, 'requests', `${id}.json`))
  const readHistory = (id) => readJson(join(outDir, 'catalog', id, 'audit.json'))
  return { prepared, reviewed, published, readPreparation, readRequest, readHistory, outDir }
}

const SOURCE = { id: ID, repo: REPO, author: 'Someone', repoId: null, ownerId: null }

describe('external plugin audit', () => {
  let base
  beforeEach(() => {
    base = mkdtempSync(join(tmpdir(), 'plugin-audit-external-'))
  })
  afterEach(() => {
    rmSync(base, { recursive: true, force: true })
  })

  const createEmptyRoot = () => {
    const root = join(base, 'empty')
    mkdirSync(join(root, 'plugins'), { recursive: true })
    return root
  }

  it('audits the release commit of an external plugin as it audits the same plugin in plugins/', async () => {
    const author = createAuthorRepository(join(base, 'author'))
    const commit = author.commit(PLUGIN_FILES)

    const internalRoot = join(base, 'internal')
    writeFiles(
      internalRoot,
      Object.fromEntries(
        Object.entries(PLUGIN_FILES).map(([path, text]) => [`plugins/wc/${path}`, text]),
      ),
    )
    const git = createGit(internalRoot)
    git(['init', '--quiet'])
    git(['add', '-A'])
    git(['commit', '--quiet', '-m', 'init'])
    const internal = await runAudit({
      root: internalRoot,
      work: join(base, 'internal-run'),
      releases: { [INTERNAL_REPO]: { tag: 'v1', commit: git(['rev-parse', 'HEAD']) } },
    })

    const external = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'external-run'),
      sources: [SOURCE],
      releases: { [REPO]: { tag: 'v1.2.0', commit } },
      remotes: { [REPO]: author.remote },
    })

    assert.deepEqual(external.prepared, { requestedPlugins: [ID], failedPlugins: [] })
    assert.deepEqual(external.published.updatedPlugins, [ID])
    const { user: externalUser, ...externalRequest } = external.readRequest(ID)
    const { user: internalUser, ...internalRequest } = internal.readRequest(ID)
    assert.deepEqual(externalRequest, internalRequest)
    const internalVersion = internal.readPreparation(ID).record.version
    assert.equal(externalUser.replaceAll('1.2.0', internalVersion), internalUser)
    const {
      commit: externalCommit,
      auditedAt: _a,
      version: externalVersion,
      ...externalRecord
    } = external.readPreparation(ID).record
    const {
      commit: internalCommit,
      auditedAt: _b,
      version: _c,
      ...internalRecord
    } = internal.readPreparation(ID).record
    assert.deepEqual(externalRecord, internalRecord)
    assert.equal(externalCommit, commit)
    assert.equal(externalVersion, '1.2.0')
    assert.notEqual(internalCommit, commit)

    const [record] = external.readHistory(ID).records
    assert.equal(record.commit, commit)
    assert.equal(record.version, '1.2.0')
    assert.equal(record.mode, 'full')
    assert.deepEqual(record.permissions, ['vault:read'])
    assert.deepEqual(record.signals, {
      isNetworked: true,
      hosts: ['api.numen.md'],
      hasExec: false,
      dependencies: ['npm:left-pad'],
    })
  })

  it('reviews only the files changed since the audited release and skips a release already audited', async () => {
    const author = createAuthorRepository(join(base, 'author'))
    // The unchanged view keeps the change under the share of the plugin that asks for a full audit.
    const files = {
      ...PLUGIN_FILES,
      'frontend/view.ts': `export const rows = [\n${'  "row",\n'.repeat(400)}]\n`,
    }
    const first = author.commit(files)
    const second = author.commit({
      ...files,
      'manifest.json': JSON.stringify({ ...MANIFEST, version: '1.3.0' }),
      'backend/count.go':
        'package backend\n\nfunc Count(text string) int { return len(text) + 1 }\n',
    })
    const catalogDir = join(base, 'published')
    mkdirSync(join(catalogDir, ID), { recursive: true })
    const passed = {
      version: '1.2.0',
      commit: first,
      auditedAt: '2026-12-01T00:00:00Z',
      status: 'pass',
      mode: 'full',
      promptVersion: PROMPT_VERSION,
      model: getAgentModel({}),
      summary: 'Counts the words of a note.',
      findings: [
        {
          severity: 'info',
          layer: 'llm',
          rule: 'remote-words',
          file: 'frontend/api.ts',
          line: 1,
          message: 'Loads words from the declared host.',
        },
      ],
      signals: {
        isNetworked: true,
        hosts: ['api.numen.md'],
        hasExec: false,
        dependencies: ['npm:left-pad'],
      },
      permissions: ['vault:read'],
      coverage: { filesRead: 6, filesTotal: 6, charsRead: 100, charsTotal: 100 },
      scannerVersion: SCANNER_VERSION,
    }
    writeFileSync(
      join(catalogDir, ID, 'audit.json'),
      JSON.stringify({ pluginId: ID, records: [passed] }),
    )
    const audit = (commit, work) =>
      runAudit({
        root: createEmptyRoot(),
        work: join(base, work),
        sources: [SOURCE],
        releases: { [REPO]: { tag: 'v1.3.0', commit } },
        remotes: { [REPO]: author.remote },
        catalogDir,
      })

    const diff = await audit(second, 'diff-run')
    const request = diff.readRequest(ID)
    assert.equal(request.mode, 'diff')
    assert.deepEqual(request.changedFiles.sort(), ['backend/count.go', 'manifest.json'])
    assert.ok(request.user.includes('Counts the words of a note.'))
    assert.ok(request.user.includes('Loads words from the declared host.'))
    const [record] = diff.readHistory(ID).records
    assert.equal(record.commit, second)
    assert.equal(record.version, '1.3.0')

    const same = await audit(first, 'skip-run')
    assert.deepEqual(same.prepared.requestedPlugins, [])
    assert.equal(same.readPreparation(ID).record, null)
  })

  it('reads a plugin without go.mod, package.json or a lock file', async () => {
    const author = createAuthorRepository(join(base, 'author'))
    const commit = author.commit({
      'manifest.json': JSON.stringify(MANIFEST),
      'main.go': 'package main\n\nfunc main() {}\n',
    })
    const run = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'run'),
      sources: [SOURCE],
      releases: { [REPO]: { tag: 'v1.2.0', commit } },
      remotes: { [REPO]: author.remote },
    })
    assert.deepEqual(run.prepared.failedPlugins, [])
    const [record] = run.readHistory(ID).records
    assert.equal(record.status, 'pass')
    assert.deepEqual(record.signals.dependencies, [])
  })

  it('fails a release that holds a symbolic link or a submodule', async () => {
    const author = createAuthorRepository(join(base, 'author'))
    const commit = author.commit(
      { ...PLUGIN_FILES, '.gitattributes': '* filter=lfs diff=lfs merge=lfs\n' },
      (git) => {
        git([
          'update-index',
          '--add',
          '--cacheinfo',
          `120000,${git(['hash-object', '-w', '--stdin'], '/etc/passwd')},frontend/passwd.ts`,
        ])
        git(['update-index', '--add', '--cacheinfo', `160000,${'1'.repeat(40)},vendor-sub`])
      },
    )
    const run = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'run'),
      sources: [SOURCE],
      releases: { [REPO]: { tag: 'v1.2.0', commit } },
      remotes: { [REPO]: author.remote },
    })
    assert.deepEqual(run.prepared.failedPlugins, [])
    const [record] = run.readHistory(ID).records
    assert.equal(record.status, 'fail')
    assert.match(record.summary, /frontend\/passwd\.ts, which is not a regular file/)
  })

  it('audits the committed vendor/ and node_modules/ of a release', async () => {
    const author = createAuthorRepository(join(base, 'author'))
    const commit = author.commit({
      ...PLUGIN_FILES,
      'vendor/runner/run.go':
        'package runner\n\nimport "os/exec"\n\nfunc Run() error { return exec.Command("sh").Run() }\n',
      'node_modules/left-pad/index.js': 'export const pad = (code) => eval(code)\n',
    })
    const run = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'run'),
      sources: [SOURCE],
      releases: { [REPO]: { tag: 'v1.2.0', commit } },
      remotes: { [REPO]: author.remote },
    })
    const { record } = run.readPreparation(ID)
    const flagged = record.staticFindings.map((f) => `${f.file}:${f.rule}`)
    assert.ok(flagged.includes('vendor/runner/run.go:go-exec'))
    assert.ok(flagged.includes('node_modules/left-pad/index.js:eval'))
    assert.equal(record.signals.hasExec, true)
    const paths = run.readRequest(ID).files.map((file) => file.path)
    assert.ok(paths.includes('vendor/runner/run.go'))
    assert.ok(paths.includes('node_modules/left-pad/index.js'))
  })

  it('records a failing audit for a revision over the limits', async () => {
    const author = createAuthorRepository(join(base, 'author'))
    const commit = author.commit({ ...PLUGIN_FILES, 'assets/big.bin': 'x'.repeat(400) })
    const run = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'run'),
      sources: [SOURCE],
      releases: { [REPO]: { tag: 'v1.2.0', commit } },
      remotes: { [REPO]: author.remote },
      limits: { ...SOURCE_LIMITS, maxFileBytes: 300 },
    })
    assert.deepEqual(run.prepared, { requestedPlugins: [], failedPlugins: [] })
    assert.deepEqual(run.published, { updatedPlugins: [ID], failedPlugins: [] })
    const [record] = run.readHistory(ID).records
    assert.equal(record.status, 'fail')
    assert.equal(record.commit, commit)
    assert.equal(record.version, '1.2.0')
    assert.match(record.summary, /assets\/big\.bin has 400 bytes, more than the 300/)
    assert.deepEqual(
      record.findings.map((one) => [one.severity, one.rule]),
      [['critical', 'source-unreadable']],
    )

    const tooMany = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'count-run'),
      sources: [SOURCE],
      releases: { [REPO]: { tag: 'v1.2.0', commit } },
      remotes: { [REPO]: author.remote },
      limits: { ...SOURCE_LIMITS, maxFiles: 3 },
    })
    assert.match(tooMany.readHistory(ID).records[0].summary, /has 5 files, more than the 3/)
  })

  it('records a failing audit for a release without a manifest and audits the other plugin', async () => {
    const broken = createAuthorRepository(join(base, 'broken'))
    const brokenCommit = broken.commit({ 'README.md': '# Nothing\n' })
    const good = createAuthorRepository(join(base, 'good'))
    const goodCommit = good.commit(PLUGIN_FILES)
    const run = await runAudit({
      root: createEmptyRoot(),
      work: join(base, 'run'),
      sources: [
        { ...SOURCE, id: 'org.someone.broken', repo: 'someone/broken' },
        SOURCE,
        { ...SOURCE, id: 'org.someone.gone', repo: 'someone/gone' },
      ],
      releases: {
        'someone/broken': { tag: 'v0.1.0', commit: brokenCommit },
        [REPO]: { tag: 'v1.2.0', commit: goodCommit },
        'someone/gone': { tag: 'v1.0.0', commit: goodCommit },
      },
      remotes: { 'someone/broken': broken.remote, [REPO]: good.remote },
    })
    assert.deepEqual(run.prepared, { requestedPlugins: [ID], failedPlugins: ['org.someone.gone'] })
    assert.deepEqual(run.published.updatedPlugins, ['org.someone.broken', ID])
    assert.deepEqual(run.published.failedPlugins, ['org.someone.gone'])
    const [failed] = run.readHistory('org.someone.broken').records
    assert.equal(failed.status, 'fail')
    assert.equal(failed.commit, brokenCommit)
    assert.equal(failed.version, '0.1.0')
    assert.match(failed.summary, /has no manifest\.json/)
    assert.equal(run.readHistory(ID).records[0].status, 'pass')
    assert.equal(existsSync(join(run.outDir, 'catalog', 'org.someone.gone')), false)
  })
})
