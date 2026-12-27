#!/usr/bin/env node
/**
 * Plugin registry collector.
 *
 * Reads every plugin of `plugins/` and every external source of `tools/plugin-registry/registry.json`, and
 * writes the registry the site's plugin catalog is built from:
 *
 *   <out>/latest.json                            the registry
 *   <out>/<YYYY-MM-DD>.json                      the same registry, kept by date
 *   <out>/<id>/screenshots/<content id>/*.webp   screenshots of the external plugins fetched this
 *                                                run, in a folder named by the SHA-256 of each
 *
 * The folder is published at `plugins/registry/` of the downloads zone. With `--previous`, external
 * releases that did not change are copied from it, download sizes it knows are not asked again,
 * and the content hash is compared: `changed=false` (in GITHUB_OUTPUT when set) means the
 * registry is the one already published and no screenshot was read again. With `--published`, the
 * screenshots of an unchanged external release are looked up under that served root, and read
 * again when one is absent.
 *
 *   node collect.mjs --out <dir> [--previous <latest.json>] [--quality <dir or https URL>]
 *                    [--quality-out <dir>] [--audits <dir or https URL>] [--published <https URL>]
 *                    [--sources <file>] [--offline]
 *
 * `--quality` holds `catalog/<plugin-id>/quality.json` for each plugin, as `plugins/` of the downloads
 * zone does (`tools/shared/plugin-quality.mjs`). `--quality-out` gets
 * `catalog/<plugin-id>/quality.json` of each external plugin fetched this run, and is published at
 * `plugins/`. `--audits` holds `catalog/<plugin-id>/audit.json`, the audit history of each plugin,
 * as `plugins/` of the downloads zone does.
 * `--offline` asks nothing over the network: download sizes are unknown, external plugins keep
 * their previous entries, contributors have no GitHub accounts, Go licenses come from the module
 * cache only and the vulnerability scan is skipped. Online, the accounts are asked
 * for only with GITHUB_TOKEN (or GH_TOKEN) set.
 */
import {
  appendFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  MANIFEST_FILE,
  isManifestPublic,
  listPluginNames,
  readManifestFile,
} from '../shared/manifests.mjs'
import { countFindings } from '../plugin-audit/history.mjs'
import { createAuditReader } from './audits.mjs'
import { checkAudit, createCheck } from './checks.mjs'
import { fetchSize, listKnownSizes } from './downloads.mjs'
import { collectExternal, createGitHub } from './external.mjs'
import {
  INTERNAL_REPO,
  collectInternal,
  listCommitAccounts,
  readRepositoryLicense,
  verifyInternalRelease,
} from './internal.mjs'
import { createQualityReader } from './quality.mjs'
import { createSourceReaders } from './source.mjs'
import { createPublishedCheck } from './storage.mjs'
import {
  assertFeaturedKnown,
  assertNoCollision,
  createRegistry,
  formatRegistry,
  isPluginRevoked,
  readAttestationPolicy,
  readFeaturedIds,
  readRevokedEntries,
  readSources,
} from './registry.mjs'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))

/** The name of the registry file the site reads. */
export const LATEST_FILE = 'latest.json'

const readPrevious = (file) =>
  file && existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : null

/**
 * The audit of a plugin at `version`: the fields of the newest record of that version and
 * every record as history; null when no record has that version.
 */
const findVersionAudit = (records, version) => {
  const record = records.find((one) => one.version === version)
  if (!record) return null
  return {
    version: record.version,
    commit: record.commit,
    auditedAt: record.auditedAt,
    status: record.status,
    mode: record.mode,
    promptVersion: record.promptVersion,
    model: record.model ?? null,
    modelName: record.modelName ?? null,
    summary: record.summary,
    coverage: record.coverage ?? null,
    findingCounts: countFindings(record.findings),
    records,
  }
}

const attachAuditAndRevocation = async (plugin, readAudit, revoked) => {
  const audit = findVersionAudit(await readAudit(plugin.id), plugin.version)
  const isRevoked = isPluginRevoked(revoked, plugin.id, plugin.version)
  const checks = [
    ...(plugin.checks ?? []).filter((one) => one.id !== 'audit'),
    checkAudit(audit, isRevoked),
  ]
  return {
    ...plugin,
    audit,
    isRevoked,
    checks,
  }
}

const NO_ACCOUNTS = async () => new Map()

const createAccountReader = (github) => async (path) => {
  try {
    return await listCommitAccounts(github, INTERNAL_REPO, path)
  } catch (error) {
    console.warn(`::warning::${path}: ${error.message}`)
    return new Map()
  }
}

const clearFallbackProvenance = (previous) => ({
  ...previous,
  provenance: null,
  checks: (previous.checks ?? []).map((one) =>
    one.id === 'attestation'
      ? createCheck('attestation', 'fail', 'Release could not be refreshed to verify provenance.')
      : one,
  ),
})

const collectExternals = async (sources, context, isOffline) => {
  const entries = []
  for (const source of sources) {
    const previous = context.previousById.get(source.id)
    if (isOffline) {
      if (previous) entries.push(previous)
      continue
    }
    try {
      const entry = await collectExternal(source, context)
      if (entry !== null) entries.push(entry)
    } catch (error) {
      console.warn(`::warning::${source.id}: ${error.message}`)
      if (previous) entries.push(clearFallbackProvenance(previous))
    }
  }
  return entries
}

/**
 * Collects the registry.
 *
 * @param {object} options
 * @param {string} options.root - the repository root
 * @param {string} options.outDir - where external screenshots are written
 * @param {object | null} options.previous - the previous registry
 * @param {string | null} options.quality - the folder or URL holding `catalog/<plugin-id>/quality.json`
 * @param {string | null} [options.qualityOut] - where the quality files of external plugins are
 *   written
 * @param {string} options.sources - the external sources file
 * @param {string | null} [options.audits] - the folder or URL holding `catalog/<plugin-id>/audit.json`
 * @param {string | null} [options.published] - the served root of the downloads zone, where the
 *   screenshots of unchanged external releases are looked up
 * @param {boolean} options.isOffline
 * @param {typeof fetch} [options.fetcher]
 * @param {object} [options.verifiers] - the attestation and source checks of external plugins
 * @param {ReturnType<typeof createSourceReaders>} [options.readers] - the license and vulnerability
 *   readers
 * @param {string} [options.generatedAt]
 * @returns {Promise<object>} the registry
 */
export const collectRegistry = async ({
  root,
  outDir,
  previous,
  quality,
  qualityOut = null,
  sources,
  audits = null,
  published = null,
  isOffline,
  fetcher = fetch,
  verifiers,
  readers = createSourceReaders({ root, isOffline }),
  generatedAt = new Date().toISOString(),
}) => {
  const previousById = new Map((previous?.plugins ?? []).map((one) => [one.id, one]))
  const readAudit = createAuditReader(audits, fetcher)
  const attestationPolicy = readAttestationPolicy(sources)
  const revoked = readRevokedEntries(sources)
  const token = process.env.GITHUB_TOKEN || process.env.GH_TOKEN
  const github = createGitHub({ token, fetcher })
  // Without the release, every internal plugin would be listed at a version no build ships, with
  // neither provenance nor audit, so a failure to read it fails the collection.
  const internalRelease =
    !isOffline && attestationPolicy.trustedSigners.length > 0
      ? await verifyInternalRelease({
          github,
          ...attestationPolicy,
          verified: previous?.verifiedRelease ?? null,
          ...(verifiers ? { verifiers } : {}),
        })
      : null
  const context = {
    root,
    outDir,
    qualityOutDir: qualityOut,
    previousById,
    trustedSigners: attestationPolicy.trustedSigners,
    predicateTypes: attestationPolicy.predicateTypes,
    runnerEnvironments: attestationPolicy.runnerEnvironments,
    internalRelease,
    license: readRepositoryLicense(root),
    knownSizes: listKnownSizes(previous),
    getSize: isOffline ? async () => null : (url) => fetchSize(url, fetcher),
    readQuality: createQualityReader(quality, fetcher),
    github,
    getCommitAccounts: isOffline || !token ? NO_ACCOUNTS : createAccountReader(github),
    readers,
    isPublished: isOffline || !published ? null : createPublishedCheck(published, fetcher),
    ...(verifiers ? { verifiers } : {}),
  }
  const folders = listPluginNames(join(root, 'plugins'))
  const declared = folders.map((folder) => {
    const { manifest } = readManifestFile(join(root, 'plugins', folder, MANIFEST_FILE))
    return { id: manifest.id, folder, isPublic: isManifestPublic(manifest) }
  })
  const externalSources = readSources(sources)
  assertNoCollision(externalSources, declared)
  const internals = []
  for (const one of declared) {
    if (one.isPublic) internals.push(await collectInternal(one.folder, context))
  }
  const externals = await collectExternals(externalSources, context, isOffline)
  const plugins = []
  for (const plugin of [...internals, ...externals]) {
    plugins.push(await attachAuditAndRevocation(plugin, readAudit, revoked))
  }
  const featured = readFeaturedIds(sources)
  assertFeaturedKnown(featured, plugins)
  const verifiedRelease = internalRelease?.verified ?? previous?.verifiedRelease ?? null
  return createRegistry(plugins, generatedAt, featured, revoked, verifiedRelease)
}

const readOption = (args, name, fallback) =>
  args.includes(name) ? args[args.indexOf(name) + 1] : fallback

const main = async () => {
  const args = process.argv.slice(2)
  const outDir = readOption(args, '--out', null)
  if (!outDir)
    throw new Error(
      'usage: collect.mjs --out <dir> [--previous <file>] [--quality <dir|url>] [--quality-out <dir>] [--audits <dir|url>] [--published <url>]',
    )
  const previous = readPrevious(readOption(args, '--previous', null))
  const registry = await collectRegistry({
    root: ROOT,
    outDir,
    previous,
    quality: readOption(args, '--quality', null),
    qualityOut: readOption(args, '--quality-out', null),
    sources: readOption(args, '--sources', join(ROOT, 'tools', 'plugin-registry', 'registry.json')),
    audits: readOption(args, '--audits', null),
    published: readOption(args, '--published', null),
    isOffline: args.includes('--offline'),
  })
  // A file in the folder before the registry is written is a screenshot read this run.
  const isChanged =
    registry.contentHash !== previous?.contentHash ||
    (existsSync(outDir) && readdirSync(outDir).length > 0)
  mkdirSync(outDir, { recursive: true })
  writeFileSync(join(outDir, LATEST_FILE), formatRegistry(registry))
  writeFileSync(join(outDir, `${registry.generatedAt.slice(0, 10)}.json`), formatRegistry(registry))
  if (process.env.GITHUB_OUTPUT) {
    appendFileSync(
      process.env.GITHUB_OUTPUT,
      `changed=${isChanged}\ndate=${registry.generatedAt.slice(0, 10)}\n`,
    )
  }
  console.log(
    `${registry.plugins.length} plugins, content ${registry.contentHash.slice(0, 12)}, ${isChanged ? 'changed' : 'unchanged'}`,
  )
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
