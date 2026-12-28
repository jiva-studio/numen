import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { getPlan, getPluginTokens, getScope, getScopePaths, isE2eInput, planJobs } from './select-tests.mjs'

const e2eRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const repoRoot = path.resolve(e2eRoot, '../../..')
const pluginsRoot = path.resolve(repoRoot, 'plugins')
const desktopFeatureRoots = ['features/editor', 'features/flashcards'].map((dir) =>
  path.resolve(repoRoot, dir),
)

/** All .feature files under `dir`. */
const listFeatureFiles = (dir) =>
  fs.readdirSync(dir, { recursive: true })
    .map(String)
    .filter((name) => name.endsWith('.feature'))
    .map((name) => path.join(dir, name))

/** Splits the interior of a Gherkin table row on unescaped `|` and unescapes cell escapes. */
const splitGherkinCells = (inner) => {
  const cells = []
  let cell = ''
  for (let i = 0; i < inner.length; i += 1) {
    if (inner[i] === '\\' && i + 1 < inner.length) {
      cell += inner[i + 1] === 'n' ? '\n' : inner[i + 1]
      i += 1
    } else if (inner[i] === '|') {
      cells.push(cell.trim())
      cell = ''
    } else {
      cell += inner[i]
    }
  }
  cells.push(cell.trim())
  return cells
}

/** Parses the trimmed cells of a Gherkin table row, or null when `line` is not a table row. */
const parseTableRow = (line) => {
  const trimmed = line.trim()
  if (!trimmed.startsWith('|') || !trimmed.endsWith('|')) return null
  return splitGherkinCells(trimmed.slice(1, -1))
}

const BLOCK_HEADER = /^\s*(Background|Rule|Scenario|Scenario Outline|Scenario Template):/
const EXAMPLES_HEADER = /^\s*(?:Examples|Scenarios):/
const STEP_KEYWORD = /^\s*(?:Given|When|Then|And|But|\*)\s+/
const PLACEHOLDER = /<([^>]+)>/g
const PLUGIN_STEP_ARGUMENTS = [
  /\bplugin "([^"]+)"/g,
  /\bplugin registry (?:revokes|audits) "([^"]+)"/g,
  /\bcode audit of "([^"]+)"/g,
]

/** Returns the doc-string delimiter that starts `line`, or null. */
const getDocStringFence = (line) => {
  const trimmed = line.trim()
  if (trimmed.startsWith('"""')) return '"""'
  return trimmed.startsWith('```') ? '```' : null
}

/** Returns Gherkin lines outside doc strings and comments. */
const readGherkinLines = (text) => {
  const lines = []
  let activeFence = null
  for (const line of text.split('\n')) {
    const fence = getDocStringFence(line)
    if (activeFence !== null) {
      if (fence === activeFence) activeFence = null
      continue
    }
    if (fence !== null) activeFence = fence
    else if (!/^\s*#/.test(line)) lines.push(line)
  }
  return lines
}

/** Appends a Gherkin table row to the active examples table or step data table. */
const appendTableRow = (state, cells) => {
  if (state.examples !== null) {
    if (state.examples.headers === null) state.examples.headers = cells
    else state.examples.rows.push(cells)
  } else if (state.step !== null) {
    state.step.table.push(cells)
  }
}

/** Updates parser state for one non-comment Gherkin line. */
const parseFeatureLine = (state, line) => {
  const cells = parseTableRow(line)
  if (cells !== null) {
    appendTableRow(state, cells)
    return
  }
  const header = BLOCK_HEADER.exec(line)
  if (header !== null) {
    state.step = null
    state.examples = null
    state.block = header[1] === 'Rule' ? null : { steps: [], examples: [] }
    if (state.block !== null) state.blocks.push(state.block)
    return
  }
  if (EXAMPLES_HEADER.test(line)) {
    state.step = null
    state.examples = { headers: null, rows: [] }
    if (state.block !== null) state.block.examples.push(state.examples)
    return
  }
  if (STEP_KEYWORD.test(line) && state.block !== null) {
    state.examples = null
    state.step = { line, table: [] }
    state.block.steps.push(state.step)
  }
}

/** Substitutes outline placeholders in `steps` with one Examples row. */
const expandExampleRow = (steps, headers, row) => {
  const substitute = (value) =>
    value.replace(PLACEHOLDER, (full, name) => {
      const index = headers.indexOf(name)
      return index >= 0 ? row[index] : full
    })
  return steps.map((step) => ({
    line: substitute(step.line),
    table: step.table.map((cells) => cells.map(substitute)),
  }))
}

/** Expands a scenario with Examples against each Examples row; other blocks return their steps unchanged. */
const expandFeatureBlock = (block) =>
  block.examples.length === 0
    ? [block.steps]
    : block.examples.flatMap(({ headers, rows }) =>
        headers === null ? [] : rows.map((row) => expandExampleRow(block.steps, headers, row)),
      )

/** Plugin names or ids passed to one expanded step or its `plugin` table column. */
const extractStepPluginReferences = (step) => {
  const refs = PLUGIN_STEP_ARGUMENTS.flatMap((pattern) =>
    [...step.line.matchAll(pattern)].map((match) => match[1]),
  )
  const pluginColumn = step.table.length > 1 ? step.table[0].indexOf('plugin') : -1
  if (pluginColumn < 0) return refs
  return [...refs, ...step.table.slice(1).map((row) => row[pluginColumn]).filter(Boolean)]
}

/** Plugin names or ids passed to plugin steps or `plugin` table columns after outline expansion. */
const extractFeaturePluginReferences = (text) => {
  const state = { blocks: [], block: null, step: null, examples: null }
  for (const line of readGherkinLines(text)) parseFeatureLine(state, line)
  return new Set(
    state.blocks
      .flatMap(expandFeatureBlock)
      .flatMap((steps) => steps.flatMap(extractStepPluginReferences)),
  )
}

/** Map of plugin display name and plugin id to plugin directory name. */
const readPluginsByLabel = () => {
  const pluginsByLabel = new Map()
  for (const dir of fs.readdirSync(pluginsRoot)) {
    const manifestPath = path.join(pluginsRoot, dir, 'manifest.json')
    if (!fs.existsSync(manifestPath)) continue
    const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'))
    if (manifest.name) pluginsByLabel.set(manifest.name, dir)
    if (manifest.id) pluginsByLabel.set(manifest.id, dir)
  }
  return pluginsByLabel
}

/** Map of plugin directory name to desktop feature files that reference that plugin. */
const collectFeaturePluginReferences = (pluginsByLabel) => {
  const referencedByPlugin = new Map()
  for (const file of desktopFeatureRoots.flatMap(listFeatureFiles)) {
    const rel = path.relative(repoRoot, file)
    for (const label of extractFeaturePluginReferences(fs.readFileSync(file, 'utf8'))) {
      const dir = pluginsByLabel.get(label)
      if (dir === undefined) continue
      const list = referencedByPlugin.get(dir) ?? []
      list.push(rel)
      referencedByPlugin.set(dir, list)
    }
  }
  return referencedByPlugin
}

await test('a plugin change selects its folder, the specs that name it and the acceptance scenarios', () => {
  assert.equal(
    getScope(['plugins/readers-pdf/frontend/reader.ts']),
    'readers.pdf acceptance',
  )
})

await test('a plugin without tests of its own selects the shell alone', () => {
  assert.equal(getScope(['plugins/agents-mcp-server/backend/main.go']), 'shell/')
  assert.deepEqual(getScopePaths('shell/'), ['tests/shell/'])
})

await test('a change to a spec folder selects that folder', () => {
  assert.equal(getScope(['tests/e2e/desktop/tests/plugins/notes/wikilinks.spec.ts']), 'notes')
  assert.equal(
    getScope([
      'tests/e2e/desktop/tests/plugins/system/settings.spec.ts',
      'plugins/tools-updater/backend/main.go',
    ]),
    'system acceptance',
  )
})

await test('a change to the window, the support code or the lock file selects every test', () => {
  for (const file of [
    'libs/core/kernel/usecase/note/create.go',
    'apps/desktop/notes/ui/src/main.ts',
    'tests/e2e/desktop/tests/support/workspace.ts',
    'tests/e2e/desktop/playwright.config.ts',
    'tests/vault/notes/Entropy.md',
    'package-lock.json',
    'Makefile',
    'go.work',
    '.github/workflows/desktop-e2e.yml',
    '.github/workflows/desktop-e2e-build.yml',
    '.github/workflows/desktop-e2e-run.yml',
    '.github/actions/setup-playwright/action.yml',
    '.github/actions/cache-apt/archives.sh',
    '.github/actions/fetch-e2e-build/action.yml',
    '.github/scripts/hash-e2e-build.sh',
    '.github/scripts/run-e2e-build.sh',
    '.github/scripts/apt-retry.sh',
  ]) {
    assert.equal(getScope(['plugins/notes/frontend/index.ts', file]), 'all')
  }
})

await test('a change outside the desktop window, or to its documentation, selects none', () => {
  assert.equal(
    getScope([
      'apps/mobile/notes/ui/src/main.ts',
      'docs/index.md',
      'plugins/notes/README.md',
      'libs/core/kernel/usecase/note/create_test.go',
      'apps/desktop/notes/ui/src/main.test.ts',
      'libs/ui/components/src/Button.stories.ts',
      'plugins/notes/frontend/Note.test.ts',
      'plugins/.golangci.yml',
      'apps/desktop/notes/ui/eslint.config.js',
      'apps/desktop/notes/ui/vitest.config.ts',
      'libs/ui/components/.storybook/main.ts',
      'tests/e2e/desktop/scripts/select-tests.test.mjs',
    ]),
    'none',
  )
  assert.equal(getScope(['tests/e2e/desktop/scripts/select-tests.mjs']), 'all')
  assert.deepEqual(getPlan('none'), [
    'desktop=false',
    'paths=',
    'flashcards=false',
    'acceptance=false',
    'matrix={"include":[]}',
  ])
})

await test('a change to a scenario or its steps selects the acceptance scenarios alone', () => {
  assert.equal(getScope(['features/notes/changes-on-disk.feature']), 'acceptance')
  assert.equal(getScope(['tests/acceptance/desktop/drivers/person.ts']), 'acceptance')
  assert.equal(getScope(['.github/workflows/desktop-acceptance.yml']), 'acceptance')
  assert.deepEqual(getPlan('acceptance'), [
    'desktop=false',
    'paths=',
    'flashcards=false',
    'acceptance=true',
    'matrix={"include":[]}',
  ])
  assert.equal(
    getScope(['features/notes/changes-on-disk.feature', 'tests/e2e/desktop/tests/plugins/notes/wikilinks.spec.ts']),
    'notes acceptance',
  )
  assert.deepEqual(getScopePaths('notes acceptance'), ['tests/plugins/notes/', 'tests/shell/'])
  assert.ok(getPlan('all').includes('acceptance=true'))
  assert.ok(getPlan('notes').includes('acceptance=false'))
  assert.equal(getScopePaths('specs'), undefined)
  assert.ok(getPlan('specs').includes('acceptance=false'))
  assert.ok(getPlan('specs').includes('flashcards=true'))
  assert.ok(getPlan('acceptance').includes('acceptance=true'))
})

await test('a change to the flashcards plugin or its tests starts the flashcards job', () => {
  const scope = getScope(['plugins/views-flashcards-studio/frontend/index.ts'])
  assert.equal(scope, 'flashcards views.flashcards.studio acceptance')
  assert.ok(getPlan(scope).includes('flashcards=true'))
  assert.equal(getScope(['tests/e2e/desktop/flashcards/review.spec.ts']), 'flashcards')
})

await test('a scope of folders runs them and the shell', () => {
  assert.deepEqual(getScopePaths('readers.epub notes'), [
    'tests/plugins/notes/',
    'tests/plugins/readers.epub/',
    'tests/shell/',
  ])
  assert.ok(getPlan('notes').includes('flashcards=false'))
  assert.ok(getPlan('flashcards').includes('flashcards=true'))
  assert.deepEqual(getScopePaths('flashcards'), ['tests/shell/'])
})

await test('every plugin maps to tests that exist, and every plugin test folder has a plugin', () => {
  const reached = new Set()
  for (const dir of fs.readdirSync(pluginsRoot)) {
    if (!fs.existsSync(path.join(pluginsRoot, dir, 'manifest.json'))) continue
    for (const one of getScopePaths(getScope([`plugins/${dir}/a.ts`]))) {
      assert.ok(fs.existsSync(path.join(e2eRoot, one)), `${dir}: ${one} does not exist`)
      reached.add(one)
    }
    assert.ok(getPluginTokens(dir))
  }
  // tests/plugins/system tests the plugin host, which a change to libs/ or apps/desktop/ runs.
  const unreached = fs
    .readdirSync(path.join(e2eRoot, 'tests/plugins'))
    .filter((one) => one !== 'system' && !reached.has(`tests/plugins/${one}/`))
  assert.deepEqual(unreached, [])
})

await test('every test runs in at most four shards an engine', () => {
  const jobs = planJobs(undefined)
  assert.ok(jobs.length >= 2 && jobs.length <= 8)
  assert.deepEqual(jobs[0], { engine: 'chromium', shard: 1, shards: jobs.length / 2 })
})

await test('a change to the connections plugin selects the shell and the acceptance scenarios', () => {
  assert.equal(getScope(['plugins/connections-llm/backend/fakeopenai/server.go']), 'shell/ acceptance')
})

await test('the inputs of the e2e tests leave out documentation, unit tests and linter configs', () => {
  for (const file of [
    'apps/desktop/notes/ui/src/main.ts',
    'plugins/notes/backend/main.go',
    'tests/e2e/desktop/tests/shell/lifecycle/chaos.spec.ts',
    'tests/vault/notes/Entropy.md',
    'features/notes.feature',
    '.github/workflows/desktop-e2e-build.yml',
    '.github/workflows/desktop-e2e-run.yml',
    '.github/workflows/desktop-acceptance.yml',
  ]) {
    assert.equal(isE2eInput(file), true, file)
  }
  for (const file of [
    'libs/core/kernel/README.md',
    'libs/core/kernel/usecase/note/create_test.go',
    'libs/ui/components/eslint.config.mjs',
    '.golangci.yml',
    'apps/docs/index.md',
  ]) {
    assert.equal(isE2eInput(file), false, file)
  }
})

await test('a change to the plex related names plugin selects the acceptance scenarios that guard the names of the plex', () => {
  assert.ok(
    getScope(['plugins/views-plex-related-names/frontend/index.ts']).split(' ').includes('acceptance'),
  )
})

await test('a change to the plex navigation plugin selects the acceptance scenarios that guard the plex', () => {
  assert.ok(
    getScope(['plugins/views-plex-navigation/frontend/index.ts']).split(' ').includes('acceptance'),
  )
})

await test('a change to the plex headings plugin selects the acceptance scenarios that guard the headings of the plex', () => {
  assert.ok(
    getScope(['plugins/views-plex-headings-dropdown/frontend/index.ts']).split(' ').includes('acceptance'),
  )
})

await test('a change to a plugin with acceptance scenarios selects the acceptance scenarios', () => {
  const dirs = ['agents-claude', 'themes-presets', 'tools-taxonomy', 'views-file-tree', 'views-tasks', 'views-title-bar']
  for (const dir of dirs) {
    assert.ok(
      getScope([`plugins/${dir}/frontend/index.ts`]).split(' ').includes('acceptance'),
      `${dir} must select acceptance`,
    )
  }
})

await test('every plugin named in a scenario under features/ has the acceptance token', () => {
  const referencedByPlugin = collectFeaturePluginReferences(readPluginsByLabel())
  assert.ok(referencedByPlugin.size > 0, 'expected scenarios under features/ to name plugins')
  const missing = [...referencedByPlugin]
    .filter(([dir]) => !getPluginTokens(dir).includes('acceptance'))
    .map(([dir, files]) => `${dir} (named in ${files.join(', ')})`)
  assert.deepEqual(missing, [])
})
