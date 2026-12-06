#!/usr/bin/env node
/**
 * The first step of the two-layer plugin security audit, run without secrets: Layer 1 and the
 * audit policy for every plugin folder of the checkout under `plugins/`, with its id, version,
 * permissions and network use read from the checkout. `review.mjs` runs Layer 2 with only the
 * agent token and `publish.mjs` writes the records with only the storage keys.
 *
 * Usage:
 *   node tools/plugin-audit/prepare.mjs --work <dir> [--catalog-dir <dir>] [--plugin <id>]
 *
 * `--catalog-dir` holds the published `<plugin-id>/audit.json` histories, the only source of a
 * plugin's previous records. Writes <work>/prepared/<id>.json for every plugin and, for each one
 * the agent must review, <work>/requests/<id>.json.
 */
import { appendFileSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { toJson } from '@bufbuild/protobuf'
import { ManifestSchema } from '../../libs/shared/protocol/src/numen/v1/manifest_pb.ts'
import { MANIFEST_FILE, listPluginNames, readManifestFile } from '../shared/manifests.mjs'
import { runTool } from '../shared/tools.mjs'
import { readNetworkUse } from '../plugin-registry/network.mjs'
import { readPluginHistory } from './history.mjs'
import { buildAgentPrompt, getPromptConfig } from './llm/prompt.mjs'
import { getAgentModel } from './llm/provider.mjs'
import { stripComments } from './llm/strip.mjs'
import { decideAuditMode } from './policy.mjs'
import { FAILED_FILE } from './publish.mjs'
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

const readSourceFiles = (dir) => {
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

const PLUGIN_ID = /^[A-Za-z0-9][A-Za-z0-9._-]*$/

const writeJson = (file, value) => {
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`)
}

/**
 * Plans the audit of one plugin: runs Layer 1, decides the mode and, unless the audit is
 * skipped, builds the request the review job sends to the agent.
 *
 * @returns {{ decision: { mode: string, reason: string }, prepared: object, request: object | null }}
 */
export function preparePlugin({
  plugin,
  commit,
  changedFiles = [],
  history,
  promptVersion,
  model,
  now = new Date().toISOString(),
}) {
  const latest = history.records[0]
  const staticResult = runStatic({
    dir: plugin.dir,
    network: plugin.network,
    previousSignals: latest?.signals ?? null,
  })
  const decision = decideAuditMode({
    commit,
    promptVersion,
    model,
    records: history.records,
    changedFiles,
    permissions: plugin.permissions,
    network: plugin.network,
    signals: staticResult.signals,
  })
  if (decision.mode === 'skip') {
    return { decision, prepared: { pluginId: plugin.id, history, record: null }, request: null }
  }

  const files = readSourceFiles(plugin.dir).map((file) => ({
    path: file.path,
    content: stripComments(file.path, file.content),
  }))
  const request = {
    pluginId: plugin.id,
    mode: decision.mode,
    promptVersion,
    model,
    changedFiles,
    user: buildAgentPrompt({
      pluginId: plugin.id,
      version: plugin.version,
      mode: decision.mode,
      staticFindings: staticResult.findings,
      riskyFiles: staticResult.riskyFiles,
      changedFiles,
      filePaths: files.map((file) => file.path),
    }),
    files,
  }
  const record = {
    version: plugin.version,
    commit,
    auditedAt: now,
    mode: decision.mode,
    staticFindings: staticResult.findings,
    signals: staticResult.signals,
    permissions: plugin.permissions,
  }
  return { decision, prepared: { pluginId: plugin.id, history, record }, request }
}

/**
 * Plans the audit of every plugin folder under `<root>/plugins`: writes
 * `<workDir>/prepared/<id>.json` for each plugin and `<workDir>/requests/<id>.json` for each one
 * the agent must review. A plugin that cannot be planned is listed in
 * `<workDir>/prepared/failed.json` and gets no record.
 *
 * @returns {Promise<{ requestedPlugins: string[], failedPlugins: string[] }>}
 */
export async function preparePlugins({
  root,
  workDir,
  catalogDir = null,
  onlyPlugin = null,
  promptVersion,
  model,
}) {
  const requestedPlugins = []
  const failedPlugins = []
  for (const folder of listPluginNames(join(root, 'plugins'))) {
    let label = folder
    try {
      const plugin = readInternalPlugin(root, folder)
      label = plugin.id
      if (onlyPlugin && plugin.id !== onlyPlugin) continue
      if (!PLUGIN_ID.test(plugin.id)) throw new Error(`plugin id ${plugin.id} is not a file name`)

      const historyFile = catalogDir ? join(catalogDir, plugin.id, 'audit.json') : null
      const history = readPluginHistory(historyFile, plugin.id)
      const commit = readGitCommit(root, plugin.path)
      const previousCommit = history.records[0]?.commit ?? ''
      const changedFiles = listChangedFilesBetween(root, previousCommit, commit, plugin.path)

      const { decision, prepared, request } = preparePlugin({
        plugin,
        commit,
        changedFiles,
        history,
        promptVersion,
        model,
      })
      writeJson(join(workDir, 'prepared', `${plugin.id}.json`), prepared)
      if (request) {
        writeJson(join(workDir, 'requests', `${plugin.id}.json`), request)
        requestedPlugins.push(plugin.id)
      }
      console.log(`${plugin.id}: ${decision.mode} (${decision.reason})`)
    } catch (error) {
      failedPlugins.push(label)
      console.error(`${label}: audit failed: ${error.stack ?? error.message}`)
    }
  }
  writeJson(join(workDir, 'prepared', FAILED_FILE), failedPlugins)
  return { requestedPlugins, failedPlugins }
}

const writeOutputs = (outputs) => {
  if (!process.env.GITHUB_OUTPUT) return
  appendFileSync(
    process.env.GITHUB_OUTPUT,
    Object.entries(outputs)
      .map(([key, value]) => `${key}=${value}\n`)
      .join(''),
  )
}

const USAGE = 'usage: prepare.mjs --work <dir> [--catalog-dir <dir>] [--plugin <id>]'

const main = async () => {
  const args = process.argv.slice(2)
  const workDir = readOption(args, '--work')
  if (!workDir) throw new Error(USAGE)
  const { promptVersion } = getPromptConfig({
    NUMEN_AUDIT_PROMPT_VERSION: process.env.NUMEN_AUDIT_PROMPT_VERSION,
  })
  const { requestedPlugins } = await preparePlugins({
    root: ROOT,
    workDir,
    catalogDir: readOption(args, '--catalog-dir'),
    onlyPlugin: readOption(args, '--plugin') || null,
    promptVersion,
    model: getAgentModel(),
  })
  writeOutputs({ reviews: requestedPlugins.length })
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
