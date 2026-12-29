import { statSync } from 'node:fs'
import { join } from 'node:path'
import { toJson } from '@bufbuild/protobuf'
import { ManifestSchema } from '../../libs/shared/protocol/src/numen/v1/manifest_pb.ts'
import { MANIFEST_FILE, readManifestFile } from '../shared/manifests.mjs'
import { execTool } from '../shared/tools.mjs'
import { readPluginVersion } from '../plugin-versions/version.mjs'
import { listRevisionFiles, writeRevisionFiles } from '../plugin-registry/revision.mjs'
import { readNetworkUse } from '../plugin-registry/network.mjs'
import { readTextFile } from './files.mjs'
import { prependAuditRecord } from './history.mjs'
import { buildAgentPrompt } from './llm/prompt.mjs'
import { stripComments } from './llm/strip.mjs'
import { decideAuditMode, findBaseline } from './policy.mjs'
import { SCANNER_VERSION, runStatic } from './static/runStatic.mjs'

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

/** No limit: the audit reads all of an internal plugin, whatever its size. */
const INTERNAL_LIMITS = { maxFiles: Infinity, maxBytes: Infinity, maxFileBytes: Infinity }

export const describePlugin = (dir, path, json, files) => {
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

/**
 * Reads the plugin of folder `folder` under `plugins/` as `commit` of the checkout `root` holds it:
 * writes its files to `dir`, which must not exist yet, and takes its id and permissions from its
 * manifest.json, its version from git (`tools/plugin-versions/version.mjs`) and its network use the
 * way the registry reads it. A link or a submodule in the folder is an error: its target is not
 * part of the audited source.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the folder name under `plugins/`
 * @param {string} commit - the commit the plugin is read at
 * @param {string} dir - the folder its files are written to
 * @returns {{ id: string, version: string, path: string, dir: string, files: string[], permissions: string[], network: { isNetworked: boolean, hosts: string[] } }}
 */
export function readInternalPlugin(root, folder, commit, dir) {
  const path = `plugins/${folder}`
  const gitDir = execTool('git', ['-C', root, 'rev-parse', '--absolute-git-dir'], {
    encoding: 'utf8',
  }).trim()
  const files = listRevisionFiles(gitDir, `${commit}:${path}`)
  writeRevisionFiles(gitDir, files, dir, INTERNAL_LIMITS)
  const { manifest } = readManifestFile(join(dir, MANIFEST_FILE))
  const json = toJson(ManifestSchema, manifest)
  json.version = readPluginVersion(root, folder, commit)
  return describePlugin(
    dir,
    path,
    json,
    files.map((file) => file.path),
  )
}

/**
 * Plans the audit of one plugin: runs Layer 1, decides the mode and, unless the audit is
 * skipped, builds the request the review job sends to the agent. A `rescan` gives the latest
 * record of `prepared.history` the current `scannerVersion` and sends nothing to the agent. A
 * `carry` files the last full audit, with its date and model, under the new version and commit.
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
  scannerVersion = SCANNER_VERSION,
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
    scannerVersion,
    staticFindings: staticResult.findings,
    records: history.records,
    changedFiles,
    changedShare: getChangedShare(plugin.dir, plugin.files, changedFiles ?? []),
    files: plugin.files,
    binaryFiles,
    permissions: plugin.permissions,
    network: plugin.network,
    signals: staticResult.signals,
  })
  const knownChangedFiles = changedFiles ?? []
  if (decision.mode === 'skip') {
    return { decision, prepared: { pluginId: plugin.id, history, record: null }, request: null }
  }
  if (decision.mode === 'rescan') {
    const [latest, ...older] = history.records
    return {
      decision,
      prepared: {
        pluginId: plugin.id,
        history: { ...history, records: [{ ...latest, scannerVersion }, ...older] },
        record: null,
        isHistoryChanged: true,
      },
      request: null,
    }
  }

  if (decision.mode === 'carry') {
    const record = { ...baseline, version: plugin.version, commit, scannerVersion }
    return {
      decision,
      prepared: {
        pluginId: plugin.id,
        history: prependAuditRecord(history, record),
        record: null,
        isHistoryChanged: true,
      },
      request: null,
    }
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
      previousAudit: decision.mode === 'diff' ? baseline : null,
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
    scannerVersion,
    signals: staticResult.signals,
    permissions: plugin.permissions,
  }
  return { decision, prepared: { pluginId: plugin.id, history, record }, request }
}
