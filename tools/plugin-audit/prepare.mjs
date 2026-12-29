#!/usr/bin/env node
/**
 * The first step of the two-layer plugin security audit, run without secrets: Layer 1 and the
 * audit policy for every plugin of the latest Numen release, read at the commit the release was
 * built from, and for the latest release of every external plugin of
 * `tools/plugin-registry/registry.json`, with its id, version, permissions and network use read
 * from its source. A version of an internal plugin is audited once: one that has a record is
 * skipped, and a record that read no file or is filed under a version its commit does not give the
 * plugin is dropped. `review.mjs` runs Layer 2 with only the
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
import { appendFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { toJson } from '@bufbuild/protobuf'
import { ManifestSchema } from '../../libs/shared/protocol/src/numen/v1/manifest_pb.ts'
import { MANIFEST_FILE, ManifestError, parseManifest } from '../shared/manifests.mjs'
import { execTool, runTool } from '../shared/tools.mjs'
import { readPluginVersion } from '../plugin-versions/version.mjs'
import {
  createGitHub,
  getLatestReleaseRevision,
  resolveTagCommit,
} from '../plugin-registry/external.mjs'
import { INTERNAL_REPO } from '../plugin-registry/internal.mjs'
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
import { readPluginHistory } from './history.mjs'
import { getPromptConfig } from './llm/prompt.mjs'
import { getAgentModel } from './llm/provider.mjs'
import { describePlugin, preparePlugin, readInternalPlugin } from './plan.mjs'
import { decideAuditMode, findBaseline } from './policy.mjs'
import { FAILED_FILE } from './publish.mjs'
import { SCANNER_VERSION } from './static/runStatic.mjs'

export { preparePlugin, readInternalPlugin }

const ROOT = fileURLToPath(new URL('../../', import.meta.url))

const readOption = (args, name, fallback = null) =>
  args.includes(name) ? args[args.indexOf(name) + 1] : fallback

/**
 * The commit the latest Numen release was built from: the commit its tag names, which the
 * attestation of its artifacts names too (`tools/plugin-registry/internal.mjs`). Null when Numen
 * has no release.
 *
 * @returns {Promise<string | null>}
 */
const readReleaseCommit = async (github) => {
  const latest = await github.getJson(`/repos/${INTERNAL_REPO}/releases/latest`)
  if (latest.status === 404) return null
  if (latest.status !== 200) {
    throw new Error(`the latest release of ${INTERNAL_REPO} was answered with ${latest.status}`)
  }
  const tag = latest.body.tag_name
  const commit = await resolveTagCommit(INTERNAL_REPO, tag, github)
  if (!commit) throw new Error(`the release tag ${tag} names no commit`)
  return commit
}

const PLUGIN_MANIFEST = /^plugins\/([^/]+)\/manifest\.json$/

/** The folders under `plugins/` that hold a manifest.json in `commit`, by name. */
const listCommitPlugins = (root, commit) =>
  execTool('git', ['-C', root, 'ls-tree', '-r', '--name-only', commit, '--', 'plugins/'], {
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  })
    .split('\n')
    .map((path) => PLUGIN_MANIFEST.exec(path)?.[1])
    .filter(Boolean)

/**
 * Whether the audit `record` of the plugin folder `folder` read code and was filed under the version
 * its commit gives the plugin; a record of another version did not read the code of the version it
 * names.
 */
const isAuditOfVersion = (root, folder, record) => {
  if (!record.commit || record.coverage?.filesTotal === 0) return false
  try {
    return readPluginVersion(root, folder, record.commit) === record.version
  } catch {
    // A commit this checkout does not have gives no version.
    return false
  }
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

const PLUGIN_ID = /^[A-Za-z0-9][A-Za-z0-9._-]*$/

const writeJson = (file, value) => {
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`)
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
  scannerVersion = SCANNER_VERSION,
  limits = SOURCE_LIMITS,
  now = new Date().toISOString(),
}) {
  const { tag, commit } = await getLatestReleaseRevision(source.repo, github)
  if (!commit) throw new Error(`${source.repo}: the release tag ${tag} names no commit`)
  const skip = decideAuditMode({
    commit,
    promptVersion,
    model,
    scannerVersion,
    records: history.records,
  })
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
        scannerVersion,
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
 * Plans the audit of every plugin folder under `plugins/` at the commit the latest Numen release was
 * built from, which the checkout `root` must hold with its full history, and of the latest release
 * of every external plugin in `sources`: writes `<workDir>/prepared/<id>.json` for each plugin and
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

  let releaseCommit = null
  try {
    releaseCommit = await readReleaseCommit(github)
  } catch (error) {
    reportFailure(INTERNAL_REPO, error)
  }
  for (const folder of releaseCommit ? listCommitPlugins(root, releaseCommit) : []) {
    let label = folder
    const work = mkdtempSync(join(tmpdir(), 'plugin-audit-internal-'))
    try {
      const plugin = readInternalPlugin(root, folder, releaseCommit, join(work, 'source'))
      label = plugin.id
      if (onlyPlugin && plugin.id !== onlyPlugin) continue
      if (!PLUGIN_ID.test(plugin.id)) throw new Error(`plugin id ${plugin.id} is not a file name`)

      const published = readHistory(catalogDir, plugin.id)
      const history = {
        ...published,
        records: published.records.filter((record) => isAuditOfVersion(root, folder, record)),
      }
      if (history.records.some((record) => record.version === plugin.version)) {
        writePlan(plugin.id, {
          decision: { mode: 'skip', reason: `version ${plugin.version} has an audit` },
          prepared: {
            pluginId: plugin.id,
            history,
            record: null,
            isHistoryChanged: history.records.length !== published.records.length,
          },
          request: null,
        })
        continue
      }
      const baselineCommit = findBaseline(history.records)?.commit ?? ''
      const changedFiles = listChangedFilesBetween(root, baselineCommit, releaseCommit, plugin.path)
      writePlan(
        plugin.id,
        preparePlugin({
          plugin,
          commit: releaseCommit,
          changedFiles,
          history,
          promptVersion,
          model,
        }),
      )
    } catch (error) {
      reportFailure(label, error)
    } finally {
      rmSync(work, { recursive: true, force: true })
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
