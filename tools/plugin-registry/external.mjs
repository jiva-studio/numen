/**
 * The registry entry of a plugin published from its own GitHub repository.
 *
 * The repository follows `docs/plugins/registry.md`: `manifest.json`, `README.md` and
 * `screenshots/` at the tag of its latest GitHub release, platform artifacts on that release, and
 * an optional `quality.json`. The latest release is asked for with the ETag of the previous
 * registry. An unchanged release keeps the previous entry and downloads nothing but its source,
 * whose dependencies are scanned again: the answer is 304, or it names the same tag and
 * publication time (the ETag also changes with download counts).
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
  resolveReadmeLinks,
  splitReadme,
  toManifestJson,
} from './entry.mjs'
import {
  REGISTRY_PATH,
  createGitHub,
  getLatestReleaseRevision,
  readArtifactPlatform,
  readChangelog,
  readScreenshots,
  resolveTagCommit,
} from './github.mjs'
import { getQuality } from './quality.mjs'
import { fetchSource, getGitHubRemote } from './revision.mjs'
import { inspectSource, scanSource } from './source.mjs'

export {
  REGISTRY_PATH,
  createGitHub,
  getLatestReleaseRevision,
  readArtifactPlatform,
  resolveTagCommit,
}

const getSha256 = (bytes) => createHash('sha256').update(bytes).digest('hex')

/**
 * Verifies the build provenance of an artifact file with `gh attestation verify`; skipped where gh
 * is not installed.
 */
export const verifyAttestation = verifyFileAttestation

const COMMIT_SHA = /^[0-9a-f]{40}$/i

/**
 * Reads the source at the release commit or tag, fetched as `revision.mjs` fetches a repository of
 * another author, with `read`. Null where git is not installed or the revision cannot be fetched
 * or breaks a limit.
 */
const readReleaseSource = async ({ repo, tag, commitSha, remote }, read) => {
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
    return await read(dir)
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}

/**
 * Reads the source of a release as an internal plugin's folder is read: its dependencies, their
 * known vulnerabilities, its network use and its stories. Null where the source cannot be read.
 */
export const inspectRelease = ({
  repo,
  tag,
  commitSha = null,
  json,
  readers,
  remote = getGitHubRemote(repo),
}) =>
  readReleaseSource({ repo, tag, commitSha, remote }, (dir) =>
    inspectSource({ dir, lockRoot: dir, json, readers }),
  )

/**
 * Scans the dependencies of the source of a release for known vulnerabilities. Null where the
 * source cannot be read.
 */
export const scanRelease = ({
  repo,
  tag,
  commitSha = null,
  readers,
  remote = getGitHubRemote(repo),
}) =>
  readReleaseSource({ repo, tag, commitSha, remote }, (dir) =>
    scanSource({ dir, lockRoot: dir, readers }),
  )

/** The default checks that need outside tools; a test passes its own. */
export const DEFAULT_VERIFIERS = {
  canVerifyAttestation: () => findTool('gh') !== null,
  verifyAttestation,
  inspectRelease,
  scanRelease,
}

const UNREAD_SOURCE_SCAN = { vulnerabilities: null, reason: 'The source could not be cloned.' }

/**
 * The screenshots of an unchanged release: those of `previous` while each is published, else
 * read again from the release into the registry folder, so a run that stored the registry and
 * failed before its screenshots leaves none missing. Without `context.isPublished` nothing is
 * checked.
 */
const restoreScreenshots = async (previous, source, context) => {
  const { screenshots } = previous
  if (!context.isPublished || !screenshots) return screenshots
  const paths = screenshots.flatMap((one) => [one.light, one.dark]).filter(Boolean)
  const missing = []
  for (const path of paths) {
    if (!(await context.isPublished(path))) missing.push(path)
  }
  if (missing.length === 0) return screenshots
  console.warn(`::warning::${source.id}: ${missing.join(', ')} not published, read again`)
  const ref = previous.source.commit ?? previous.source.tag
  return readScreenshots(source, ref, context.github, context.outDir)
}

/**
 * The entry `previous` of an unchanged release with its vulnerabilities scanned again: a
 * vulnerability disclosed after the release was first read shows without a new release. Its
 * screenshots are read again when one is not published.
 */
const rescanPrevious = async (previous, source, context, etag) => {
  const { verifiers = DEFAULT_VERIFIERS } = context
  const scan =
    (await verifiers.scanRelease({
      repo: source.repo,
      tag: previous.source.tag,
      commitSha: previous.source.commit ?? null,
      readers: context.readers,
    })) ?? UNREAD_SOURCE_SCAN
  return {
    ...previous,
    source: { ...previous.source, etag },
    screenshots: await restoreScreenshots(previous, source, context),
    vulnerabilities: scan.vulnerabilities ?? previous.vulnerabilities ?? [],
    checks: (previous.checks ?? []).map((one) =>
      one.id === 'vulnerabilities' ? checkVulnerabilities(scan) : one,
    ),
  }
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

/**
 * The entry of an external plugin, or the previous entry when its latest release is unchanged,
 * or null when its manifest says isPublic false.
 */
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
    if (!previous.source.commit) {
      return rescanPrevious(previous, source, context, previous.source.etag)
    }
    const currentCommit = await resolveTagCommit(source.repo, previous.source.tag, github)
    if (currentCommit === previous.source.commit) {
      return rescanPrevious(previous, source, context, previous.source.etag)
    }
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
    return rescanPrevious(previous, source, context, latest.etag)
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
  const readme = splitReadme(
    resolveReadmeLinks(readmeBytes === null ? null : readmeBytes.toString('utf8'), {
      repo: source.repo,
      ref,
      folder: '',
    }),
  )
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
  const scan = inspected?.scan ?? UNREAD_SOURCE_SCAN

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
