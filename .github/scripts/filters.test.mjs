// The filters of .github/filters.yml, matched as dorny/paths-filter matches them: js-yaml reads the
// file, a nested list is flattened, picomatch compiles each glob with `dot: true`, and
// `some-with-excludes` makes a filter true for a file that matches one glob and no `!` glob.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { load } from 'js-yaml'
import picomatch from 'picomatch'
import { getPathPattern } from '../../tools/checks/lib/changed.mjs'

const rawFilters = load(readFileSync(new URL('../filters.yml', import.meta.url), 'utf8'))
const filters = Object.fromEntries(
  Object.entries(rawFilters).map(
    ([name, globs]) => {
      const matchers = [globs].flat(Infinity).map((glob) => picomatch(glob, { dot: true }, true))
      const includes = matchers.filter((matcher) => !matcher.state.negated)
      const excludes = matchers.filter((matcher) => matcher.state.negated)
      const isMatch = (file) =>
        includes.some((matcher) => matcher(file)) && !excludes.some((matcher) => !matcher(file))
      return [name, isMatch]
    },
  ),
)

/** The filters ci.yml and codeql.yml read. */
const AREAS = [
  'core',
  'structure',
  'protocol',
  'sdk_go',
  'shared_go',
  'desktop',
  'mobile',
  'ui',
  'desktop_fe',
  'mobile_fe',
  'mobile_ios',
  'plugins_all',
  'plugin_files',
  'plugin_stories',
  'plugin_tools',
  'plugins_core',
  'docs',
  'references',
  'code',
  'legal',
  'narrative',
  'go',
  'js',
  'workflows',
  'staging',
  'mutation_tool',
]

/** The areas the files make true. */
const getAreas = (...files) => AREAS.filter((area) => files.some((file) => filters[area](file)))

describe('the filters of the changed areas', () => {
  it('defines every area the workflows read', () => {
    assert.deepEqual(
      AREAS.filter((area) => !filters[area]),
      [],
    )
  })

  it('runs every area except the plugin list for a change to the CI router', () => {
    const all = AREAS.filter((area) => area !== 'plugin_files')
    assert.deepEqual(getAreas('Makefile'), all)
    assert.deepEqual(getAreas('.github/filters.yml'), all)
    assert.deepEqual(getAreas('.github/workflows/ci.yml'), all)
  })

  it('scopes workflow, action, lock file and config changes to the areas that use them', () => {
    assert.deepEqual(getAreas('.github/workflows/go.yml'), [
      'core',
      'structure',
      'protocol',
      'sdk_go',
      'shared_go',
      'desktop',
      'mobile',
      'plugins_core',
      'workflows',
    ])
    assert.deepEqual(getAreas('.github/actions/build-ui/action.yml'), [
      'ui',
      'desktop_fe',
      'mobile_fe',
      'plugins_all',
      'plugin_stories',
      'workflows',
    ])
    assert.deepEqual(getAreas('go.work'), [
      'core',
      'structure',
      'protocol',
      'sdk_go',
      'shared_go',
      'desktop',
      'mobile',
      'plugins_all',
      'plugins_core',
      'code',
      'go',
    ])
    assert.deepEqual(getAreas('tsconfig.base.json'), [
      'structure',
      'ui',
      'desktop_fe',
      'mobile_fe',
      'plugins_all',
      'plugin_stories',
      'docs',
      'code',
      'js',
    ])
    const lockAreas = getAreas('package-lock.json')
    for (const area of ['ui', 'desktop_fe', 'mobile_fe', 'plugins_all', 'plugin_stories', 'core', 'protocol']) {
      assert.ok(lockAreas.includes(area), area)
    }
    for (const area of ['sdk_go', 'desktop', 'mobile', 'go', 'staging', 'mutation_tool']) {
      assert.ok(!lockAreas.includes(area), area)
    }
  })

  it('runs only the narrative check for documentation', () => {
    assert.deepEqual(getAreas('docs/plan.md', 'libs/core/kernel/README.md'), ['narrative'])
  })

  it('runs the Go structure checks and not the core for a change to the plugin guide', () => {
    const areas = getAreas('docs/plugins/README.md')
    assert.ok(areas.includes('structure'))
    for (const area of ['core', 'code', 'plugins_all', 'go']) assert.ok(!areas.includes(area), area)
  })

  it('runs no Go structure check for a Markdown file no check names', () => {
    for (const file of [
      '.github/actions/setup-go/README.md',
      'apps/desktop/README.md',
      'libs/core/kernel/README.md',
      'plugins/readers-pdf/README.md',
      'tests/vault/Note.md',
      'tools/checks/README.md',
      'docs/plugins/registry.md',
    ]) {
      assert.ok(!filters.structure(file), file)
    }
  })

  it('lists a plugin for a change inside it and runs no Go module', () => {
    const areas = getAreas('plugins/readers-pdf/frontend/View.vue')
    for (const area of ['plugin_files', 'plugin_stories', 'references', 'docs', 'js', 'code'])
      assert.ok(areas.includes(area), area)
    for (const area of ['plugins_all', 'core', 'desktop', 'go']) assert.ok(!areas.includes(area), area)
    assert.ok(!getAreas('plugins/engines-transcription/backend/main.go').includes('plugin_stories'))
  })

  it('runs the Go structure checks and not the core for a change to a plugin backend', () => {
    const areas = getAreas('plugins/engines-transcription/backend/main.go')
    for (const area of ['structure', 'plugin_files', 'go']) assert.ok(areas.includes(area), area)
    for (const area of ['core', 'plugins_all']) assert.ok(!areas.includes(area), area)
    assert.ok(!getAreas('plugins/engines-transcription/backend/README.md').includes('structure'))
  })

  it('runs the core and the manual for a changed manifest', () => {
    const areas = getAreas('plugins/views-file-tree/manifest.json')
    assert.ok(areas.includes('core'))
    assert.ok(areas.includes('docs'))
  })

  it('runs every plugin for a change to the golden plugin template', () => {
    const areas = getAreas('plugins/.example/Makefile')
    assert.ok(areas.includes('plugins_all'))
    assert.ok(!areas.includes('plugin_files'))
  })

  it('runs the plugins for a change to the workflow that builds the native libraries', () => {
    assert.ok(getAreas('.github/workflows/plugin-native.yml').includes('plugins_all'))
  })

  it('runs what reads the Go SDK and not the window frontend', () => {
    const areas = getAreas('libs/plugin/sdk-go/host/store.go')
    assert.ok(areas.includes('sdk_go'))
    assert.ok(areas.includes('plugins_all'))
    assert.ok(!areas.includes('desktop_fe'))
    assert.ok(!areas.includes('plugin_stories'))
  })

  it('runs the shared libraries and every plugin for a change to a shared library', () => {
    const areas = getAreas('libs/shared/tokenizer/tokenizer.go')
    assert.ok(areas.includes('shared_go'))
    assert.ok(areas.includes('plugins_all'))
    for (const area of ['core', 'sdk_go', 'desktop']) assert.ok(!areas.includes(area), area)
  })

  it('runs the modules that build on pathscope for a change to it', () => {
    const areas = getAreas('libs/shared/pathscope/pathscope.go')
    for (const area of ['shared_go', 'plugins_all', 'core', 'sdk_go', 'desktop', 'mobile']) assert.ok(areas.includes(area), area)
  })

  it('runs the core for every change to a shared library that Core Tests tests', () => {
    const go = load(readFileSync(new URL('../workflows/go.yml', import.meta.url), 'utf8'))
    const modules = go.env.CORE_SHARED_MODULES.split(' ')
    assert.notDeepEqual(modules, [])
    const seen = new Set()
    const listModules = (module) => {
      if (seen.has(module)) return
      seen.add(module)
      const goMod = readFileSync(new URL(`../../${module}/go.mod`, import.meta.url), 'utf8')
      for (const [, name] of goMod.matchAll(/^\s*github\.com\/jiva-studio\/numen\/(\S+) v/gm)) listModules(name)
    }
    modules.forEach(listModules)
    for (const module of seen) {
      for (const file of ['package.go', 'package_test.go', 'testdata/data.json', 'go.mod', 'go.sum']) {
        assert.ok(filters.core(`${module}/${file}`), `${module}/${file}`)
      }
    }
    for (const file of ['go.work', '.golangci.yml', '.github/workflows/go.yml', '.github/actions/setup-go/action.yml']) {
      assert.ok(filters.core(file) && filters.shared_go(file), file)
    }
  })

  it('lints the shared libraries for a change to the modules that raise their dependencies', () => {
    for (const file of ['libs/core/kernel/go.mod', 'libs/core/platform/go.mod', 'libs/plugin/catalog/go.mod', 'tools/epochkey/go.mod']) {
      assert.ok(getAreas(file).includes('shared_go'), file)
    }
  })

  it('runs the Go modules that build on the core and no frontend for a change to the core', () => {
    assert.deepEqual(getAreas('libs/core/kernel/usecase/search/search.go'), [
      'core',
      'structure',
      'desktop',
      'mobile',
      'plugins_core',
      'code',
      'narrative',
      'go',
    ])
  })

  it('runs the plugins in the core for a change to a plugin backend, the plugin SDK, the core or the command line', () => {
    for (const file of [
      'plugins/agents-tools-vault/backend/main.go',
      'plugins/agents-tools-vault/manifest.json',
      'plugins/agents-tools-vault/Makefile',
      'libs/plugin/sdk-go/host/store.go',
      'libs/core/kernel/usecase/search/search.go',
      'apps/cli/cmd/numen/main.go',
      'tests/plugins/serve_test.go',
    ]) {
      assert.ok(getAreas(file).includes('plugins_core'), file)
    }
    for (const file of ['plugins/readers-pdf/frontend/View.vue', 'plugins/agents-tools-vault/README.md', 'apps/desktop/notes/app/app.go']) {
      assert.ok(!getAreas(file).includes('plugins_core'), file)
    }
  })

  it('runs every Go module, every frontend and every plugin for a change to the protocol', () => {
    const areas = getAreas('libs/shared/protocol/numen/v1/manifest.proto')
    for (const area of ['protocol', 'core', 'desktop', 'mobile', 'sdk_go', 'desktop_fe', 'mobile_fe', 'plugins_all']) {
      assert.ok(areas.includes(area), area)
    }
    assert.ok(!areas.includes('ui'))
  })

  it('runs the frontends that build on the components', () => {
    const areas = getAreas('libs/ui/components/src/Button.vue')
    for (const area of ['ui', 'desktop_fe', 'mobile_fe', 'references', 'plugin_stories', 'plugins_all']) {
      assert.ok(areas.includes(area), area)
    }
    assert.ok(!areas.includes('core'))
  })

  it('runs the window frontend and the manual for a change to the editor', () => {
    const areas = getAreas('apps/desktop/notes/ui/src/app/App.vue')
    for (const area of ['desktop_fe', 'docs', 'references']) assert.ok(areas.includes(area), area)
    for (const area of ['desktop', 'ui', 'plugins_all']) assert.ok(!areas.includes(area), area)
  })

  it('lints the end-to-end package for a change to its tests', () => {
    assert.ok(getAreas('tests/e2e/desktop/tests/plugins/system/startup.spec.ts').includes('desktop_fe'))
    assert.ok(getAreas('tests/e2e/cli/plugin-commands.sh').includes('desktop'))
  })

  it('runs the Go part of the desktop area for a change to the command line', () => {
    const areas = getAreas('apps/cli/cmd/numen/main.go')
    for (const area of ['desktop', 'structure', 'go']) assert.ok(areas.includes(area), area)
    for (const area of ['desktop_fe', 'mobile']) assert.ok(!areas.includes(area), area)
  })

  it('splits the mobile module into its Go binding and its screens', () => {
    assert.deepEqual(getAreas('apps/mobile/notes/core/mobile.go'), ['structure', 'mobile', 'mobile_ios', 'code', 'narrative', 'go'])
    assert.ok(getAreas('libs/core/kernel/adapter/keychain/keychain.go').includes('structure'))
    assert.ok(getAreas('apps/mobile/notes/ui/src/App.vue').includes('mobile_fe'))
    assert.ok(!getAreas('apps/mobile/notes/ui/src/App.vue').includes('mobile'))
  })

  it('builds the iOS app for a change to the app itself', () => {
    for (const file of [
      'apps/mobile/notes/ios/App/App.xcodeproj/project.pbxproj',
      'apps/mobile/notes/ios/App/AppUITests/LaunchTests.swift',
      'apps/mobile/notes/Makefile',
      'apps/mobile/notes/core/mobile.go',
      'apps/mobile/notes/go.mod',
      'apps/mobile/notes/ui/capacitor.config.ts',
      'apps/mobile/notes/ui/package.json',
      'plugins/engines-speech/native/build.sh',
      '.github/workflows/notes-ios.yml',
    ]) {
      assert.ok(getAreas(file).includes('mobile_ios'), file)
    }
  })

  it('leaves the iOS app to the nightly for a change to what it shares with other apps', () => {
    for (const file of [
      'apps/mobile/notes/README.md',
      'apps/mobile/notes/android/app/build.gradle',
      'apps/mobile/notes/core/mobile_test.go',
      'apps/mobile/notes/fastlane/Fastfile',
      'apps/mobile/notes/ui/src/app/App.vue',
      'apps/desktop/notes/app/app.go',
      'go.work',
      'libs/core/kernel/usecase/search/search.go',
      'libs/ui/mobile/src/index.ts',
      'plugins/numen-sync/backend/service/service.go',
      'tsconfig.base.json',
    ]) {
      assert.ok(!getAreas(file).includes('mobile_ios'), file)
    }
  })

  it('runs the mobile module for a change to each plugin it requires', () => {
    const mobileGoMod = readFileSync(new URL('../../apps/mobile/notes/go.mod', import.meta.url), 'utf8')
    const plugins = [...mobileGoMod.matchAll(/^\s*github\.com\/jiva-studio\/numen\/plugins\/([\w-]+) v/gm)].map((match) => match[1])
    assert.notDeepEqual(plugins, [])
    for (const plugin of plugins) {
      for (const file of ['manifest.go', 'manifest.json', 'go.mod', 'backend/service/service.go']) {
        assert.ok(filters.mobile(`plugins/${plugin}/${file}`), `${plugin}/${file}`)
      }
    }
  })

  it('tests the area filters for a change to the plugins the mobile module requires', () => {
    assert.ok(getAreas('apps/mobile/notes/go.mod').includes('workflows'))
  })

  it('runs the structure checks for every path of a go-tagged check in rules.json, Markdown where the path names it', () => {
    const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
    const tracked = execFileSync('git', ['ls-files'], { cwd: repoRoot, encoding: 'utf8', maxBuffer: 1 << 28 })
      .split('\n')
      .filter(Boolean)
    const { checks } = JSON.parse(readFileSync(new URL('../../tools/checks/rules.json', import.meta.url), 'utf8'))
    const goChecks = checks.filter((entry) => entry.tags.includes('go'))
    assert.ok(goChecks.length > 0)
    const missed = []
    for (const entry of goChecks) {
      for (const pattern of entry.paths) {
        const regex = getPathPattern(pattern)
        const files = tracked.filter((file) => (!file.endsWith('.md') || pattern.endsWith('.md')) && regex.test(file))
        assert.ok(files.length > 0, `${entry.name} (${pattern}) matches no tracked file besides Markdown it does not name`)
        for (const file of files) {
          if (!filters.structure(file)) missed.push(`${entry.name} (${pattern}): ${file}`)
        }
      }
    }
    assert.deepEqual(missed, [])
    for (const runnerFile of [
      'tools/checks/run.mjs',
      'tools/checks/rules.json',
      'tools/checks/lib/changed.mjs',
      'tools/checks/structure/go/layers/check_test.go',
    ]) {
      assert.ok(filters.structure(runnerFile), runnerFile)
    }
    for (const glob of [rawFilters.structure].flat(Infinity)) {
      assert.doesNotMatch(glob, /[{}]/, `structure glob uses braces: ${glob}`)
    }
    assert.ok(filters.workflows('tools/checks/rules.json'))
    assert.ok(filters.workflows('tools/checks/lib/changed.mjs'))
  })

  it('runs the workflow checks alone for a workflow that is not CI', () => {
    assert.deepEqual(getAreas('.github/workflows/release.yml'), ['workflows'])
  })

  it('tests the script of the sync stand for a change to it', () => {
    assert.ok(getAreas('tests/server/stack.sh').includes('workflows'))
  })

  it('runs the mutation tool tests for a change to the tool', () => {
    assert.ok(getAreas('tools/ci-mutation/shards.mjs').includes('mutation_tool'))
  })

  it('leaves the landing page to its own workflow', () => {
    assert.deepEqual(getAreas('apps/landing/src/pages/index.astro'), [])
  })

  it('runs the legal-pages check for a change under legal/', () => {
    assert.deepEqual(getAreas('legal/privacy.md'), ['legal', 'narrative'])
    assert.ok(getAreas('plugins/numen-sync/manifest.json').includes('legal'))
  })

  it('marks every area wired in ci.yml', () => {
    const ci = load(readFileSync(new URL('../workflows/ci.yml', import.meta.url), 'utf8'))
    const wired = []
    for (const job of Object.values(ci.jobs)) {
      if (!job.uses?.startsWith('./')) continue
      for (const value of Object.values(job.with ?? {})) {
        const match = String(value).match(/outputs\.areas\)\.([a-z0-9_]+)|outputs\.(plugin_dirs|e2e)\b/)
        if (match) wired.push(match[1] ?? match[2])
      }
    }
    const markSteps = ci.jobs.mark.steps
    const keysStep = markSteps.find((step) => step.id === 'keys')
    const markedEnv = keysStep.env.AREAS.trim().split(/\s+/)
    const savedSteps = markSteps
      .filter((step) => step.uses?.startsWith('actions/cache/save@'))
      .map((step) => {
        const keyMatch = String(step.with?.key ?? '').match(/steps\.keys\.outputs\.([a-z0-9_]+)/)
        assert.ok(keyMatch, `cache save step has no area key: ${JSON.stringify(step)}`)
        const area = keyMatch[1]
        assert.equal(step.if, `steps.keys.outputs.${area} != ''`)
        return area
      })
    assert.deepEqual([...markedEnv].sort(), [...wired].sort())
    assert.deepEqual([...savedSteps].sort(), [...wired].sort())
  })
})
