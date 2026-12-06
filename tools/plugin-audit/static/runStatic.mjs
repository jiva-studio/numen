/**
 * Orchestrates Layer 1 static analysis across a plugin directory.
 */
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { detectBehavioralShift } from './behavioral.mjs'
import { scanGoMod, scanPackageLock } from './dependencies.mjs'
import { scanEntropy } from './entropy.mjs'
import { scanFrontend } from './frontend.mjs'
import { scanGoSignals } from './go-signals.mjs'
import { scanUnicode } from './unicode.mjs'

const IGNORED_DIRS = new Set(['.git', 'node_modules', 'dist', 'build', 'vendor', 'coverage'])
const TEXT_EXTENSIONS = /\.(?:go|[cm]?[jt]sx?|vue|json|md|ya?ml|toml|css|html|sh|sql|mod)$/i
const FRONTEND_EXTENSIONS = /\.(?:[cm]?[jt]sx?|vue)$/i
const TEST_FILE = /(?:_test\.go|\.(?:test|spec|stories)\.[cm]?[jt]sx?)$/i

const listPluginFiles = (root, current = root, out = []) => {
  for (const entry of readdirSync(current, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (!IGNORED_DIRS.has(entry.name)) listPluginFiles(root, join(current, entry.name), out)
      continue
    }
    if (!entry.isFile()) continue
    const abs = join(current, entry.name)
    const rel = relative(root, abs).split(sep).join('/')
    out.push({ abs, rel })
  }
  return out
}

const collectDependencyNames = (dir) => {
  const names = new Set()
  const pkgPath = join(dir, 'package.json')
  if (existsSync(pkgPath)) {
    try {
      const pkg = JSON.parse(readFileSync(pkgPath, 'utf8'))
      for (const name of Object.keys(pkg.dependencies ?? {})) names.add(`npm:${name}`)
    } catch {
      // ignore malformed package.json
    }
  }
  const goModPath = join(dir, 'go.mod')
  if (existsSync(goModPath)) {
    const text = readFileSync(goModPath, 'utf8')
    for (const line of text.split('\n')) {
      const match = /^\s*(?:require\s+)?([a-z0-9.-]+\/[^\s]+)\s+v[^\s]+/i.exec(line)
      if (match) names.add(`go:${match[1]}`)
    }
  }
  return [...names].sort()
}

/**
 * Runs all Layer 1 static scanners on `dir`.
 *
 * @param {object} options
 * @param {string} options.dir - plugin directory
 * @param {{ isNetworked?: boolean, hosts?: string[] }} [options.network] - network signals from registry/source
 * @param {{ isNetworked?: boolean, hosts?: string[], hasExec?: boolean, dependencies?: string[] } | null} [options.previousSignals]
 * @param {(dir: string) => ReturnType<typeof scanGoSignals>} [options.goScanner]
 * @returns {{ findings: object[], riskyFiles: string[], signals: { isNetworked: boolean, hosts: string[], hasExec: boolean, dependencies: string[] } }}
 */
export function runStatic({
  dir,
  network = { isNetworked: false, hosts: [] },
  previousSignals = null,
  goScanner = scanGoSignals,
}) {
  const findings = []
  const riskyFiles = new Set()
  const files = listPluginFiles(dir)
  let hasGoFiles = false

  for (const { abs, rel } of files) {
    if (rel.endsWith('.go') && !rel.endsWith('_test.go')) hasGoFiles = true
    if (TEST_FILE.test(rel)) continue
    if (!TEXT_EXTENSIONS.test(rel)) continue

    const text = readFileSync(abs, 'utf8')
    const fileFindings = [
      ...scanUnicode(rel, text),
      ...scanEntropy(rel, text),
      ...(FRONTEND_EXTENSIONS.test(rel) ? scanFrontend(rel, text) : []),
      ...(rel.endsWith('go.mod') ? scanGoMod(rel, text) : []),
      ...(rel.endsWith('package-lock.json') ? scanPackageLock(rel, text) : []),
    ]
    if (fileFindings.length > 0) {
      riskyFiles.add(rel)
      findings.push(...fileFindings)
    }
  }

  let hasExec = false
  if (hasGoFiles) {
    const goResult = goScanner(dir)
    hasExec = goResult.hasExec
    for (const file of goResult.riskyFiles) riskyFiles.add(file)
    findings.push(...goResult.findings)
  }

  const signals = {
    isNetworked: Boolean(network?.isNetworked),
    hosts: [...(network?.hosts ?? [])].sort(),
    hasExec,
    dependencies: collectDependencyNames(dir),
  }

  const behavioralFindings = detectBehavioralShift(signals, previousSignals)
  findings.push(...behavioralFindings)

  return {
    findings,
    riskyFiles: [...riskyFiles].sort(),
    signals,
  }
}
