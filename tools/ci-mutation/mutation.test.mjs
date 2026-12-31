/**
 * How a run is split, how its mutants are named, and what is done with the
 * target's issue.
 */
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { calculateMutationScore } from './badge.mjs'
import {
  getGoCommonPrefix,
  keepFiles,
  mapGoRunPaths,
  mergeGoCaches,
  mergeStrykerReports,
  readGoCosts,
  toGoModuleCache,
  toGoRunCache,
  writeMergedCache,
} from './cache.mjs'
import {
  GH_MAX_BUFFER,
  MIN_EFFICACY,
  gh,
  groupByLine,
  isTargetIssue,
  planIssue,
  readCount,
  readFollows,
  readKeys,
  renderBody,
  renderComment,
} from './issue.mjs'
import {
  collectGoPackages,
  createGoArgs,
  createStrykerCommand,
  findTarget,
  formatSurvivors,
  getRunName,
  pickGoFiles,
  prepareCache,
  renderVitestConfig,
  selectShardItems,
} from './mutate.mjs'
import { listShards } from './shards.mjs'
import { getOriginalText, readMutants, summarize } from './report.mjs'
import { renderSummary } from './summary.mjs'
import {
  assignShards,
  findTestdata,
  getShardCount,
  getShardOwners,
  getTarget,
  getTargets,
  isGeneratedGoSource,
  isMutatedGo,
  isMutatedGoFile,
  isMutatedSource,
  keepOnly,
  listImportedFiles,
  nameTargets,
  parsePackages,
  pickShard,
  root,
  weighByCost,
} from './targets.mjs'

const go = { name: 'libs-core-kernel', kind: 'go', at: 'libs/core/kernel', shards: 1, testdata: [] }
const ts = { name: 'libs-ui', kind: 'ts', at: 'libs/ui/components', shards: 1, testdata: [] }

const at = (line, column, endColumn) => ({
  start: { line, column },
  end: { line, column: endColumn },
})

const report = (source, mutants, key = 'libs/ui/components/src/lib/span.ts') => ({
  files: { [key]: { source, mutants } },
})

const link = (one) => `https://example.test/${one.path}#L${one.line}`

/* --------------------------------- Shards --------------------------------- */

test('every item lands in exactly one shard, balanced by weight', () => {
  const entries = Array.from({ length: 40 }, (_, index) => ({
    item: `pkg/item-${index}.go`,
    weight: (index + 1) * 25,
  }))
  const shards = [1, 2, 3, 4].map((index) => pickShard(entries, index, 4))
  assert.deepEqual(shards.flat().sort(), entries.map((one) => one.item).sort())
  const weightByItem = new Map(entries.map((one) => [one.item, one.weight]))
  const totals = shards.map((one) => one.reduce((sum, item) => sum + weightByItem.get(item), 0))
  assert.ok(Math.max(...totals) - Math.min(...totals) <= 100)
})

test('largest items are placed into separate shards first', () => {
  const owners = assignShards(
    [
      { item: './a', weight: 3000 },
      { item: './b', weight: 2900 },
      { item: './c', weight: 400 },
      { item: './d', weight: 300 },
    ],
    2,
  )
  assert.notEqual(owners.get('./a'), owners.get('./b'))
  assert.equal(owners.get('./c'), owners.get('./b'))
})

test('untracked items absent from owners are still assigned to shards without moving tracked items', () => {
  const owners = new Map([
    ['src/a.ts', 1],
    ['src/b.ts', 2],
  ])
  const items = ['src/a.ts', 'src/b.ts', 'src/new-big.ts', 'src/new-small.ts']
  const lines = new Map([
    ['src/new-big.ts', 400],
    ['src/new-small.ts', 100],
  ])
  const shard1 = selectShardItems(items, owners, 1, 2, (item) => lines.get(item))
  const shard2 = selectShardItems(items, owners, 2, 2, (item) => lines.get(item))
  assert.ok(shard1.includes('src/a.ts'))
  assert.ok(shard2.includes('src/b.ts'))
  assert.deepEqual([...shard1, ...shard2].sort(), [...items].sort())
  assert.deepEqual(
    selectShardItems(
      items,
      new Map([
        ['src/a.ts', 1],
        ['src/b.ts', 1],
      ]),
      1,
      1,
      (item) => lines.get(item),
    ),
    items,
  )
})

test('a Go file weighs the time its mutants took, and one with none its lines at the measured rate', () => {
  const weights = [
    { item: 'note/cache.go', weight: 100 },
    { item: 'note/heads.go', weight: 100 },
    { item: 'vector/cosine.go', weight: 300 },
    { item: 'vector/new.go', weight: 50 },
  ]
  const costs = new Map([
    ['note/cache.go', 90_000],
    ['note/heads.go', 70_000],
    ['vector/cosine.go', 3000],
  ])
  assert.deepEqual(weighByCost(weights, costs), [
    { item: 'note/cache.go', weight: 90_000 },
    { item: 'note/heads.go', weight: 70_000 },
    { item: 'vector/cosine.go', weight: 3000 },
    { item: 'vector/new.go', weight: 16_300 },
  ])
  assert.deepEqual(weighByCost(weights, new Map()), weights)
  assert.deepEqual(
    readGoCosts({
      entries: [
        { rel_file: 'note/cache.go', duration_ms: 40 },
        { rel_file: 'note/cache.go', duration_ms: 2 },
        { rel_file: 'note/heads.go' },
      ],
    }),
    new Map([
      ['note/cache.go', 42],
      ['note/heads.go', 0],
    ]),
  )
  assert.deepEqual(readGoCosts(null), new Map())
})

test('the files of a package slower than a shard are spread over several shards', () => {
  const target = getTarget('libs-core-kernel')
  const files = [...getShardOwners(target).keys()]
  const heavy = files.filter((file) => file.startsWith('adapter/index/note/'))
  assert.ok(heavy.length > 2)
  const costs = new Map(files.map((file) => [file, heavy.includes(file) ? 10_000_000 : 1000]))
  const owners = getShardOwners(target, target.shards, costs)
  assert.equal(new Set(heavy.map((file) => owners.get(file))).size, heavy.length)
})

test('a shard mutates its own files of a package and excludes the others', () => {
  const entries = [
    {
      pkg: './adapter/index/note',
      files: ['adapter/index/note/cache.go', 'adapter/index/note/gen.go', 'adapter/index/note/heads.go'],
      excluded: ['adapter/index/note/gen.go'],
    },
    { pkg: './domain/vector', files: ['domain/vector/cosine.go'], excluded: [] },
  ]
  const picked = pickGoFiles(entries, new Set(['adapter/index/note/heads.go']), MODULE)
  assert.deepEqual(picked.packages, ['./adapter/index/note'])
  assert.deepEqual(picked.others, ['^adapter/index/note/cache\\.go$', '^adapter/index/note/gen\\.go$'])
  assert.deepEqual(picked.runPaths, { 'heads.go': 'adapter/index/note/heads.go' })
})

test('a target takes a shard per slice of its source, within the ceiling', () => {
  assert.equal(getShardCount('go', 1), 1)
  assert.equal(getShardCount('go', 2001), 2)
  assert.equal(getShardCount('ts', 3000), 1)
  assert.equal(getShardCount('ts', 3001), 2)
  assert.equal(getShardCount('go', 10_000_000), 48)
})

test('a folder holding a Go module and a package names both by kind', () => {
  const named = nameTargets([
    { kind: 'go', at: 'apps/mobile' },
    { kind: 'ts', at: 'apps/mobile' },
    { kind: 'go', at: 'libs/core/kernel' },
  ])
  assert.deepEqual(
    named.map((one) => one.name),
    ['apps-mobile-go', 'apps-mobile-ts', 'libs-core-kernel'],
  )
})

test('test data outside the package is found from the paths its tests import', () => {
  const tests = [
    {
      path: 'libs/ui/components/src/shared/lib/text/address.test.ts',
      source:
        "import cases from '../../../../../../shared/protocol/testdata/addresses.json'\nimport { read } from './address'\nimport raw from '../../../../../../shared/protocol/testdata/html/spine.html?raw'",
    },
  ]
  assert.deepEqual(findTestdata('libs/ui/components', tests), ['libs/shared/protocol/testdata'])
})

test('a folder a test helper reads outside the package is kept whole', () => {
  const tests = [
    {
      path: 'apps/desktop/notes/ui/src/testing/realCommands.ts',
      source:
        "const PLUGINS = resolve(import.meta.dirname, '../../../../../../plugins')\nconst here = new URL('../..', import.meta.url)",
    },
  ]
  const folders = new Set(['apps', 'apps/desktop', 'apps/desktop/notes/ui', 'plugins'])
  assert.deepEqual(findTestdata('apps/desktop/notes/ui', tests, folders), ['plugins'])
})

test('the files a Vitest config reaches through its imports are read for the test data they need', () => {
  const files = new Map([
    ['apps/phone/vitest.config.ts', "import { storyAliases } from './.storybook/vite.config'"],
    ['apps/phone/.storybook/vite.config.ts', "import { createPlugin } from '../../../libs/sdk/stories/.storybook/utilities'"],
    ['libs/sdk/stories/.storybook/utilities.ts', "import { getCss } from '../../src/css.ts'"],
    ['libs/sdk/src/css.ts', "import { readFileSync } from 'node:fs'"],
  ])
  const found = listImportedFiles('apps/phone/vitest.config.ts', new Set(files.keys()), (path) => files.get(path))

  assert.deepEqual(found.map((one) => one.path).sort(), [...files.keys()].sort())
  assert.deepEqual(findTestdata('apps/phone', found), ['libs/sdk/src', 'libs/sdk/stories/.storybook'])
})

test('the phone keeps the Storybook utilities its Vitest config imports through its Storybook config', () => {
  const phone = getTargets().find((one) => one.at === 'apps/mobile/notes/ui')
  assert.ok(phone.testdata.includes('tools/plugin-stories/.storybook'))
  assert.ok(phone.testdata.includes('libs/plugin/sdk-ts/src'))
})

test('the editor keeps the plugins folder and the translations of its aliased plugin manager', () => {
  const editor = getTargets().find((one) => one.at === 'apps/desktop/notes/ui')
  assert.ok(editor.testdata.includes('plugins'))
  assert.ok(editor.testdata.includes('libs/plugin/manager/src'))
  assert.ok(editor.testdata.includes('libs/plugin/manager/locales'))
})

test('the tree yields the core module and the components package, with what their tests read', () => {
  const found = getTargets()
  const core = found.find((one) => one.at === 'libs/core/kernel')
  const ui = found.find((one) => one.at === 'libs/ui/components')
  assert.equal(core?.kind, 'go')
  assert.ok(core.shards > 1)
  assert.equal(ui?.kind, 'ts')
  assert.deepEqual(ui.testdata, [])
  assert.equal(new Set(found.map((one) => one.name)).size, found.length)
})

test('a plugin whose code is all frontend is a TypeScript target named by its folder', () => {
  const graph = getTargets().find((one) => one.name === 'plugins-views-plex-graph')
  assert.equal(graph?.kind, 'ts')
  assert.equal(graph.at, 'plugins/views-plex-graph')
})

test('a plugin holding a Go module and a frontend names both by kind', () => {
  const todos = getTargets().filter((one) => one.at === 'plugins/todos')
  assert.deepEqual(todos.map((one) => [one.name, one.kind]).sort(), [
    ['plugins-todos-go', 'go'],
    ['plugins-todos-ts', 'ts'],
  ])
})

test('packages with source under src stay TypeScript targets', () => {
  const names = getTargets()
    .filter((one) => one.kind === 'ts')
    .map((one) => one.name)
  for (const name of [
    'apps-desktop-notes-ui',
    'apps-mobile-notes-ui',
    'libs-ui-components',
    'libs-core-client',
  ]) {
    assert.ok(names.includes(name), name)
  }
})

test('a plugin frontend file is mutated with its own plugin target and no other', () => {
  const targets = getTargets()
  const file = 'plugins/views-plex-graph/frontend/lib/picture.ts'
  const holding = targets.filter((one) => one.kind === 'ts' && file.startsWith(`${one.at}/`))
  assert.deepEqual(
    holding.map((one) => one.name),
    ['plugins-views-plex-graph'],
  )
  assert.equal(findTarget(targets, 'plugins/todos/frontend/api/todos.ts').name, 'plugins-todos-ts')
})

test('plugin frontend source is told apart from tests, stories, barrels and test support', () => {
  assert.equal(isMutatedSource('plugins/views-plex-graph/frontend/lib/picture.ts'), true)
  assert.equal(isMutatedSource('plugins/views-plex-graph/frontend/lib/picture.test.ts'), false)
  assert.equal(isMutatedSource('plugins/notes/frontend/editor/ui/Editor.stories.ts'), false)
  assert.equal(isMutatedSource('plugins/views-plex-graph/frontend/index.ts'), false)
  assert.equal(isMutatedSource('plugins/views-plex-graph/frontend/fixtures/clock.ts'), false)
  assert.equal(isMutatedSource('plugins/notes/frontend/testing/noLayout.ts'), false)
  assert.equal(isMutatedSource('plugins/notes/frontend/editor/ui/Editor.vue'), false)
  assert.equal(isMutatedSource('plugins/views-plex-graph/vite.config.ts'), false)
})

test('the TypeScript run uses the workspace Stryker CLI from the repository root', () => {
  const workspace = join(root, 'tools', 'ci-mutation')
  assert.deepEqual(createStrykerCommand(), {
    command: 'node',
    args: [
      join(workspace, 'node_modules', '@stryker-mutator', 'core', 'bin', 'stryker.js'),
      'run',
      join(workspace, 'stryker.config.mjs'),
    ],
    cwd: root,
  })
})

test('the generated Vitest config keeps the projects that do not run in a browser', () => {
  const config = renderVitestConfig('apps/desktop/notes/ui')
  assert.match(config, /from '\.\.\/\.\.\/apps\/desktop\/notes\/ui\/vitest\.config\.ts'/)
  assert.match(config, /!isBrowser\(one\)/)
})

test('source under test is told apart from tests, stories and barrels', () => {
  assert.equal(isMutatedSource('libs/ui/components/src/lib/span.ts'), true)
  assert.equal(isMutatedSource('libs/ui/components/src/lib/span.test.ts'), false)
  assert.equal(isMutatedSource('libs/ui/components/src/lib/span.stories.ts'), false)
  assert.equal(isMutatedSource('libs/ui/components/src/lib/index.ts'), false)
  assert.equal(isMutatedSource('apps/desktop/notes/ui/src/main.ts'), false)
  assert.equal(isMutatedSource('libs/ui/components/src/lib/Span.vue'), false)
  assert.equal(isMutatedGo('usecase/note/open.go'), true)
  assert.equal(isMutatedGo('usecase/note/open_test.go'), false)
  assert.equal(isMutatedGo('usecase/note/testdata/case.go'), false)
  assert.equal(isMutatedGo('internal/testsupport/indexfile/index.go'), false)
  assert.equal(isMutatedGo('server/servertest/lifecycle.go'), false)
  assert.equal(isMutatedGo('plugintest/messages.go'), false)
  assert.equal(isMutatedSource('apps/desktop/notes/ui/src/testing/answers.ts'), false)
  assert.equal(isMutatedSource('libs/ui/components/src/features/plex/fixtures/build.ts'), false)
  assert.equal(isMutatedSource('libs/ui/components/src/shared/fixtures/clock.ts'), false)
  assert.equal(isMutatedGo('usecase/note/fixtures/case.go'), false)
})

test('generated Go files are excluded by header and mixed packages exclude them per file', () => {
  assert.equal(
    isGeneratedGoSource('// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage acp\n'),
    true,
  )
  assert.equal(
    isGeneratedGoSource('// Code generated by events.mjs. DO NOT EDIT.\r\npackage host\r\n'),
    true,
  )
  assert.equal(
    isGeneratedGoSource('package note\n// Code generated by tool. DO NOT EDIT.\n'),
    false,
  )
  assert.equal(isGeneratedGoSource('package note\nfunc Open() {}\n'), false)

  assert.equal(isMutatedGoFile('libs/plugin/sdk-go/contracts/acp/acp.pb.go'), false)
  assert.equal(isMutatedGoFile('libs/plugin/sdk-go/host/events.go'), false)
  assert.equal(isMutatedGoFile('libs/plugin/sdk-go/contracts/acp/task.go'), true)

  const mod = join(root, 'libs/plugin/sdk-go')
  const listed = [
    `${mod}/contracts/acp acp.pb.go task.go`,
    `${mod}/gen/v1 catalog.pb.go`,
    `${mod}/host events.go client.go`,
  ].join('\n')
  const mutated = new Set([
    'libs/plugin/sdk-go/contracts/acp/task.go',
    'libs/plugin/sdk-go/host/client.go',
  ])
  assert.deepEqual(
    collectGoPackages('libs/plugin/sdk-go', listed, (path) => mutated.has(path)),
    [
      {
        pkg: './contracts/acp',
        files: ['contracts/acp/acp.pb.go', 'contracts/acp/task.go'],
        excluded: ['contracts/acp/acp.pb.go'],
      },
      { pkg: './host', files: ['host/events.go', 'host/client.go'], excluded: ['host/events.go'] },
    ],
  )
  assert.equal(getTarget('libs-shared-protocol').shards, 1)
})

test('the sandbox keeps the package and its test data and drops their siblings', () => {
  assert.deepEqual(keepOnly(['libs/ui/components', 'libs/shared/protocol/testdata']), [
    '/*',
    '!/libs',
    '/libs/*',
    '!/libs/ui',
    '/libs/ui/*',
    '!/libs/ui/components',
    '!/libs/shared',
    '/libs/shared/*',
    '!/libs/shared/protocol',
    '/libs/shared/protocol/*',
    '!/libs/shared/protocol/testdata',
  ])
})

/* --------------------------------- Report --------------------------------- */

test('the replaced text is read from the source, across lines too', () => {
  const source = 'const a = 1\nif (width > limit) {\n  grow(\n    width)\n}\n'
  assert.equal(getOriginalText(source, at(2, 5, 18)), 'width > limit')
  assert.equal(
    getOriginalText(source, { start: { line: 3, column: 3 }, end: { line: 4, column: 11 } }),
    'grow( width)',
  )
})

test('a mutant keeps its key when lines are added above it', () => {
  const mutant = {
    id: '1',
    mutatorName: 'EqualityOperator',
    replacement: 'width >= limit',
    status: 'Survived',
  }
  const before = readMutants(ts, [
    report('if (width > limit) {}\n', [{ ...mutant, location: at(1, 5, 18) }]),
  ])
  const after = readMutants(ts, [
    report('// a note\n\nif (width > limit) {}\n', [{ ...mutant, location: at(3, 5, 18) }]),
  ])
  assert.equal(before[0].key, after[0].key)
  assert.equal(before[0].path, 'libs/ui/components/src/lib/span.ts')
  assert.equal(after[0].line, 3)
})

test('identical mutants in one file are told apart by their order', () => {
  const source = 'a > b\na > b\n'
  const mutants = [1, 2].map((line) => ({
    id: String(line),
    mutatorName: 'EqualityOperator',
    replacement: 'a >= b',
    status: 'Survived',
    location: at(line, 1, 6),
  }))
  const [first, second] = readMutants(ts, [report(source, mutants)])
  assert.notEqual(first.key, second.key)
})

test('a Go mutant is placed by the module path its id carries', () => {
  const [one] = readMutants(go, [
    report(
      'package cardid\n',
      [
        {
          id: 'internal/cardid/cardid.go:New:RETURN_TRUE#1',
          mutatorName: 'RETURN_TRUE',
          replacement: 'true',
          status: 'Survived',
          location: at(1, 1, 8),
        },
      ],
      'cardid.go',
    ),
  ])
  assert.equal(one.path, 'libs/core/kernel/internal/cardid/cardid.go')
})

test('a timeout contributes to the denominator and never to the detected count', () => {
  const statuses = [
    ...Array(18).fill('Killed'),
    'Timeout',
    'Survived',
    'Survived',
    'NoCoverage',
    'CompileError',
  ]
  const summary = summarize(statuses.map((status) => ({ status })))
  assert.equal(summary.efficacy, (100 * 18) / 21)
  assert.equal(summary.total, 23)
  assert.equal(summary.counts.CompileError, 1)
})

test('a timeout share of five percent or more leaves efficacy unmeasured', () => {
  const mutants = [...Array(19).fill({ status: 'Killed' }), { status: 'Timeout' }]
  assert.equal(summarize(mutants).efficacy, null)
  assert.equal(summarize(mutants).lowerBound, 95)
  assert.match(renderSummary('identity', mutants), /1 timed out, .*efficacy not measured/)
  const body = renderBody({
    name: 'libs-shared-identity',
    summary: summarize(mutants),
    survivors: [],
    link,
    runUrl: 'https://example.test/runs/1',
  })
  assert.match(body, /efficacy not measured \(at least 95% killed\)/)
})

test('the badge counts only kills and reports excessive timeouts as unmeasured', () => {
  const dir = mkdtempSync(join(tmpdir(), 'mutation-badge-'))
  try {
    const mutants = [{ status: 'Killed' }, { status: 'Timeout' }, { status: 'NoCoverage' }]
    writeFileSync(join(dir, 'identity.json'), JSON.stringify(report('', mutants)))
    assert.deepEqual(calculateMutationScore(dir), {
      detected: 1,
      undetected: 0,
      total: 2,
      efficacy: null,
    })
    const kills = Array(200).fill({ status: 'Killed' })
    writeFileSync(join(dir, 'other.json'), JSON.stringify(report('', kills)))
    assert.deepEqual(calculateMutationScore(dir), {
      detected: 201,
      undetected: 0,
      total: 202,
      efficacy: 99,
    })
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

/* ---------------------------------- Issue --------------------------------- */

const survivor = (key) => ({
  key,
  path: 'libs/ui/components/src/lib/span.ts',
  line: 4,
  mutator: 'EqualityOperator',
  original: 'a > b',
  replacement: 'a >= b',
})

const bodyWith = (keys) =>
  renderBody({
    name: ts.name,
    summary: { counts: { Survived: keys.length }, total: keys.length, efficacy: 0 },
    survivors: keys.map(survivor),
    link,
    runUrl: 'https://example.test/runs/1',
  })

test('the body names its target and carries the keys it was written with', () => {
  const body = bodyWith(['aaaaaa1111', 'bbbbbb2222'])
  assert.equal(isTargetIssue(ts.name, body), true)
  assert.equal(isTargetIssue('core', body), false)
  assert.deepEqual([...readKeys(body)], ['aaaaaa', 'bbbbbb'])
})

test('large mutation reports fit in GitHub issues and comments', () => {
  const survivors = Array.from({ length: 100 }, (_, index) => ({
    ...survivor(index.toString(16).padStart(6, '0')),
    line: index + 1,
    original: 'a'.repeat(1800),
  }))
  const body = renderBody({
    name: ts.name,
    summary: { counts: { Survived: 100 }, total: 100, efficacy: 0 },
    survivors,
    link,
    runUrl: 'https://example.test/runs/1',
  })
  assert.equal(readKeys(body).size, survivors.length)
  for (const report of [body, renderComment(survivors, link)]) {
    assert.ok(report.length <= 65536)
    const listed = report.split('\n').filter((row) => row.startsWith('- [')).length
    assert.ok(listed > 0)
    assert.ok(report.includes(`…and ${survivors.length - listed} more`))
  }
})

test('no issue and survivors: one is created', () => {
  assert.equal(planIssue(undefined, [survivor('aaaaaa1111')]).action, 'create')
})

test('the same survivors again: the body is rewritten and nothing is new', () => {
  const existing = { state: 'OPEN', body: bodyWith(['aaaaaa1111']) }
  assert.deepEqual(planIssue(existing, [survivor('aaaaaa1111')]), { action: 'update', fresh: [] })
})

test('a survivor not listed before is announced', () => {
  const existing = { state: 'OPEN', body: bodyWith(['aaaaaa1111']) }
  const plan = planIssue(existing, [survivor('aaaaaa1111'), survivor('cccccc3333')])
  assert.equal(plan.action, 'update')
  assert.deepEqual(
    plan.fresh.map((one) => one.key),
    ['cccccc3333'],
  )
})

test('no survivors left: an open issue is closed, a closed one is left alone', () => {
  assert.equal(planIssue({ state: 'OPEN', body: bodyWith(['aaaaaa1111']) }, []).action, 'close')
  assert.equal(planIssue({ state: 'CLOSED', body: bodyWith([]) }, []).action, 'none')
  assert.equal(planIssue(undefined, []).action, 'none')
})

test('a survivor after the issue was closed opens a new issue that follows the closed one', () => {
  const closed = { number: 12, state: 'CLOSED', body: bodyWith([]) }
  const plan = planIssue(closed, [survivor('aaaaaa1111')])
  assert.equal(plan.action, 'create')
  assert.equal(plan.follows, 12)
})

test('a new issue names the closed issue it follows', () => {
  const body = renderBody({
    name: ts.name,
    summary: { counts: { Survived: 1 }, total: 1, efficacy: 0 },
    survivors: [survivor('aaaaaa1111')],
    link,
    runUrl: 'https://example.test/runs/1',
    follows: 12,
  })
  assert.ok(body.includes('Follows #12.'))
  assert.ok(!bodyWith(['aaaaaa1111']).includes('Follows #'))
  assert.equal(readFollows(body), 12)
  assert.equal(readFollows(bodyWith(['aaaaaa1111'])), null)
})

test('reaching the efficacy threshold closes an open issue and leaves others untouched', () => {
  const one = [survivor('aaaaaa1111')]
  const open = { state: 'OPEN', body: bodyWith(['aaaaaa1111']) }
  const closed = { number: 7, state: 'CLOSED', body: bodyWith(['aaaaaa1111']) }

  assert.equal(planIssue(open, one, MIN_EFFICACY).action, 'close')
  assert.equal(planIssue(closed, one, MIN_EFFICACY).action, 'none')
  assert.equal(planIssue(undefined, one, MIN_EFFICACY).action, 'none')
  assert.equal(planIssue(open, one, MIN_EFFICACY + 5).action, 'close')

  assert.equal(planIssue(open, one, MIN_EFFICACY - 0.1).action, 'update')
  assert.deepEqual(planIssue(closed, one, MIN_EFFICACY - 0.1), {
    action: 'create',
    fresh: [],
    follows: 7,
  })
  assert.equal(planIssue(undefined, one, MIN_EFFICACY - 0.1).action, 'create')
})

test('a run with timeouts alone keeps an open issue until the mutants are measured', () => {
  const open = { state: 'OPEN', body: bodyWith(['aaaaaa1111']) }
  assert.equal(planIssue(open, [], null, 1).action, 'none')
  assert.equal(planIssue(undefined, [], null, 1).action, 'none')
  assert.equal(planIssue(open, [survivor('aaaaaa1111')], null, 1).action, 'update')
  assert.equal(planIssue(undefined, [survivor('aaaaaa1111')], null, 1).action, 'create')
})

test('gh passes a buffer large enough for every target issue body', () => {
  let received = null
  const out = gh(['issue', 'list'], 'input-body', (tool, args, options) => {
    received = { tool, args, options }
    return '[]'
  })
  assert.equal(out, '[]')
  assert.equal(received.tool, 'gh')
  assert.deepEqual(received.args, ['issue', 'list'])
  assert.equal(received.options.input, 'input-body')
  assert.equal(received.options.maxBuffer, GH_MAX_BUFFER)
  assert.ok(GH_MAX_BUFFER > 10 * 1024 * 1024)
})

/* --------------------------------- Guards --------------------------------- */

test('the matrix names each shard as the run names its report', () => {
  const targets = getTargets()
  for (const target of targets) {
    const shards = listShards(target.name)
    assert.equal(shards.length, target.shards)
    for (const one of shards) {
      assert.equal(one.name, getRunName(target, one.shard.split('/').map(Number)))
    }
  }
  assert.equal(
    listShards().length,
    targets.reduce((sum, one) => sum + one.shards, 0),
  )
})

test('the body lists one survivor per line and counts the rest of that line', () => {
  const on = (key, line, path = 'libs/ui/components/src/lib/span.ts') => ({
    ...survivor(key),
    line,
    path,
  })
  const lines = groupByLine([on('cccccc3333', 9), on('aaaaaa1111', 4), on('bbbbbb2222', 4)])
  assert.deepEqual(
    lines.map(({ survivor: one, more }) => [one.line, more]),
    [
      [4, 1],
      [9, 0],
    ],
  )
})

test('the body carries how many survived, for the next run to compare', () => {
  const body = renderBody({
    name: ts.name,
    summary: { counts: { Survived: 2 }, total: 2, efficacy: 0 },
    survivors: [survivor('aaaaaa1111'), survivor('bbbbbb2222')],
    link,
    runUrl: 'https://example.test/runs/2',
    previous: 5,
  })
  assert.equal(readCount(body), 2)
  assert.match(body, /Survivors: 2 \(5 on the run before\), on 1 lines/)
  assert.equal(readCount('no marker'), null)
})

/* ---------------------------------- File ---------------------------------- */

test('a file is mutated with the deepest target of its kind that holds it', () => {
  const targets = [
    { name: 'apps-desktop', kind: 'go', at: 'apps/desktop' },
    { name: 'apps-desktop-notes-ui', kind: 'ts', at: 'apps/desktop/notes/ui' },
    { name: 'apps-mobile-notes', kind: 'go', at: 'apps/mobile/notes' },
    { name: 'apps-mobile-notes-ui', kind: 'ts', at: 'apps/mobile/notes/ui' },
  ]
  assert.equal(findTarget(targets, 'apps/desktop/notes/ui/src/a.ts').name, 'apps-desktop-notes-ui')
  assert.equal(findTarget(targets, 'apps/desktop/shell/a.go').name, 'apps-desktop')
  assert.equal(findTarget(targets, 'apps/mobile/notes/core/a.go').name, 'apps-mobile-notes')
  assert.equal(findTarget(targets, 'apps/mobile/notes/ui/src/a.ts').name, 'apps-mobile-notes-ui')
  assert.throws(() => findTarget(targets, 'libs/plugin/sdk-ts/src/a.ts'))
})

test('the mutants a file run prints are the unnoticed ones, in line order', () => {
  const one = (line, status) => ({ ...survivor('aaaaaa1111'), line, status })
  assert.deepEqual(formatSurvivors([one(9, 'Survived'), one(3, 'Killed'), one(4, 'NoCoverage')]), [
    'libs/ui/components/src/lib/span.ts:4 not covered EqualityOperator: a > b → a >= b',
    'libs/ui/components/src/lib/span.ts:9 survived EqualityOperator: a > b → a >= b',
  ])
})

test('package patterns are read relative to the module and nothing else passes', () => {
  assert.deepEqual(parsePackages(''), [])
  assert.deepEqual(parsePackages(undefined), [])
  assert.deepEqual(parsePackages(' ./domain/vector/...,./usecase/vault  . ./...'), [
    './domain/vector/...',
    './usecase/vault',
    '.',
    './...',
  ])
  for (const bad of ['domain/vector', '../x', './a/../b', '-toolexec=x', './a/...b', '/abs', './.hidden']) {
    assert.throws(() => parsePackages(bad), /not a package pattern/, bad)
  }
})

test('packages make one shard of their Go target, named as the target', () => {
  assert.deepEqual(listShards('libs-core-kernel', ['./domain/vector/...', './usecase/vault']), [
    {
      target: 'libs-core-kernel',
      kind: 'go',
      at: 'libs/core/kernel',
      shard: '1/1',
      name: 'libs-core-kernel',
      packages: './domain/vector/... ./usecase/vault',
    },
  ])
  assert.equal(getRunName(getTarget('libs-core-kernel'), [1, 1]), 'libs-core-kernel')
  assert.throws(() => listShards('libs-ui-components', ['./...']), /Go targets only/)
  assert.throws(() => listShards('all', ['./...']), /no mutation target called all/)
})

test('the unnoticed mutants of several files are listed by file, then line', () => {
  const one = (path, line) => ({ ...survivor('aaaaaa1111'), path, line, status: 'Survived' })
  assert.deepEqual(
    formatSurvivors([one('pkg/b.go', 2), one('pkg/a.go', 9), one('pkg/b.go', 1)]).map((line) =>
      line.split(' ')[0],
    ),
    ['pkg/a.go:9', 'pkg/b.go:1', 'pkg/b.go:2'],
  )
})

test('the job summary counts the outcomes and lists the unnoticed mutants', () => {
  const one = (line, status) => ({ ...survivor('aaaaaa1111'), line, status })
  const summary = renderSummary('libs-ui-2-of-3', [
    one(9, 'Survived'),
    one(3, 'Killed'),
    one(4, 'NoCoverage'),
  ])
  assert.equal(
    summary,
    [
      '### libs-ui-2-of-3',
      '',
      '3 mutants, 1 killed, 1 survived, 0 timed out, 1 not covered, efficacy 50.0%.',
      '',
      '```text',
      'libs/ui/components/src/lib/span.ts:4 not covered EqualityOperator: a > b → a >= b',
      'libs/ui/components/src/lib/span.ts:9 survived EqualityOperator: a > b → a >= b',
      '```',
      '',
    ].join('\n'),
  )
  assert.match(renderSummary('libs-ui', []), /0 mutants, .* efficacy n\/a\.\n$/)
  assert.match(renderSummary('libs-ui', null), /did not finish/)
  const many = Array.from({ length: 1003 }, (_, line) => one(line + 1, 'Survived'))
  assert.match(renderSummary('libs-ui', many), /\n3 more in the artifact `mutation-libs-ui`\.\n$/)
})

/* ---------------------------------- Cache --------------------------------- */

const GO_OWNERS = new Map([
  ['pkg0/a.go', 1],
  ['pkg1/a.go', 2],
])

const goCache = (entries, toolchain = 'go1.26.0') => ({
  schema_version: 7,
  go_module: 'example.test/core',
  tool_version: 'v0.6.1',
  go_toolchain: toolchain,
  coverage_key: 'key',
  coverage_profile: 'mode: set',
  entries,
})

const entry = (rel_file, status) => ({ rel_file, line: 1, col: 1, type: 'NEGATE', status })

test('a fresh run keeps Go shard weights and removes the previous results of both tools', () => {
  const dir = mkdtempSync(join(tmpdir(), 'mutation-fresh-'))
  try {
    const path = join(dir, 'cache.json')
    const cached = goCache([{ ...entry('a.go', 'LIVED'), duration_ms: 42 }])
    writeFileSync(path, JSON.stringify(cached))
    assert.deepEqual(prepareCache(go, path, false), new Map([['a.go', 42]]))
    assert.ok(existsSync(path))
    assert.deepEqual(prepareCache(go, path, true), new Map([['a.go', 42]]))
    assert.equal(existsSync(path), false)
    assert.deepEqual(prepareCache(go, path, true), new Map())
    writeFileSync(path, JSON.stringify({ files: {} }))
    assert.deepEqual(prepareCache(ts, path, true), new Map())
    assert.equal(existsSync(path), false)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('a Go cache takes each file from the shard that holds it', () => {
  const [first, second] = ['pkg0/a.go', 'pkg1/a.go']
  const previous = goCache([entry(first, 'LIVED'), entry(second, 'LIVED')])
  const merged = mergeGoCaches(GO_OWNERS, previous, [
    { index: 1, cache: goCache([entry(first, 'KILLED'), entry(second, 'LIVED')]) },
    { index: 2, cache: goCache([entry(first, 'LIVED'), entry(second, 'KILLED')]) },
  ])
  assert.deepEqual(
    merged.entries.map((one) => [one.rel_file, one.status]).sort(),
    [
      [first, 'KILLED'],
      [second, 'KILLED'],
    ].sort(),
  )
  assert.equal(merged.coverage_key, undefined)
  assert.equal(merged.coverage_profile, undefined)
  assert.equal(merged.go_toolchain, 'go1.26.0')
})

test('a Go shard that wrote nothing keeps its files from the previous cache', () => {
  const [first, second] = ['pkg0/a.go', 'pkg1/a.go']
  const previous = goCache([entry(first, 'LIVED'), entry(second, 'LIVED')])
  const merged = mergeGoCaches(GO_OWNERS, previous, [
    { index: 1, cache: goCache([entry(first, 'KILLED')]) },
  ])
  assert.deepEqual(
    merged.entries.map((one) => [one.rel_file, one.status]).sort(),
    [
      [first, 'KILLED'],
      [second, 'LIVED'],
    ].sort(),
  )
})

test('a Go cache written under another toolchain is dropped from the merge', () => {
  const [first, second] = ['pkg0/a.go', 'pkg1/a.go']
  const previous = goCache([entry(second, 'LIVED')], 'go1.25.0')
  const merged = mergeGoCaches(GO_OWNERS, previous, [
    { index: 1, cache: goCache([entry(first, 'KILLED')]) },
  ])
  assert.deepEqual(
    merged.entries.map((one) => one.rel_file),
    [first],
  )
  assert.equal(mergeGoCaches(GO_OWNERS, null, []), null)
})

test('the merge reads each shard cache by the shard name and writes where no cache was before', () => {
  const target = getTarget('libs-core-kernel')
  const [first, second] = listShards(target.name)
  const owners = getShardOwners(target)
  const held = (shard) => {
    const index = Number(shard.shard.split('/')[0])
    return [...owners.entries()].find(([, owner]) => owner === index)[0]
  }
  const dir = mkdtempSync(join(tmpdir(), 'mutation-merge-'))
  try {
    writeFileSync(
      join(dir, `${first.name}.gomutants.json`),
      JSON.stringify(goCache([entry(held(first), 'KILLED')])),
    )
    writeFileSync(
      join(dir, `${target.name}.gomutants.json`),
      JSON.stringify(goCache([entry(held(second), 'KILLED')])),
    )
    const path = join(dir, 'cache', `${target.name}.gomutants.json`)

    writeMergedCache(target, dir, path)

    const merged = JSON.parse(readFileSync(path, 'utf8'))
    assert.deepEqual(
      merged.entries.map((one) => one.rel_file),
      [held(first)],
    )
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

/* gomutants keys a file by its path under the import path prefix the packages of its run share. */

const MODULE = 'example.test/core'

test('a run of one package keys each file by its name, and a run across the module by its module path', () => {
  assert.deepEqual(
    mapGoRunPaths([{ importPath: `${MODULE}/usecase/note`, files: ['usecase/note/a.go'] }]),
    {
      'a.go': 'usecase/note/a.go',
    },
  )
  assert.deepEqual(
    mapGoRunPaths([
      { importPath: MODULE, files: ['root.go'] },
      { importPath: `${MODULE}/domain/vector`, files: ['domain/vector/a.go'] },
    ]),
    { 'root.go': 'root.go', 'domain/vector/a.go': 'domain/vector/a.go' },
  )
  assert.deepEqual(
    mapGoRunPaths([
      { importPath: `${MODULE}/usecase/note`, files: ['usecase/note/a.go'] },
      { importPath: `${MODULE}/usecase/note/query`, files: ['usecase/note/query/b.go'] },
    ]),
    { 'a.go': 'usecase/note/a.go', 'query/b.go': 'usecase/note/query/b.go' },
  )
})

test('the prefix of a run is cut at a slash, and a path two files of a run share keys neither', () => {
  assert.equal(
    getGoCommonPrefix([`${MODULE}/usecase/notes`, `${MODULE}/usecase/note`]),
    `${MODULE}/usecase`,
  )
  assert.equal(
    getGoCommonPrefix([`${MODULE}/usecase/note`, `${MODULE}/usecase/notes`]),
    `${MODULE}/usecase/note`,
  )
  assert.equal(getGoCommonPrefix(['a.test/one', 'b.test/two']), '')
  assert.deepEqual(
    mapGoRunPaths([
      { importPath: `${MODULE}/usecase/note`, files: ['usecase/note/a.go'] },
      { importPath: `${MODULE}/usecase/notes`, files: ['usecase/notes/a.go'] },
      { importPath: `${MODULE}/usecase/note/s`, files: ['usecase/note/s/a.go'] },
    ]),
    { 'a.go': 'usecase/note/a.go' },
  )
})

test('a cache keyed for a run holds the files of the run and is keyed by module paths again for the merge', () => {
  const runPaths = { 'a.go': 'usecase/note/a.go' }
  const cache = goCache([
    entry('usecase/note/a.go', 'KILLED'),
    entry('usecase/search/a.go', 'LIVED'),
  ])

  const run = toGoRunCache(cache, runPaths)

  assert.deepEqual(
    run.entries.map((one) => [one.rel_file, one.status]),
    [['a.go', 'KILLED']],
  )
  assert.deepEqual(toGoModuleCache(run, runPaths).entries, [entry('usecase/note/a.go', 'KILLED')])
  assert.deepEqual(toGoModuleCache(goCache([entry('gone.go', 'LIVED')]), runPaths).entries, [])
})

test('the merge keys a shard cache by module paths with the paths its run wrote beside it', () => {
  const target = getTarget('libs-core-kernel')
  const [first] = listShards(target.name)
  const owners = getShardOwners(target)
  const [file] = [...owners.entries()].find(([, owner]) => owner === 1)
  const dir = mkdtempSync(join(tmpdir(), 'mutation-merge-'))
  try {
    writeFileSync(
      join(dir, `${first.name}.gomutants.json`),
      JSON.stringify(goCache([entry('a.go', 'KILLED')])),
    )
    writeFileSync(join(dir, `${first.name}.paths.json`), JSON.stringify({ 'a.go': file }))
    const path = join(dir, 'cache', `${target.name}.gomutants.json`)

    writeMergedCache(target, dir, path)

    const merged = JSON.parse(readFileSync(path, 'utf8'))
    assert.deepEqual(
      merged.entries.map((one) => one.rel_file),
      [file],
    )
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('a targeted package run measures timed-out mutants again and reuses kills', () => {
  const cache = goCache([entry('slip39/a.go', 'TIMED OUT'), entry('slip39/b.go', 'KILLED')])
  const runPaths = { 'a.go': 'slip39/a.go', 'b.go': 'slip39/b.go' }
  assert.deepEqual(toGoRunCache(cache, runPaths, true).entries, [entry('b.go', 'KILLED')])
  assert.equal(toGoRunCache(cache, runPaths).entries.length, 2)
})

const TS_FIRST = 'libs/ui/components/src/lib/file0.ts'
const TS_SECOND = 'libs/ui/components/src/lib/file1.ts'
const TS_OWNERS = new Map([
  [TS_FIRST, 1],
  [TS_SECOND, 2],
])

const TESTS = 'libs/ui/components/src/lib/span.test.ts'
const TEST_SOURCE = "it('grows', () => {})\nit('shrinks', () => {})\n"

/** A Stryker report whose tests are numbered in the order given. */
const strykerReport = (names, files, testSource = TEST_SOURCE) => ({
  schemaVersion: '1.0',
  files,
  testFiles: {
    [TESTS]: {
      source: testSource,
      tests: names.map((name, id) => ({
        id: String(id),
        name,
        location: { start: { line: name === 'grows' ? 1 : 2, column: 1 } },
      })),
    },
  },
})

const strykerFile = (status, killedBy) => ({
  source: 'export const a = 1\n',
  mutants: [{ id: '1', mutatorName: 'NumericLiteral', status, killedBy, coveredBy: killedBy }],
})

const getKillers = (report, file) =>
  report.files[file].mutants[0].killedBy.map(
    (id) => report.testFiles[TESTS].tests.find((one) => one.id === id).name,
  )

test('a Stryker report takes each file from the shard that holds it and renames its tests', () => {
  const [first, second] = [TS_FIRST, TS_SECOND]
  const merged = mergeStrykerReports(
    TS_OWNERS,
    null,
    [
      {
        index: 1,
        report: strykerReport(['grows', 'shrinks'], {
          [first]: strykerFile('Killed', ['1']),
          [second]: strykerFile('Survived', []),
        }),
      },
      {
        index: 2,
        report: strykerReport(['shrinks', 'grows'], { [second]: strykerFile('Killed', ['1']) }),
      },
    ],
    () => TEST_SOURCE,
  )
  assert.equal(merged.files[second].mutants[0].status, 'Killed')
  assert.deepEqual(getKillers(merged, first), ['shrinks'])
  assert.deepEqual(getKillers(merged, second), ['grows'])
  assert.equal(merged.testFiles[TESTS].tests.length, 2)
})

test('a Stryker shard that wrote nothing keeps its files from the previous report', () => {
  const [first, second] = [TS_FIRST, TS_SECOND]
  const previous = strykerReport(['grows', 'shrinks'], {
    [first]: strykerFile('Survived', []),
    [second]: strykerFile('Killed', ['0']),
  })
  const merged = mergeStrykerReports(
    TS_OWNERS,
    previous,
    [
      {
        index: 1,
        report: strykerReport(['grows', 'shrinks'], { [first]: strykerFile('Killed', ['1']) }),
      },
    ],
    () => TEST_SOURCE,
  )
  assert.equal(merged.files[first].mutants[0].status, 'Killed')
  assert.deepEqual(getKillers(merged, second), ['grows'])
})

test('a test whose file changed since a report was written is dropped with the mutants that name it', () => {
  const second = TS_SECOND
  const before = "it('grows', () => { expect(1) })\nit('shrinks', () => {})\n"
  const previous = strykerReport(['grows'], { [second]: strykerFile('Killed', ['0']) }, before)
  const merged = mergeStrykerReports(TS_OWNERS, previous, [], () => TEST_SOURCE)
  assert.deepEqual(merged.files[second].mutants[0].killedBy, [])
  assert.equal(merged.testFiles[TESTS], undefined)
})

test('a shard report keeps the files the shard mutated', () => {
  const report = { files: { 'a.ts': {}, 'b.ts': {} }, testFiles: {} }
  assert.deepEqual(Object.keys(keepFiles(report, ['b.ts']).files), ['b.ts'])
})

test('createGoArgs enables cross-package integration routing and disables cache for single-file runs', () => {
  const shardArgs = createGoArgs({
    packages: ['./usecase/receive'],
    others: ['^usecase/receive/gen\\.pb\\.go$'],
    report: '/tmp/report.json',
    cache: '/tmp/cache.json',
    result: '/tmp/result.json',
    workers: 4,
    isFile: false,
  })
  assert.ok(shardArgs.includes('--integration'))
  assert.ok(shardArgs.includes('--test-flags=-short'))
  assert.ok(shardArgs.includes('--cache=/tmp/cache.json'))
  assert.ok(shardArgs.includes('-exclude-files'))
  assert.equal(shardArgs.at(-1), './usecase/receive')

  const fileArgs = createGoArgs({
    packages: ['./usecase/receive'],
    others: [],
    report: '/tmp/report.json',
    cache: '/tmp/cache.json',
    result: '/tmp/result.json',
    workers: 2,
    isFile: true,
  })
  assert.ok(fileArgs.includes('--integration'))
  assert.ok(fileArgs.includes('--cache=off'))
  assert.ok(!fileArgs.includes('-exclude-files'))
})
