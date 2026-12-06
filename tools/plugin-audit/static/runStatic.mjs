/**
 * Orchestrates Layer 1 static analysis across a plugin directory.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { detectBehavioralShift } from './behavioral.mjs'
import { scanGoMod, scanPackageLock } from './dependencies.mjs'
import { scanEntropy } from './entropy.mjs'
import { scanFrontend } from './frontend.mjs'
import { scanGoSignals } from './go-signals.mjs'
import { scanUnicode } from './unicode.mjs'

const TEXT_EXTENSIONS = /\.(?:go|[cm]?[jt]sx?|vue|json|md|ya?ml|toml|css|html|sh|sql|mod)$/i
const FRONTEND_EXTENSIONS = /\.(?:[cm]?[jt]sx?|vue)$/i
const TEST_FILE = /_test\.go$/i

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
 * Runs all Layer 1 static scanners on the files `files` of `dir`.
 *
 * @param {object} options
 * @param {string} options.dir - plugin directory
 * @param {string[]} options.files - the files of the revision, by path from `dir`
 * @param {{ isNetworked?: boolean, hosts?: string[] }} [options.network] - network signals from registry/source
 * @param {{ isNetworked?: boolean, hosts?: string[], hasExec?: boolean, dependencies?: string[] } | null} [options.previousSignals]
 * @param {(dir: string, files: string[]) => ReturnType<typeof scanGoSignals>} [options.goScanner]
 * @returns {{ findings: object[], riskyFiles: string[], signals: { isNetworked: boolean, hosts: string[], hasExec: boolean, dependencies: string[] } }}
 */
export function runStatic({
  dir,
  files,
  network = { isNetworked: false, hosts: [] },
  previousSignals = null,
  goScanner = scanGoSignals,
}) {
  const findings = []
  const riskyFiles = new Set()
  const goFiles = files.filter((rel) => rel.endsWith('.go') && !TEST_FILE.test(rel))

  for (const rel of files) {
    if (TEST_FILE.test(rel)) continue
    if (!TEXT_EXTENSIONS.test(rel)) continue

    const text = readFileSync(join(dir, rel), 'utf8')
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
  if (goFiles.length > 0) {
    const goResult = goScanner(dir, goFiles)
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
