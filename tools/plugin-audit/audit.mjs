#!/usr/bin/env node
/**
 * Autonomous two-layer plugin security auditor CLI.
 *
 * Usage:
 *   node tools/plugin-audit/audit.mjs --out <dir> [--registry <latest.json>]
 *                                     [--audits <audits.json>] [--catalog-dir <dir>]
 *                                     [--plugin <id>]
 *
 * Outputs:
 *   <out>/catalog/<plugin-id>/audit.json   updated per-plugin audit histories
 *   <out>/registry/audits.json             combined summary index for plugin-registry
 */
import { appendFileSync, existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runTool } from '../shared/tools.mjs'
import {
  buildAuditSummary,
  prependAuditRecord,
  readPluginHistory,
  writeAuditsIndex,
  writePluginHistory,
} from './history.mjs'
import { getPromptConfig } from './llm/prompt.mjs'
import { createLlmProvider } from './llm/provider.mjs'
import { runLlm } from './llm/runLlm.mjs'
import { decideAuditMode } from './policy.mjs'
import { runStatic } from './static/runStatic.mjs'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))
const IGNORED_DIRS = new Set(['.git', 'node_modules', 'dist', 'build', 'vendor', 'coverage'])
const SOURCE_EXTENSIONS = /\.(?:go|[cm]?[jt]sx?|vue|json|mod)$/i
const TEST_FILE = /(?:_test\.go|\.(?:test|spec|stories)\.[cm]?[jt]sx?)$/i

const readOption = (args, name, fallback = null) =>
  args.includes(name) ? args[args.indexOf(name) + 1] : fallback

const readGitCommit = (root, relPath) => {
  const result = runTool('git', ['-C', root, 'log', '-n', '1', '--format=%H', '--', relPath], {
    encoding: 'utf8',
  })
  return result.status === 0 ? result.stdout.trim() : ''
}

const listChangedFilesBetween = (root, fromCommit, toCommit, relPath) => {
  if (!fromCommit || !toCommit) return []
  const result = runTool(
    'git',
    ['-C', root, 'diff', '--name-only', `${fromCommit}..${toCommit}`, '--', relPath],
    { encoding: 'utf8' },
  )
  if (result.status !== 0) return []
  return result.stdout
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((file) => (file.startsWith(`${relPath}/`) ? file.slice(relPath.length + 1) : file))
}

const readSourceFiles = (dir, onlyRelPaths = null) => {
  const allow = onlyRelPaths ? new Set(onlyRelPaths) : null
  const out = []
  const walk = (current) => {
    for (const entry of readdirSync(current, { withFileTypes: true })) {
      if (entry.isDirectory()) {
        if (!IGNORED_DIRS.has(entry.name)) walk(join(current, entry.name))
        continue
      }
      if (!entry.isFile()) continue
      const abs = join(current, entry.name)
      const rel = relative(dir, abs).split(sep).join('/')
      if (TEST_FILE.test(rel) || !SOURCE_EXTENSIONS.test(rel)) continue
      if (allow && !allow.has(rel)) continue
      out.push({ path: rel, content: readFileSync(abs, 'utf8') })
    }
  }
  walk(dir)
  return out
}

const readPluginNetwork = (plugin) => {
  const check = (plugin.checks ?? []).find((one) => one.id === 'network')
  if (!check) return { isNetworked: false, hosts: [] }
  const isNetworked = check.detail.startsWith('Yes')
  const hostLine = check.detail.split('\n').find((line) => line.startsWith('Hosts in the code: '))
  const hosts = hostLine
    ? hostLine.replace('Hosts in the code: ', '').replace(/\.$/, '').split(', ').filter(Boolean)
    : []
  return { isNetworked, hosts }
}

/**
 * Audits one plugin directory and returns the new record if audited, or null when skipped.
 */
export async function auditPlugin({
  plugin,
  dir,
  commit,
  changedFiles = [],
  history,
  provider,
  promptConfig = getPromptConfig(),
  now = new Date().toISOString(),
}) {
  const network = readPluginNetwork(plugin)
  const permissions = (plugin.permissions ?? []).map((p) => (typeof p === 'string' ? p : p.id))
  const decision = decideAuditMode({
    commit,
    promptVersion: promptConfig.promptVersion,
    records: history.records,
    changedFiles,
    permissions,
    previousPermissions: history.records[0]?.permissions,
    network,
  })

  if (decision.mode === 'skip') {
    return { skipped: true, decision, record: null }
  }

  const previousSignals = history.records[0]?.signals ?? null
  const staticResult = runStatic({ dir, network, previousSignals })
  const isAgentProvider = provider?.kind === 'agent'
  const llmFiles =
    !isAgentProvider && decision.mode === 'diff' && changedFiles.length > 0
      ? readSourceFiles(dir, changedFiles)
      : readSourceFiles(dir)

  const merged = await runLlm({
    pluginId: plugin.id,
    version: plugin.version,
    mode: decision.mode,
    staticResult,
    files: llmFiles,
    changedFiles,
    provider,
    promptConfig,
  })

  const record = {
    version: plugin.version,
    commit,
    auditedAt: now,
    status: merged.status,
    mode: decision.mode,
    promptVersion: merged.promptVersion,
    model: merged.model,
    summary: merged.summary,
    findings: merged.findings,
    signals: staticResult.signals,
    permissions,
  }

  return { skipped: false, decision, record }
}

const main = async () => {
  const args = process.argv.slice(2)
  const outDir = readOption(args, '--out')
  if (!outDir) {
    throw new Error(
      'usage: audit.mjs --out <dir> [--registry <latest.json>] [--audits <audits.json>] [--catalog-dir <dir>] [--plugin <id>]',
    )
  }

  const registryPath = readOption(args, '--registry')
  const auditsPath = readOption(args, '--audits')
  const catalogDir = readOption(args, '--catalog-dir')
  const onlyPlugin = readOption(args, '--plugin')

  const registry =
    registryPath && existsSync(registryPath)
      ? JSON.parse(readFileSync(registryPath, 'utf8'))
      : { plugins: [] }
  const existingAudits =
    auditsPath && existsSync(auditsPath)
      ? JSON.parse(readFileSync(auditsPath, 'utf8'))
      : { plugins: {} }

  const summariesById = { ...(existingAudits.plugins ?? {}) }
  const provider = createLlmProvider()
  const updatedPlugins = []

  for (const plugin of registry.plugins ?? []) {
    if (onlyPlugin && plugin.id !== onlyPlugin) continue
    if (plugin.source?.kind !== 'internal' || !plugin.source?.path) continue

    const dir = join(ROOT, plugin.source.path)
    if (!existsSync(dir)) continue

    const historyFile = catalogDir ? join(catalogDir, plugin.id, 'audit.json') : null
    const existingHistory = readPluginHistory(historyFile, plugin.id)
    if (existingHistory.records.length === 0 && summariesById[plugin.id]?.records) {
      existingHistory.records = summariesById[plugin.id].records
    }

    const commit = readGitCommit(ROOT, plugin.source.path)
    const previousCommit = existingHistory.records[0]?.commit ?? ''
    const changedFiles = listChangedFilesBetween(ROOT, previousCommit, commit, plugin.source.path)

    const { skipped, decision, record } = await auditPlugin({
      plugin,
      dir,
      commit,
      changedFiles,
      history: existingHistory,
      provider,
    })

    if (skipped) {
      console.log(`${plugin.id}: skipped (${decision.reason})`)
      continue
    }

    const updatedHistory = prependAuditRecord(existingHistory, record)
    writePluginHistory(outDir, updatedHistory)
    summariesById[plugin.id] = buildAuditSummary(updatedHistory)
    updatedPlugins.push(plugin.id)
    console.log(
      `${plugin.id}: ${record.status} (${decision.mode}, ${record.findings.length} finding(s))`,
    )
  }

  writeAuditsIndex(outDir, summariesById)
  if (process.env.GITHUB_OUTPUT) {
    appendFileSync(
      process.env.GITHUB_OUTPUT,
      `updated=${updatedPlugins.length > 0}\ncount=${updatedPlugins.length}\nplugins=${updatedPlugins.join(',')}\n`,
    )
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
