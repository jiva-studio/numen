#!/usr/bin/env node
/**
 * The first step of the two-layer plugin security audit, run without secrets: Layer 1 and the
 * audit policy for every plugin folder of the checkout under `plugins/` and for the latest release
 * of every external plugin of `tools/plugin-registry/registry.json`, with its id, version,
 * permissions and network use read from its source. `review.mjs` runs Layer 2 with only the
 * agent token and `publish.mjs` writes the records with only the storage keys.
 *
 * Usage:
 *   node tools/plugin-audit/prepare.mjs --work <dir> [--catalog-dir <dir>] [--plugin <id>]
 *                                       [--sources <registry.json>]
 *
 * GITHUB_TOKEN, when set, is sent only to the GitHub REST API that names the release commits and is
 * removed from the environment of every program the audit starts.
 *
 * `--catalog-dir` holds the published `<plugin-id>/audit.json` histories, the only source of a
 * plugin's previous records. Writes <work>/prepared/<id>.json for every plugin and, for each one
 * the agent must review, <work>/requests/<id>.json.
 */
import { appendFileSync, mkdirSync, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { toJson } from '@bufbuild/protobuf'
import { ManifestSchema } from '../../libs/shared/protocol/src/numen/v1/manifest_pb.ts'
import {
  MANIFEST_FILE,
  ManifestError,
  listPluginNames,
  parseManifest,
  readManifestFile,
} from '../shared/manifests.mjs'
import { runTool } from '../shared/tools.mjs'
import { createGitHub, getLatestReleaseRevision } from '../plugin-registry/external.mjs'
import { readNetworkUse } from '../plugin-registry/network.mjs'
import { readSources } from '../plugin-registry/registry.mjs'
import {
  RevisionError,
  SOURCE_LIMITS,
  createBareRepository,
  fetchRevision,
  getGitHubRemote,
  listChangedPaths,
  listRevisionFiles,
  readBlobs,
  writeRevisionFiles,
} from '../plugin-registry/revision.mjs'
import { readTextFile } from './files.mjs'
import { readPluginHistory } from './history.mjs'
import { buildAgentPrompt, getPromptConfig } from './llm/prompt.mjs'
import { getAgentModel } from './llm/provider.mjs'
import { stripComments } from './llm/strip.mjs'
import { decideAuditMode, findBaseline } from './policy.mjs'
import { FAILED_FILE } from './publish.mjs'
import { runStatic } from './static/runStatic.mjs'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))
const REGULAR_MODES = new Set(['100644', '100755'])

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
  if (result.status !== 0) return null
  return result.stdout
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((file) => (file.startsWith(`${relPath}/`) ? file.slice(relPath.length + 1) : file))
}

/** The share of the bytes of the files `files` of `dir` that the files `changedFiles` hold. */
const getChangedShare = (dir, files, changedFiles) => {
  const changed = new Set(changedFiles)
  let total = 0
  let part = 0
  for (const path of files) {
    const size = statSync(join(dir, path)).size
    total += size
    if (changed.has(path)) part += size
  }
  return total === 0 ? 0 : part / total
}

const readSourceFiles = (dir, files) =>
  files
    .map((path) => ({ path, content: readTextFile(dir, path) }))
    .filter((file) => file.content !== null)

/**
 * The files git tracks under the folder `path` of the checkout `root`, by path from `path`. A
 * link or a submodule there is an error: its target is not part of the audited source.
 *
 * @param {string} root - the repository root
 * @param {string} path - a folder of the repository, from the root
 * @returns {string[]}
 */
export function listTrackedFiles(root, path) {
  const result = runTool('git', ['-C', root, 'ls-files', '--stage', '-z', '--', path], {
    encoding: 'utf8',
  })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(`git ls-files failed: ${result.stderr}`)
  const prefix = `${path}/`
  const files = new Set()
  for (const entry of result.stdout.split('\0')) {
    if (entry === '') continue
    const tab = entry.indexOf('\t')
    const [mode] = entry.slice(0, tab).split(' ')
    const file = entry.slice(tab + 1)
    if (!file.startsWith(prefix)) continue
    if (!REGULAR_MODES.has(mode)) throw new Error(`${file} is not a regular file`)
    files.add(file.slice(prefix.length))
  }
  return [...files].sort()
}

/**
 * Reads the plugin of folder `folder` under `<root>/plugins` from the checkout: its id, version
 * and permissions from manifest.json, the files git tracks in the folder, and its network use read
 * the way the registry reads it.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the folder name under `plugins/`
 * @returns {{ id: string, version: string, path: string, dir: string, files: string[], permissions: string[], network: { isNetworked: boolean, hosts: string[] } }}
 */
export function readInternalPlugin(root, folder) {
  const path = `plugins/${folder}`
  const dir = join(root, path)
  const { manifest } = readManifestFile(join(dir, MANIFEST_FILE))
  return describePlugin(dir, path, toJson(ManifestSchema, manifest), listTrackedFiles(root, path))
}

const describePlugin = (dir, path, json, files) => {
  const use = readNetworkUse(dir, json)
  return {
    id: json.id,
    version: json.version,
    path,
    dir,
    files,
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
  const baseline = findBaseline(history.records)
  const staticResult = runStatic({
    dir: plugin.dir,
    files: plugin.files,
    network: plugin.network,
    previousSignals: baseline?.signals ?? null,
  })
  const texts = readSourceFiles(plugin.dir, plugin.files)
  const textPaths = new Set(texts.map((file) => file.path))
  const binaryFiles = plugin.files.filter((path) => !textPaths.has(path))
  const decision = decideAuditMode({
    commit,
    promptVersion,
    model,
    records: history.records,
    changedFiles,
    changedShare: getChangedShare(plugin.dir, plugin.files, changedFiles ?? []),
    binaryFiles,
    permissions: plugin.permissions,
    network: plugin.network,
    signals: staticResult.signals,
  })
  const knownChangedFiles = changedFiles ?? []
  if (decision.mode === 'skip') {
    return { decision, prepared: { pluginId: plugin.id, history, record: null }, request: null }
  }

  // The agent judges each static finding by this id, and the record keeps it for the merge.
  const staticFindings = staticResult.findings.map((finding, index) => ({
    id: `S${index + 1}`,
    ...finding,
  }))
  const files = texts.map((file) => ({
    path: file.path,
    content: stripComments(file.path, file.content),
  }))
  const request = {
    pluginId: plugin.id,
    mode: decision.mode,
    promptVersion,
    model,
    changedFiles: knownChangedFiles,
    staticFindings,
    user: buildAgentPrompt({
      pluginId: plugin.id,
      version: plugin.version,
      mode: decision.mode,
      riskyFiles: staticResult.riskyFiles,
      changedFiles: knownChangedFiles,
      filePaths: files.map((file) => file.path),
      binaryFiles,
    }),
    files,
  }
  const record = {
    version: plugin.version,
    commit,
    auditedAt: now,
    mode: decision.mode,
    staticFindings,
    signals: staticResult.signals,
    permissions: plugin.permissions,
  }
  return { decision, prepared: { pluginId: plugin.id, history, record }, request }
}

const RELEASE_PREFIX = /^v/

const createFailedRecord = ({ version, commit, now, promptVersion, model, message }) => ({
  version,
  commit,
  auditedAt: now,
  status: 'fail',
  mode: 'full',
  promptVersion,
  model,
  summary: `The source of this revision could not be audited: ${message}.`,
  findings: [
    {
      severity: 'critical',
      layer: 'static',
      rule: 'source-unreadable',
      file: '',
      line: null,
      message,
    },
  ],
  signals: null,
  permissions: null,
})

const readRevisionManifest = (gitDir, files, limits) => {
  const entry = files.find((file) => file.path === MANIFEST_FILE)
  if (!entry) throw new RevisionError(`the revision has no ${MANIFEST_FILE}`)
  if (entry.size > limits.maxFileBytes) {
    throw new RevisionError(`${MANIFEST_FILE} has more than ${limits.maxFileBytes} bytes`)
  }
  const [bytes] = readBlobs(gitDir, [entry.object], entry.size)
  try {
    return toJson(ManifestSchema, parseManifest(bytes.toString('utf8')).manifest)
  } catch (error) {
    if (error instanceof ManifestError) throw new RevisionError(error.message)
    throw error
  }
}

const listChangedFilesSince = (gitDir, remote, previousCommit, commit) => {
  if (!previousCommit || previousCommit === commit) return []
  try {
    fetchRevision(gitDir, remote, previousCommit)
  } catch {
    return null
  }
  return listChangedPaths(gitDir, previousCommit, commit)
}

/**
 * Plans the audit of the latest release of the external plugin `source`: its source at the
 * release commit is fetched with `revision.mjs` and read like the folder of an internal plugin. A
 * revision without a valid manifest of the listed id, or one that breaks `limits`, gets a failing
 * record in `prepared.failure` and no review.
 *
 * @param {object} options
 * @param {{ id: string, repo: string }} options.source - a row of `tools/plugin-registry/registry.json`
 * @param {ReturnType<typeof createGitHub>} options.github
 * @param {(repo: string) => string} options.getRemote - the git remote of a repository
 * @param {{ pluginId: string, records: object[] }} options.history
 * @returns {Promise<{ decision: { mode: string, reason: string }, prepared: object, request: object | null }>}
 */
export async function prepareExternalPlugin({
  source,
  github,
  getRemote = getGitHubRemote,
  history,
  promptVersion,
  model,
  limits = SOURCE_LIMITS,
  now = new Date().toISOString(),
}) {
  const { tag, commit } = await getLatestReleaseRevision(source.repo, github)
  if (!commit) throw new Error(`${source.repo}: the release tag ${tag} names no commit`)
  const skip = decideAuditMode({ commit, promptVersion, model, records: history.records })
  if (skip.mode === 'skip') {
    return {
      decision: skip,
      prepared: { pluginId: source.id, history, record: null },
      request: null,
    }
  }

  const work = mkdtempSync(join(tmpdir(), 'plugin-audit-source-'))
  try {
    const gitDir = join(work, 'git')
    const remote = getRemote(source.repo)
    createBareRepository(gitDir)
    fetchRevision(gitDir, remote, commit)
    let version = tag.replace(RELEASE_PREFIX, '')
    try {
      const files = listRevisionFiles(gitDir, commit)
      const json = readRevisionManifest(gitDir, files, limits)
      version = json.version
      if (json.id !== source.id) {
        throw new RevisionError(
          `the manifest declares the id ${json.id}, the registry lists ${source.id}`,
        )
      }
      const dir = join(work, 'source')
      writeRevisionFiles(gitDir, files, dir, limits)
      return preparePlugin({
        plugin: describePlugin(
          dir,
          '',
          json,
          files.map((file) => file.path),
        ),
        commit,
        changedFiles: listChangedFilesSince(
          gitDir,
          remote,
          findBaseline(history.records)?.commit,
          commit,
        ),
        history,
        promptVersion,
        model,
        now,
      })
    } catch (error) {
      if (!(error instanceof RevisionError)) throw error
      const failure = createFailedRecord({
        version,
        commit,
        now,
        promptVersion,
        model,
        message: error.message,
      })
      return {
        decision: { mode: 'fail', reason: error.message },
        prepared: { pluginId: source.id, history, record: null, failure },
        request: null,
      }
    }
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}

const readHistory = (catalogDir, pluginId) =>
  readPluginHistory(catalogDir ? join(catalogDir, pluginId, 'audit.json') : null, pluginId)

/**
 * Plans the audit of every plugin folder under `<root>/plugins` and of the latest release of every
 * external plugin in `sources`: writes `<workDir>/prepared/<id>.json` for each plugin and
 * `<workDir>/requests/<id>.json` for each one the agent must review. A plugin that cannot be
 * planned is listed in `<workDir>/prepared/failed.json` and gets no record.
 *
 * @returns {Promise<{ requestedPlugins: string[], failedPlugins: string[] }>}
 */
export async function preparePlugins({
  root,
  workDir,
  catalogDir = null,
  onlyPlugin = null,
  sources = [],
  github = createGitHub(),
  getRemote = getGitHubRemote,
  limits = SOURCE_LIMITS,
  promptVersion,
  model,
}) {
  const requestedPlugins = []
  const failedPlugins = []
  const plannedIds = new Set()
  const writePlan = (pluginId, { decision, prepared, request }) => {
    writeJson(join(workDir, 'prepared', `${pluginId}.json`), prepared)
    if (request) {
      writeJson(join(workDir, 'requests', `${pluginId}.json`), request)
      requestedPlugins.push(pluginId)
    }
    plannedIds.add(pluginId)
    console.log(`${pluginId}: ${decision.mode} (${decision.reason})`)
  }
  const reportFailure = (label, error) => {
    failedPlugins.push(label)
    console.error(`${label}: audit failed: ${error.stack ?? error.message}`)
  }

  for (const folder of listPluginNames(join(root, 'plugins'))) {
    let label = folder
    try {
      const plugin = readInternalPlugin(root, folder)
      label = plugin.id
      if (onlyPlugin && plugin.id !== onlyPlugin) continue
      if (!PLUGIN_ID.test(plugin.id)) throw new Error(`plugin id ${plugin.id} is not a file name`)

      const history = readHistory(catalogDir, plugin.id)
      const commit = readGitCommit(root, plugin.path)
      const baselineCommit = findBaseline(history.records)?.commit ?? ''
      const changedFiles = listChangedFilesBetween(root, baselineCommit, commit, plugin.path)
      writePlan(
        plugin.id,
        preparePlugin({ plugin, commit, changedFiles, history, promptVersion, model }),
      )
    } catch (error) {
      reportFailure(label, error)
    }
  }

  for (const source of sources) {
    if (onlyPlugin && source.id !== onlyPlugin) continue
    try {
      if (!PLUGIN_ID.test(source.id)) throw new Error(`plugin id ${source.id} is not a file name`)
      if (plannedIds.has(source.id)) throw new Error(`plugin id ${source.id} is planned twice`)
      const history = readHistory(catalogDir, source.id)
      writePlan(
        source.id,
        await prepareExternalPlugin({
          source,
          github,
          getRemote,
          history,
          promptVersion,
          model,
          limits,
        }),
      )
    } catch (error) {
      reportFailure(source.id, error)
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

const USAGE =
  'usage: prepare.mjs --work <dir> [--catalog-dir <dir>] [--plugin <id>] [--sources <registry.json>]'

const main = async () => {
  const args = process.argv.slice(2)
  const workDir = readOption(args, '--work')
  if (!workDir) throw new Error(USAGE)
  const { promptVersion } = getPromptConfig({
    NUMEN_AUDIT_PROMPT_VERSION: process.env.NUMEN_AUDIT_PROMPT_VERSION,
  })
  const github = createGitHub({ token: process.env.GITHUB_TOKEN })
  delete process.env.GITHUB_TOKEN
  const { requestedPlugins } = await preparePlugins({
    root: ROOT,
    workDir,
    catalogDir: readOption(args, '--catalog-dir'),
    onlyPlugin: readOption(args, '--plugin') || null,
    sources: readSources(
      readOption(args, '--sources', join(ROOT, 'tools', 'plugin-registry', 'registry.json')),
    ),
    github,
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
