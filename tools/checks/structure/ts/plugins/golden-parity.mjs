import fs from 'node:fs'
import path from 'node:path'
import { isDeepStrictEqual } from 'node:util'
import { parse as parseYaml } from 'yaml'
import { listPluginNames } from '../../../../shared/manifests.mjs'
import { createDeterminismSelectors } from '../../../../lint-layers/base-eslint.mjs'
import { REPO_ROOT, failOnFindings, getModuleSpecifiers, readSource } from '../../../lib/graph.mjs'
import { SDK_GO_DIR } from './backend-layers.mjs'

/**
 * Golden Template & Config Drift Verification for Standalone Plugins.
 */
export function parseEnabledGoLinters(yamlText) {
  return [...(parseYaml(yamlText)?.linters?.enable ?? [])].sort((a, b) => a.localeCompare(b))
}

/** The linter settings the SDK sets for its own packages: its import rules and import aliases. */
const SDK_OWN_LINTER_SETTINGS = new Set(['depguard', 'importas'])

/**
 * Returns a finding for each linter whose settings in `yamlText` differ from those in `rootYamlText`,
 * leaving out the settings the SDK sets for its own packages.
 */
export function findGoLinterSettingsDrift(rootYamlText, yamlText, file) {
  const rootSettings = parseYaml(rootYamlText)?.linters?.settings ?? {}
  const settings = parseYaml(yamlText)?.linters?.settings ?? {}
  const names = [...new Set([...Object.keys(rootSettings), ...Object.keys(settings)])]
  return names
    .filter((name) => !SDK_OWN_LINTER_SETTINGS.has(name))
    .filter((name) => !isDeepStrictEqual(rootSettings[name], settings[name]))
    .sort((a, b) => a.localeCompare(b))
    .map((name) => ({
      file,
      line: 1,
      symbol: `settings of linter '${name}' differ from root .golangci.yml`,
    }))
}

/** Recursively lists sorted POSIX relative file paths under `dir`. */
function listRelativeFiles(dir, prefix = '') {
  const files = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name
    if (entry.isDirectory()) {
      files.push(...listRelativeFiles(path.join(dir, entry.name), rel))
    } else if (entry.isFile()) {
      files.push(rel)
    }
  }
  return files.sort((a, b) => a.localeCompare(b))
}

/** Compares two directories byte for byte, reporting missing, extra, and drifted files. */
export function compareDirectories(expectedDir, actualDir, expectedLabel, actualRel) {
  const found = []
  if (!fs.existsSync(actualDir) || !fs.statSync(actualDir).isDirectory()) {
    found.push({
      file: actualRel,
      line: 1,
      symbol: `missing directory (must match ${expectedLabel})`,
    })
    return found
  }
  const expectedFiles = listRelativeFiles(expectedDir)
  const actualFiles = listRelativeFiles(actualDir)
  const expectedSet = new Set(expectedFiles)
  const actualSet = new Set(actualFiles)
  for (const rel of expectedFiles) {
    if (!actualSet.has(rel)) {
      found.push({
        file: `${actualRel}/${rel}`,
        line: 1,
        symbol: `missing file (must match ${expectedLabel}/${rel})`,
      })
      continue
    }
    const expectedBytes = fs.readFileSync(path.join(expectedDir, rel))
    const actualBytes = fs.readFileSync(path.join(actualDir, rel))
    if (Buffer.compare(expectedBytes, actualBytes) !== 0) {
      found.push({
        file: `${actualRel}/${rel}`,
        line: 1,
        symbol: `drifted from ${expectedLabel}/${rel}`,
      })
    }
  }
  for (const rel of actualFiles) {
    if (!expectedSet.has(rel)) {
      found.push({
        file: `${actualRel}/${rel}`,
        line: 1,
        symbol: `extra file not in ${expectedLabel}`,
      })
    }
  }
  return found
}

function findPluginConfigDrift() {
  const found = []
  const exampleDir = path.join(REPO_ROOT, 'plugins/.example')
  const rootGolangci = path.join(REPO_ROOT, '.golangci.yml')
  const baseEslint = path.join(REPO_ROOT, 'tools/lint-layers/base-eslint.mjs')
  const exampleEslint = path.join(exampleDir, 'eslint.config.js')

  for (const dir of ['plugins/.example', SDK_GO_DIR]) {
    const golangci = path.join(REPO_ROOT, dir, '.golangci.yml')
    if (!fs.existsSync(rootGolangci) || !fs.existsSync(golangci)) continue
    const rootLinters = parseEnabledGoLinters(fs.readFileSync(rootGolangci, 'utf8'))
    const linters = parseEnabledGoLinters(fs.readFileSync(golangci, 'utf8'))
    for (const l of rootLinters) {
      if (!linters.includes(l)) {
        found.push({
          file: `${dir}/.golangci.yml`,
          line: 1,
          symbol: `missing linter '${l}' enabled in root .golangci.yml`,
        })
      }
    }
    for (const l of linters) {
      if (!rootLinters.includes(l)) {
        found.push({
          file: `${dir}/.golangci.yml`,
          line: 1,
          symbol: `extra linter '${l}' not in root .golangci.yml`,
        })
      }
    }
  }
  const sdkGolangci = path.join(REPO_ROOT, SDK_GO_DIR, '.golangci.yml')
  if (fs.existsSync(rootGolangci) && fs.existsSync(sdkGolangci)) {
    found.push(
      ...findGoLinterSettingsDrift(
        fs.readFileSync(rootGolangci, 'utf8'),
        fs.readFileSync(sdkGolangci, 'utf8'),
        `${SDK_GO_DIR}/.golangci.yml`,
      ),
    )
  }

  if (fs.existsSync(baseEslint) && fs.existsSync(exampleEslint)) {
    const exText = fs.readFileSync(exampleEslint, 'utf8')
    const literals = new Set(
      readSource('plugins/.example/eslint.config.js')?.literals.map((one) => one.value) ?? [],
    )
    const requiredSelectors = createDeterminismSelectors().map((one) => one.selector)
    for (const selector of [
      ...requiredSelectors,
      '**/lib/**/*.ts',
      '**/model/**/*.ts',
      '**/api/wire*',
    ]) {
      if (!literals.has(selector)) {
        found.push({
          file: 'plugins/.example/eslint.config.js',
          line: 1,
          symbol: `missing rule selector '${selector}' from base-eslint.mjs`,
        })
      }
    }
    const specifiers = getModuleSpecifiers(exampleEslint, exText)
    // A relative import names a file inside the configuration's directory, which every plugin copies with it.
    const exampleRoot = path.dirname(exampleEslint)
    const isWithinExample = (s) =>
      path.resolve(exampleRoot, s).startsWith(`${exampleRoot}${path.sep}`)
    if (
      specifiers.some((s) => (s.startsWith('.') && !isWithinExample(s)) || s.startsWith('@numen/'))
    ) {
      found.push({
        file: 'plugins/.example/eslint.config.js',
        line: 1,
        symbol:
          'plugins/.example/eslint.config.js must be 100% self-contained without ../ paths or SDK coupling',
      })
    }
  }

  const pluginsDir = path.join(REPO_ROOT, 'plugins')
  const pluginNames = listPluginNames(pluginsDir)
  const pluginCopies = [
    'plugins/.example',
    ...pluginNames
      .filter((name) => fs.existsSync(path.join(pluginsDir, name, 'go.mod')))
      .map((name) => `plugins/${name}`),
  ]
  // The SDK has a .golangci.yml of its own, whose linters and linter settings
  // findPluginConfigDrift compares with the root.
  const copiesByName = {
    '.golangci.yml': pluginCopies,
    '.golangci-structure.yml': [...pluginCopies, SDK_GO_DIR],
  }
  for (const [name, goConfigCopies] of Object.entries(copiesByName)) {
    const rootFile = path.join(REPO_ROOT, name)
    if (!fs.existsSync(rootFile)) {
      found.push({ file: name, line: 1, symbol: 'the root Go lint configuration is missing' })
      continue
    }
    const rootText = fs.readFileSync(rootFile, 'utf8')
    for (const dir of goConfigCopies) {
      const copy = path.join(REPO_ROOT, dir, name)
      if (!fs.existsSync(copy) || fs.readFileSync(copy, 'utf8') !== rootText) {
        found.push({
          file: `${dir}/${name}`,
          line: 1,
          symbol: `must be a byte-identical copy of the root ${name}`,
        })
      }
    }
  }

  for (const parentConfig of ['plugins/.golangci.yml', 'plugins/eslint.config.js']) {
    if (fs.existsSync(path.join(REPO_ROOT, parentConfig))) {
      found.push({
        file: parentConfig,
        line: 1,
        symbol:
          'shared parent config outside plugin directory (each plugin must carry its own copy of plugins/.example/)',
      })
    }
  }

  const rulesSource = path.join(REPO_ROOT, 'tools/lint-layers/numen-rules')
  const rulesGolden = path.join(exampleDir, 'numen-rules')
  found.push(
    ...compareDirectories(
      rulesSource,
      rulesGolden,
      'tools/lint-layers/numen-rules',
      'plugins/.example/numen-rules',
    ),
  )

  const checkGoldenFile = (plugin, fileName) => {
    const goldenPath = path.join(exampleDir, fileName)
    const targetPath = path.join(pluginsDir, plugin, fileName)
    const relTarget = `plugins/${plugin}/${fileName}`
    if (!fs.existsSync(goldenPath)) return
    if (!fs.existsSync(targetPath)) {
      found.push({
        file: relTarget,
        line: 1,
        symbol: `missing standalone config (must match plugins/.example/${fileName})`,
      })
      return
    }
    const goldenText = fs.readFileSync(goldenPath, 'utf8')
    const targetText = fs.readFileSync(targetPath, 'utf8')
    if (goldenText !== targetText) {
      found.push({
        file: relTarget,
        line: 1,
        symbol: `config drifted from golden template plugins/.example/${fileName}`,
      })
    }
  }

  for (const plugin of pluginNames) {
    const pDir = path.join(pluginsDir, plugin)
    checkGoldenFile(plugin, 'Makefile')
    if (fs.existsSync(path.join(pDir, 'go.mod'))) {
      checkGoldenFile(plugin, '.golangci.yml')
    }
    if (fs.existsSync(path.join(pDir, 'package.json'))) {
      checkGoldenFile(plugin, 'eslint.config.js')
      found.push(
        ...compareDirectories(
          rulesGolden,
          path.join(pDir, 'numen-rules'),
          'plugins/.example/numen-rules',
          `plugins/${plugin}/numen-rules`,
        ),
      )
      checkGoldenFile(plugin, 'tsconfig.json')
    }
  }

  return found
}

export function verifyPluginConfigGoldenParity() {
  failOnFindings(
    'Plugin configuration missing or drifted from golden template plugins/.example/',
    findPluginConfigDrift(),
  )
}
