#!/usr/bin/env node
/**
 * Autonomous two-layer plugin security auditor CLI. Audits every plugin folder of the checkout
 * under `plugins/`, reading its id, version, permissions and network use from the checkout.
 *
 * Usage:
 *   node tools/plugin-audit/audit.mjs --out <dir> [--audits <audits.json>]
 *                                     [--catalog-dir <dir>] [--plugin <id>]
 *
 * `--catalog-dir` holds the published `<plugin-id>/audit.json` histories; it is the only source
 * of a plugin's previous records.
 *
 * Outputs:
 *   <out>/catalog/<plugin-id>/audit.json   updated per-plugin audit histories
 *   <out>/registry/audits.json             combined summary index for plugin-registry
 *
 * Exits with code 1 after writing the outputs when the audit of any plugin failed.
 */
import { appendFileSync, existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { toJson } from '@bufbuild/protobuf'
import { ManifestSchema } from '../../libs/shared/protocol/src/numen/v1/manifest_pb.ts'
import { MANIFEST_FILE, listPluginNames, readManifestFile } from '../shared/manifests.mjs'
import { runTool } from '../shared/tools.mjs'
import { readNetworkUse } from '../plugin-registry/network.mjs'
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
const GO_TEST_FILE = /_test\.go$/i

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
      if (GO_TEST_FILE.test(rel) || !SOURCE_EXTENSIONS.test(rel)) continue
      if (allow && !allow.has(rel)) continue
      out.push({ path: rel, content: readFileSync(abs, 'utf8') })
    }
  }
  walk(dir)
  return out
}

/**
 * Reads the plugin of folder `folder` under `<root>/plugins` from the checkout: its id, version
 * and permissions from manifest.json, and its network use read the way the registry reads it.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the folder name under `plugins/`
 * @returns {{ id: string, version: string, path: string, dir: string, permissions: string[], network: { isNetworked: boolean, hosts: string[] } }}
 */
export function readInternalPlugin(root, folder) {
  const path = `plugins/${folder}`
  const dir = join(root, path)
  const { manifest } = readManifestFile(join(dir, MANIFEST_FILE))
  const json = toJson(ManifestSchema, manifest)
  const use = readNetworkUse(dir, json)
  return {
    id: json.id,
    version: json.version,
    path,
    dir,
    permissions: json.permissions ?? [],
    network: { isNetworked: use.isNetworked, hosts: use.hosts },
  }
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
  const latest = history.records[0]
  const staticResult = runStatic({
    dir,
    network: plugin.network,
    previousSignals: latest?.signals ?? null,
  })
  const decision = decideAuditMode({
    commit,
    promptVersion: promptConfig.promptVersion,
    model: provider?.model ?? null,
    records: history.records,
    changedFiles,
    permissions: plugin.permissions,
    network: plugin.network,
    signals: staticResult.signals,
  })

  if (decision.mode === 'skip') {
    return { skipped: true, decision, record: null }
  }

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
    permissions: plugin.permissions,
    ...(merged.coverage ? { coverage: merged.coverage, maxTurns: merged.maxTurns } : {}),
  }

  return { skipped: false, decision, record }
}

/**
 * Audits every plugin folder under `<root>/plugins` and writes the updated histories and the
 * summary index to `outDir`. A plugin whose audit throws gets no record, so the next run audits
 * it again; the others are still audited and written.
 *
 * @param {object} options
 * @param {string} options.root - the repository root
 * @param {string} options.outDir
 * @param {{ plugins?: Record<string, object> }} [options.existingAudits] - the published index
 * @param {string | null} [options.catalogDir] - the published per-plugin histories
 * @param {string | null} [options.onlyPlugin] - the id of the one plugin to audit
 * @param {object | null} [options.provider]
 * @param {{ systemPrompt: string, promptVersion: string }} [options.promptConfig]
 * @returns {Promise<{ updatedPlugins: string[], failedPlugins: string[] }>}
 */
export async function auditPlugins({
  root,
  outDir,
  existingAudits = { plugins: {} },
  catalogDir = null,
  onlyPlugin = null,
  provider = null,
  promptConfig = getPromptConfig(),
}) {
  const summariesById = { ...(existingAudits.plugins ?? {}) }
  const updatedPlugins = []
  const failedPlugins = []

  for (const folder of listPluginNames(join(root, 'plugins'))) {
    let label = folder
    try {
      const plugin = readInternalPlugin(root, folder)
      label = plugin.id
      if (onlyPlugin && plugin.id !== onlyPlugin) continue

      const historyFile = catalogDir ? join(catalogDir, plugin.id, 'audit.json') : null
      const history = readPluginHistory(historyFile, plugin.id)
      const commit = readGitCommit(root, plugin.path)
      const previousCommit = history.records[0]?.commit ?? ''
      const changedFiles = listChangedFilesBetween(root, previousCommit, commit, plugin.path)

      const { skipped, decision, record } = await auditPlugin({
        plugin,
        dir: plugin.dir,
        commit,
        changedFiles,
        history,
        provider,
        promptConfig,
      })

      if (skipped) {
        if (history.records.length > 0) summariesById[plugin.id] = buildAuditSummary(history)
        console.log(`${plugin.id}: skipped (${decision.reason})`)
        continue
      }

      const updatedHistory = prependAuditRecord(history, record)
      writePluginHistory(outDir, updatedHistory)
      summariesById[plugin.id] = buildAuditSummary(updatedHistory)
      updatedPlugins.push(plugin.id)
      console.log(
        `${plugin.id}: ${record.status} (${decision.mode}, ${record.findings.length} finding(s))`,
      )
    } catch (error) {
      failedPlugins.push(label)
      console.error(`${label}: audit failed: ${error.stack ?? error.message}`)
    }
  }

  writeAuditsIndex(outDir, summariesById)
  return { updatedPlugins, failedPlugins }
}

const main = async () => {
  const args = process.argv.slice(2)
  const outDir = readOption(args, '--out')
  if (!outDir) {
    throw new Error(
      'usage: audit.mjs --out <dir> [--audits <audits.json>] [--catalog-dir <dir>] [--plugin <id>]',
    )
  }
  const auditsPath = readOption(args, '--audits')
  const existingAudits =
    auditsPath && existsSync(auditsPath)
      ? JSON.parse(readFileSync(auditsPath, 'utf8'))
      : { plugins: {} }

  const { updatedPlugins, failedPlugins } = await auditPlugins({
    root: ROOT,
    outDir,
    existingAudits,
    catalogDir: readOption(args, '--catalog-dir'),
    onlyPlugin: readOption(args, '--plugin'),
    provider: createLlmProvider(),
  })

  if (process.env.GITHUB_OUTPUT) {
    appendFileSync(
      process.env.GITHUB_OUTPUT,
      `updated=${updatedPlugins.length > 0}\ncount=${updatedPlugins.length}\nplugins=${updatedPlugins.join(',')}\n`,
    )
  }
  if (failedPlugins.length > 0) {
    console.error(`Audit failed for: ${failedPlugins.join(', ')}`)
    process.exitCode = 1
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
