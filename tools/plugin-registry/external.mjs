/**
 * The registry entry of a plugin published from its own GitHub repository.
 *
 * The repository follows `docs/plugins/registry.md`: `manifest.json`, `README.md` and
 * `screenshots/` at the tag of its latest GitHub release, platform artifacts on that release, and
 * an optional `quality.json`. The latest release is asked for with the ETag of the previous
 * registry. An unchanged release keeps the previous entry and downloads nothing: the answer is 304,
 * or it names the same tag and publication time (the ETag also changes with download counts).
 */
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { isManifestPublic, parseManifest } from '../shared/manifests.mjs'
import {
  formatQualityFile,
  getPluginQualityFile,
  readQualityFile,
} from '../shared/plugin-quality.mjs'
import { findTool } from '../shared/tools.mjs'
import { verifyFileAttestation } from './attestation.mjs'
import {
  checkAddedPermissions,
  checkArtifacts,
  checkHasTests,
  checkLicense,
  checkManifest,
  checkMutationScore,
  checkNetwork,
  checkReadme,
  checkScreenshots,
  checkStories,
  checkVulnerabilities,
  createCheck,
} from './checks.mjs'
import { describeDownloads } from './downloads.mjs'
import {
  describeManifest,
  listAddedPermissions,
  pairScreenshots,
  splitReadme,
  toManifestJson,
} from './entry.mjs'
import { getQuality } from './quality.mjs'
import { fetchSource, getGitHubRemote } from './revision.mjs'
import { inspectSource } from './source.mjs'

/** The storage folder the registry and the screenshots of external plugins are published to. */
export const REGISTRY_PATH = 'plugins/registry'

const API = 'https://api.github.com'
const RAW = 'https://raw.githubusercontent.com'
const RELEASES_KEPT = 30

const PLATFORMS = [
  { platform: 'macos', pattern: /(^|[-_.])(darwin|macos)([-_.]|$)/i },
  { platform: 'windows', pattern: /(^|[-_.])windows([-_.]|$)/i },
  { platform: 'linux', pattern: /(^|[-_.])linux([-_.]|$)/i },
]

const ARCHES = [
  { arch: 'arm64', pattern: /(^|[-_.])(arm64|aarch64)([-_.]|$)/i },
  { arch: 'amd64', pattern: /(^|[-_.])(amd64|x86_64|x64)([-_.]|$)/i },
  { arch: 'universal', pattern: /(^|[-_.])universal([-_.]|$)/i },
]

/**
 * A client of the GitHub REST API and of raw repository files.
 *
 * @param {{ token?: string, fetcher?: typeof fetch }} options
 */
export const createGitHub = ({ token, fetcher = fetch } = {}) => {
  const headers = {
    Accept: 'application/vnd.github+json',
    'X-GitHub-Api-Version': '2022-11-28',
    'User-Agent': 'numen-plugin-registry',
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
  }
  return {
    /** The JSON at an API path: `{ status: 304 }` when `etag` still matches, `{ status: 404 }` when absent. */
    getJson: async (path, etag) => {
      const response = await fetcher(`${API}${path}`, {
        headers: etag ? { ...headers, 'If-None-Match': etag } : headers,
      })
      if (response.status === 304 || response.status === 404) return { status: response.status }
      if (!response.ok) throw new Error(`GitHub answered ${path} with ${response.status}`)
      return { status: 200, etag: response.headers.get('etag'), body: await response.json() }
    },
    /** A file of a repository at a ref, or null when it is absent. */
    getFile: async (repo, ref, path) => {
      const response = await fetcher(`${RAW}/${repo}/${ref}/${path}`, {
        headers: { 'User-Agent': headers['User-Agent'] },
      })
      if (response.status === 404) return null
      if (!response.ok)
        throw new Error(`${repo}@${ref}:${path} was answered with ${response.status}`)
      return Buffer.from(await response.arrayBuffer())
    },
    /** The bytes at a download URL. */
    getBytes: async (url) => {
      const response = await fetcher(url, { headers: { 'User-Agent': headers['User-Agent'] } })
      if (!response.ok) throw new Error(`${url} was answered with ${response.status}`)
      return Buffer.from(await response.arrayBuffer())
    },
  }
}

const ARCHIVE_EXTENSION = /\.(tar\.gz|tgz|zip)$/i

/** The platform and architecture an artifact archive name states, or null when it is not a platform archive. */
export const readArtifactPlatform = (name) => {
  if (!ARCHIVE_EXTENSION.test(name)) return null
  const platform = PLATFORMS.find((one) => one.pattern.test(name))?.platform
  if (!platform) return null
  return { platform, arch: ARCHES.find((one) => one.pattern.test(name))?.arch ?? null }
}

const getSha256 = (bytes) => createHash('sha256').update(bytes).digest('hex')

const MAX_TAG_DEPTH = 5

/**
 * Resolves a git tag on GitHub to its immutable commit SHA, dereferencing nested annotated tags.
 * Returns null when the ref cannot be resolved to a commit.
 */
export const resolveTagCommit = async (repo, tag, github) => {
  const ref = await github.getJson(`/repos/${repo}/git/ref/tags/${encodeURIComponent(tag)}`)
  if (ref.status !== 200 || !ref.body?.object) return null
  let current = ref.body.object
  for (let depth = 0; depth < MAX_TAG_DEPTH; depth += 1) {
    if (current?.type === 'commit' && typeof current.sha === 'string') return current.sha
    if (current?.type !== 'tag' || typeof current.sha !== 'string') return null
    const tagObject = await github.getJson(
      `/repos/${repo}/git/tags/${encodeURIComponent(current.sha)}`,
    )
    if (tagObject.status !== 200 || !tagObject.body?.object) return null
    current = tagObject.body.object
  }
  return null
}

/**
 * Verifies the build provenance of an artifact file with `gh attestation verify`; skipped where gh
 * is not installed.
 */
export const verifyAttestation = verifyFileAttestation

const COMMIT_SHA = /^[0-9a-f]{40}$/i

/**
 * The tag of the latest release of `repo` and the commit SHA it resolves to, null when the tag
 * does not resolve to a commit.
 *
 * @returns {Promise<{ tag: string, commit: string | null }>}
 */
export const getLatestReleaseRevision = async (repo, github) => {
  const latest = await github.getJson(`/repos/${repo}/releases/latest`)
  if (latest.status !== 200) throw new Error(`${repo} has no published release`)
  const tag = latest.body.tag_name
  return { tag, commit: await resolveTagCommit(repo, tag, github) }
}

/**
 * Reads the source at the release commit or tag, fetched as `revision.mjs` fetches a repository of
 * another author, as an internal plugin's folder is read: its dependencies, their known
 * vulnerabilities, its network use and its stories. Null where git is not installed or the
 * revision cannot be fetched or breaks a limit.
 */
export const inspectRelease = async ({
  repo,
  tag,
  commitSha = null,
  json,
  readers,
  remote = getGitHubRemote(repo),
}) => {
  if (!findTool('git')) return null
  const work = mkdtempSync(join(tmpdir(), 'plugin-source-'))
  try {
    let dir
    try {
      const ref = commitSha && COMMIT_SHA.test(commitSha) ? commitSha : `refs/tags/${tag}`
      dir = fetchSource(work, remote, ref).dir
    } catch (error) {
      console.warn(`::warning::${repo}@${commitSha ?? tag}: ${error.message}`)
      return null
    }
    return await inspectSource({ dir, lockRoot: dir, json, readers })
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}

/** The default checks that need outside tools; a test passes its own. */
export const DEFAULT_VERIFIERS = {
  canVerifyAttestation: () => findTool('gh') !== null,
  verifyAttestation,
  inspectRelease,
}

const normalizeAttestationResult = (result) =>
  result && typeof result === 'object' && 'check' in result
    ? { check: result.check, provenance: result.provenance ?? null }
    : { check: result, provenance: null }

const summarizeAttestations = (results, canVerify) => {
  if (!canVerify) {
    return {
      check: createCheck('attestation', 'skipped', 'gh is not installed.'),
      provenance: null,
    }
  }
  if (results.length === 0) {
    return { check: createCheck('attestation', 'skipped', 'No artifacts.'), provenance: null }
  }
  const checks = results.map((one) => one.check)
  const failed = checks.find((one) => one.status === 'fail')
  if (failed) return { check: failed, provenance: null }
  if (!checks.every((one) => one.status === 'pass')) return { check: checks[0], provenance: null }

  const provenances = results.map((one) => one.provenance).filter(Boolean)
  const first = provenances[0] ?? null
  if (
    first &&
    provenances.some((one) => one.commit !== first.commit || one.signerUri !== first.signerUri)
  ) {
    return {
      check: createCheck(
        'attestation',
        'fail',
        'Artifacts do not share the same verified build provenance.',
      ),
      provenance: null,
    }
  }
  return {
    check: createCheck(
      'attestation',
      'pass',
      `${checks.length} artifacts with verified provenance.`,
    ),
    provenance: first,
  }
}

const describeArtifacts = async ({
  release,
  repo,
  commitSha,
  trustedSigners,
  predicateTypes,
  runnerEnvironments,
  repoId,
  ownerId,
  github,
  verifiers,
}) => {
  const artifacts = []
  const attestations = []
  const canVerify = verifiers.canVerifyAttestation()
  const work = mkdtempSync(join(tmpdir(), 'plugin-artifacts-'))
  try {
    for (const asset of release.assets ?? []) {
      const target = readArtifactPlatform(asset.name)
      if (!target) continue
      let sha256 = asset.digest?.startsWith('sha256:') ? asset.digest.slice('sha256:'.length) : null
      if (sha256 === null || canVerify) {
        const bytes = await github.getBytes(asset.browser_download_url)
        sha256 = getSha256(bytes)
        const file = join(work, asset.name)
        writeFileSync(file, bytes)
        if (canVerify) {
          const verified = await verifiers.verifyAttestation({
            repo,
            file,
            commitSha,
            trustedSigners,
            ...(predicateTypes ? { predicateTypes } : {}),
            ...(runnerEnvironments ? { runnerEnvironments } : {}),
            repoId,
            ownerId,
          })
          attestations.push(normalizeAttestationResult(verified))
        }
      }
      artifacts.push({
        name: asset.name,
        ...target,
        size: asset.size,
        sha256,
        url: asset.browser_download_url,
      })
    }
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
  const { check: attestation, provenance } = summarizeAttestations(attestations, canVerify)
  return { artifacts, attestation, provenance }
}

const readScreenshots = async (source, tag, github, outDir) => {
  const listing = await github.getJson(
    `/repos/${source.repo}/contents/screenshots?ref=${encodeURIComponent(tag)}`,
  )
  if (listing.status !== 200 || !Array.isArray(listing.body)) return []
  const names = listing.body.filter((one) => one.type === 'file').map((one) => one.name)
  const getPath = (name) => `${REGISTRY_PATH}/${source.id}/screenshots/${name}`
  const screenshots = pairScreenshots(names, getPath)
  const kept = new Set(screenshots.flatMap((one) => [one.light, one.dark]).filter(Boolean))
  const folder = join(outDir, source.id, 'screenshots')
  for (const file of listing.body) {
    if (!kept.has(getPath(file.name))) continue
    mkdirSync(folder, { recursive: true })
    writeFileSync(join(folder, file.name), await github.getBytes(file.download_url))
  }
  return screenshots
}

const readChangelog = async (repo, github) => {
  const releases = await github.getJson(`/repos/${repo}/releases?per_page=${RELEASES_KEPT}`)
  if (releases.status !== 200) return []
  return releases.body
    .filter((one) => !one.draft)
    .map((one) => ({
      version: one.tag_name.replace(/^v/, ''),
      date: one.published_at,
      notes: one.body ?? '',
    }))
}

const writeQualityFile = (dir, file) => {
  const path = join(dir, getPluginQualityFile(file.pluginId))
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, formatQualityFile(file))
}

const readJsonFile = (bytes) => {
  if (bytes === null) return null
  try {
    return JSON.parse(bytes.toString('utf8'))
  } catch {
    return null
  }
}

/**
 * The entry of an external plugin, or the previous entry when its latest release is unchanged.
 * Screenshots are written under `outDir/<id>/screenshots/`, which is published at
 * `plugins/registry/`, and the `quality.json` of the release, as `readQualityFile` reads it, under
 * `qualityOutDir/catalog/<id>/quality.json`, which is published at `plugins/`.
 *
 * @param {{ id: string, repo: string, author: string }} source - a row of `tools/plugin-registry/registry.json`
 * @param {object} context
 * @param {ReturnType<typeof createGitHub>} context.github
 * @param {Map<string, object>} context.previousById - the entries of the previous registry
 * @param {Map<string, number>} context.knownSizes - download sizes by SHA-256
 * @param {(url: string) => Promise<number | null>} context.getSize
 * @param {string} context.outDir - the folder the registry is written to
 * @param {string | null} [context.qualityOutDir] - the folder the quality file is written to
 * @param {typeof DEFAULT_VERIFIERS} [context.verifiers]
 * @param {ReturnType<typeof import('./source.mjs').createSourceReaders>} context.readers - the
 *   license and vulnerability readers
 * @returns {Promise<object>} the registry entry
 */
/** Whether a previously stored entry still satisfies the current attestation policy and source IDs. */
export const isStoredAttestationValid = (previous, policy, source) => {
  const check = (previous?.checks ?? []).find((one) => one.id === 'attestation')
  if (check && check.status !== 'pass') return false
  const { trustedSigners = [], predicateTypes, runnerEnvironments } = policy
  const provenance = previous?.provenance
  if (!provenance) return trustedSigners.length === 0
  if (!provenance.signerUri || !provenance.commit) return false
  if (!trustedSigners.includes(provenance.signerUri)) return false
  if (
    provenance.predicateType &&
    predicateTypes &&
    !predicateTypes.includes(provenance.predicateType)
  ) {
    return false
  }
  if (
    provenance.runnerEnvironment &&
    runnerEnvironments &&
    !runnerEnvironments.includes(provenance.runnerEnvironment)
  ) {
    return false
  }
  if (source?.repoId && provenance.repoId && String(source.repoId) !== String(provenance.repoId)) {
    return false
  }
  if (
    source?.ownerId &&
    provenance.ownerId &&
    String(source.ownerId) !== String(provenance.ownerId)
  ) {
    return false
  }
  return true
}

const listReleaseAssetSnapshot = (release) =>
  (release.assets ?? [])
    .filter((asset) => readArtifactPlatform(asset.name) !== null)
    .map((asset) => ({
      name: asset.name,
      size: asset.size ?? null,
      digest: asset.digest ?? null,
    }))
    .sort((a, b) => a.name.localeCompare(b.name))

const isReleaseUnchanged = (previous, release, commitSha, policy, source) => {
  if (!previous) return false
  if (previous.source?.tag !== release.tag_name) return false
  if (previous.updatedAt !== release.published_at) return false
  if ((previous.source?.commit ?? null) !== (commitSha ?? null)) return false
  if (!isStoredAttestationValid(previous, policy, source)) return false
  const currentAssets = listReleaseAssetSnapshot(release)
  const previousAssets = (previous.artifacts ?? [])
    .map((one) => ({
      name: one.name,
      size: one.size ?? null,
      digest: one.sha256 ? `sha256:${one.sha256}` : null,
    }))
    .sort((a, b) => a.name.localeCompare(b.name))
  if (currentAssets.length !== previousAssets.length) return false
  return currentAssets.every((asset, index) => {
    const held = previousAssets[index]
    if (asset.name !== held.name || asset.size !== held.size) return false
    if (!asset.digest || !held.digest || asset.digest !== held.digest) return false
    return true
  })
}

/** The registry entry of an external plugin, or null when its manifest says isPublic false. */
export const collectExternal = async (source, context) => {
  const {
    github,
    outDir,
    verifiers = DEFAULT_VERIFIERS,
    trustedSigners = [],
    predicateTypes,
    runnerEnvironments,
  } = context
  const policy = { trustedSigners, predicateTypes, runnerEnvironments }
  const previous = context.previousById.get(source.id)
  const canReusePrevious = Boolean(previous) && isStoredAttestationValid(previous, policy, source)
  const latest = await github.getJson(
    `/repos/${source.repo}/releases/latest`,
    canReusePrevious ? previous.source.etag : undefined,
  )
  if (latest.status === 304 && canReusePrevious) {
    if (!previous.source.commit) return previous
    const currentCommit = await resolveTagCommit(source.repo, previous.source.tag, github)
    if (currentCommit === previous.source.commit) return previous
    const refreshed = await github.getJson(`/repos/${source.repo}/releases/latest`)
    if (refreshed.status !== 200) throw new Error(`${source.repo} has no published release`)
    latest.status = refreshed.status
    latest.etag = refreshed.etag
    latest.body = refreshed.body
  }
  if (latest.status !== 200) throw new Error(`${source.repo} has no published release`)
  const release = latest.body
  const tag = release.tag_name
  const commitSha = await resolveTagCommit(source.repo, tag, github)
  if (isReleaseUnchanged(previous, release, commitSha, policy, source)) {
    return { ...previous, source: { ...previous.source, etag: latest.etag } }
  }

  const ref = commitSha ?? tag
  const manifestBytes = await github.getFile(source.repo, ref, 'manifest.json')
  if (manifestBytes === null) throw new Error(`${source.repo}@${ref} has no manifest.json`)
  const { manifest, warnings } = parseManifest(
    manifestBytes.toString('utf8'),
    `${source.repo}@${ref}/manifest.json`,
  )
  const json = toManifestJson(manifest)
  if (json.id !== source.id) {
    throw new Error(
      `${source.repo}@${ref} declares the id ${json.id}, the registry lists ${source.id}`,
    )
  }
  if (!isManifestPublic(manifest)) return null
  const fields = describeManifest(json)
  const readmeBytes = await github.getFile(source.repo, ref, 'README.md')
  const readme = splitReadme(readmeBytes === null ? null : readmeBytes.toString('utf8'))
  const repository = await github.getJson(`/repos/${source.repo}`)
  const spdx = repository.body?.license?.spdx_id
  const license = spdx && spdx !== 'NOASSERTION' ? spdx : null
  const screenshots = await readScreenshots(source, ref, github, outDir)
  const repoId = source.repoId ?? previous?.source?.repoId ?? previous?.provenance?.repoId ?? null
  const ownerId =
    source.ownerId ?? previous?.source?.ownerId ?? previous?.provenance?.ownerId ?? null
  const { artifacts, attestation, provenance } = await describeArtifacts({
    release,
    repo: source.repo,
    commitSha,
    trustedSigners,
    predicateTypes,
    runnerEnvironments,
    repoId,
    ownerId,
    github,
    verifiers,
  })
  const learnedRepoId = provenance?.repoId ?? repoId
  const learnedOwnerId = provenance?.ownerId ?? ownerId
  const permissionsAdded = listAddedPermissions(fields, previous)
  const updatedAt = release.published_at ?? null
  const qualityFile = readQualityFile(
    readJsonFile(await github.getFile(source.repo, ref, 'quality.json')),
    source.id,
  )
  const quality = getQuality(qualityFile, 'author', qualityFile?.tests)
  const inspected = await verifiers.inspectRelease({
    repo: source.repo,
    tag,
    commitSha,
    json,
    readers: context.readers,
  })
  const scan = inspected?.scan ?? {
    vulnerabilities: null,
    reason: 'The source could not be cloned.',
  }

  const entry = {
    ...fields,
    source: {
      kind: 'external',
      repo: source.repo,
      url: `https://github.com/${source.repo}`,
      tag,
      ...(commitSha ? { commit: commitSha } : {}),
      ...(learnedRepoId ? { repoId: learnedRepoId } : {}),
      ...(learnedOwnerId ? { ownerId: learnedOwnerId } : {}),
      etag: latest.etag,
    },
    author: source.author,
    contributors: [],
    license,
    platforms: [...new Set(artifacts.map((one) => one.platform))].sort(),
    readme: readme && { intro: readme.intro, text: readme.text },
    screenshots,
    changelog: await readChangelog(source.repo, github),
    updatedAt,
    downloads: await describeDownloads(json.dependencies, context.knownSizes, context.getSize),
    permissionsAdded,
    artifacts,
    provenance,
    dependencies: inspected?.dependencies ?? { packages: [], indirect: { go: 0, npm: 0 } },
    vulnerabilities: scan.vulnerabilities ?? [],
    checks: [
      checkManifest(warnings),
      checkLicense(license),
      checkReadme(readme),
      checkScreenshots(screenshots),
      checkAddedPermissions(permissionsAdded),
      checkArtifacts(artifacts),
      attestation,
      checkHasTests(quality?.tests),
      checkMutationScore(quality?.targets),
      inspected && checkStories(inspected.stories),
      inspected && checkNetwork(inspected.network),
      checkVulnerabilities(scan),
    ].filter(Boolean),
    quality,
  }
  if (qualityFile && context.qualityOutDir) writeQualityFile(context.qualityOutDir, qualityFile)
  return entry
}
