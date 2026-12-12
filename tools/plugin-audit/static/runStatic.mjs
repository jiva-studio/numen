/**
 * Orchestrates Layer 1 static analysis across a plugin directory.
 */
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readTextFile } from '../files.mjs'
import { scanBinary } from './binary.mjs'
import { detectBehavioralShift } from './behavioral.mjs'
import { scanGoMod, scanPackageLock } from './dependencies.mjs'
import { scanEntropy } from './entropy.mjs'
import { scanFrontend } from './frontend.mjs'
import { scanGoSignals } from './go-signals.mjs'
import { scanInjection } from './injection.mjs'
import { scanUnicode } from './unicode.mjs'

/** The folders of the code that decides what Layer 1 finds, with the files of each that count. */
const SCANNER_SOURCES = [
  {
    dir: fileURLToPath(new URL('./', import.meta.url)),
    matches: (name) => name.endsWith('.mjs'),
  },
  {
    dir: fileURLToPath(new URL('../', import.meta.url)),
    matches: (name) => name === 'files.mjs' || name === 'vue.mjs',
  },
  {
    dir: fileURLToPath(new URL('../../plugin-registry/gosource/', import.meta.url)),
    matches: (name) => name === 'go.mod' || (name.endsWith('.go') && !name.endsWith('_test.go')),
  },
]

/**
 * The version of the Layer 1 scanners, a hash of their code. An audit record keeps it, so a
 * changed scanner reaches a plugin whose code did not change.
 */
export const SCANNER_VERSION = (() => {
  const hash = createHash('sha256')
  for (const { dir, matches } of SCANNER_SOURCES) {
    for (const name of readdirSync(dir).filter(matches).sort()) {
      hash.update(`${name}\0`).update(readFileSync(join(dir, name))).update('\0')
    }
  }
  return `s1-${hash.digest('hex').slice(0, 12)}`
})()

const FRONTEND_EXTENSIONS = /\.(?:[cm]?[jt]sx?|vue)$/i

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
  const goFiles = files.filter((rel) => rel.endsWith('.go'))

  for (const rel of files) {
    const text = readTextFile(dir, rel)
    if (text === null) {
      const binaryFindings = scanBinary(rel, readFileSync(join(dir, rel)))
      if (binaryFindings.length > 0) riskyFiles.add(rel)
      findings.push(...binaryFindings)
      continue
    }
    const fileFindings = [
      ...scanUnicode(rel, text),
      ...scanEntropy(rel, text),
      ...scanInjection(rel, text),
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
