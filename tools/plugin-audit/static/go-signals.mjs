/**
 * Runs `tools/plugin-registry/gosource --audit` on the Go files of a plugin and maps Go AST
 * signals into structured audit findings.
 */
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runTool } from '../../shared/tools.mjs'

const GOSOURCE_DIR = fileURLToPath(new URL('../../plugin-registry/gosource/', import.meta.url))
const MAX_BUFFER = 64 * 1024 * 1024

const SIGNAL_SEVERITY = {
  exec: 'warning',
  fs_delete: 'warning',
  unsafe: 'warning',
  binary_embed: 'critical',
  init_side_effect: 'critical',
}

const SIGNAL_RULE = {
  exec: 'go-exec',
  fs_delete: 'go-remove-all',
  unsafe: 'go-unsafe',
  binary_embed: 'go-binary-embed',
  init_side_effect: 'go-init-side-effect',
}

const formatSignalMessage = (signal) => {
  switch (signal.kind) {
    case 'exec':
      return `Executes external process via ${signal.name}.`
    case 'fs_delete':
      return `Recursively deletes files via ${signal.name}.`
    case 'unsafe':
      return 'Imports the unsafe package.'
    case 'binary_embed':
      return `Embeds non-text asset via //go:embed (${signal.detail}).`
    case 'init_side_effect':
      return `Performs ${signal.detail} (${signal.name}).`
    default:
      return `${signal.name}${signal.detail ? `: ${signal.detail}` : ''}`
  }
}

/**
 * Runs `gosource --audit` on the Go files `files` of `dir` and returns findings and whether any
 * exec call was found.
 *
 * @param {string} dir - plugin root directory
 * @param {string[]} files - Go files by path from `dir`
 * @returns {{ findings: { severity: 'critical' | 'warning', layer: 'static', rule: string, file: string, line: number, message: string }[], hasExec: boolean, riskyFiles: string[] }}
 */
export function scanGoSignals(dir, files) {
  const result = runTool('go', ['run', '.', '--audit'], {
    cwd: GOSOURCE_DIR,
    input: files.map((file) => `${join(dir, file)}\n`).join(''),
    env: { ...process.env, GOWORK: 'off' },
    encoding: 'utf8',
    maxBuffer: MAX_BUFFER,
  })
  if (result.error) throw result.error
  if (result.status !== 0) {
    throw new Error(`tools/plugin-registry/gosource --audit failed: ${result.stderr}`)
  }

  const parsed = JSON.parse(result.stdout || '{}')
  const findings = []
  const riskyFiles = new Set()
  let hasExec = false

  for (const [absPath, entry] of Object.entries(parsed)) {
    const relPath = relative(dir, absPath).split(sep).join('/')
    for (const signal of entry.signals ?? []) {
      if (
        signal.kind === 'exec' ||
        (signal.kind === 'init_side_effect' && signal.detail === 'exec in init()')
      ) {
        hasExec = true
      }
      riskyFiles.add(relPath)
      findings.push({
        severity: SIGNAL_SEVERITY[signal.kind] ?? 'warning',
        layer: 'static',
        rule: SIGNAL_RULE[signal.kind] ?? `go-${signal.kind}`,
        file: relPath,
        line: signal.line,
        message: formatSignalMessage(signal),
      })
    }
  }

  return { findings, hasExec, riskyFiles: [...riskyFiles].sort() }
}
