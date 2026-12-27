/**
 * The registry entry of a plugin of this repository: a folder of `plugins/` with a manifest.json.
 */
import { createHash } from 'node:crypto'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { MANIFEST_FILE, readManifestFile } from '../shared/manifests.mjs'
import { readInternalHistory } from './changelog.mjs'
import {
  checkAddedPermissions,
  checkHasTests,
  checkLicense,
  checkManifest,
  checkManualPages,
  checkMutationScore,
  checkNetwork,
  checkReadme,
  checkScreenshots,
  checkStories,
  checkVulnerabilities,
  createCheck,
} from './checks.mjs'
import { DEFAULT_VERIFIERS, resolveTagCommit } from './external.mjs'
import { describeDownloads } from './downloads.mjs'
import {
  describeManifest,
  listAddedPermissions,
  pairScreenshots,
  resolveReadmeLinks,
  splitReadme,
  toManifestJson,
} from './entry.mjs'
import { listManualPages } from './manual.mjs'
import { getQuality } from './quality.mjs'
import { inspectSource } from './source.mjs'
import { countTests } from './tests.mjs'

/** The repository the internal plugins are published from. */
export const INTERNAL_REPO = 'jiva-studio/numen'

/** The author of the internal plugins. */
export const INTERNAL_AUTHOR = 'Jiva Studio'

/** The platforms the application ships on; an internal plugin ships with it. */
export const APP_PLATFORMS = ['macos', 'windows', 'linux']

/** The SPDX id of the repository's LICENSE, or null when it is not the AGPL version 3. */
export const readRepositoryLicense = (root) => {
  const file = join(root, 'LICENSE')
  if (!existsSync(file)) return null
  const text = readFileSync(file, 'utf8')
  return text.includes('GNU AFFERO GENERAL PUBLIC LICENSE') && text.includes('Version 3')
    ? 'AGPL-3.0'
    : null
}

const readOptional = (file) => (existsSync(file) ? readFileSync(file, 'utf8') : null)

const listScreenshotFiles = (dir) => (existsSync(dir) ? readdirSync(dir).sort() : [])

const COMMITS_PAGE = 100

/**
 * The GitHub account of each commit of `repo` that touched `path`, by commit hash, from the commits
 * API; a commit whose email belongs to no account is absent.
 *
 * @param {{ getJson: (path: string) => Promise<{ status: number, body?: unknown }> }} github
 * @returns {Promise<Map<string, { login: string, avatarUrl: string | null }>>}
 */
export const listCommitAccounts = async (github, repo, path) => {
  const accounts = new Map()
  for (let page = 1; ; page += 1) {
    const query = `path=${encodeURIComponent(path)}&per_page=${COMMITS_PAGE}&page=${page}`
    const { status, body } = await github.getJson(`/repos/${repo}/commits?${query}`)
    if (status !== 200 || !Array.isArray(body)) return accounts
    for (const commit of body) {
      const login = commit?.author?.login
      if (typeof commit?.sha === 'string' && typeof login === 'string') {
        accounts.set(commit.sha, { login, avatarUrl: commit.author.avatar_url ?? null })
      }
    }
    if (body.length < COMMITS_PAGE) return accounts
  }
}

/** The feed of the newest stable release, which names every build and its address. */
export const RELEASE_FEED = 'https://dl.numen.md/releases/latest/latest.json'

const readReleaseFeed = async (github) => {
  try {
    return { feed: JSON.parse((await github.getBytes(RELEASE_FEED)).toString('utf8')) }
  } catch (error) {
    return { error: error.message }
  }
}

const getSha256 = (bytes) => createHash('sha256').update(bytes).digest('hex')

/** The digest of the commit, the builds and the policy of a verification, null when a build has no SHA-256. */
const getVerificationDigest = (commitSha, assets, policy) =>
  assets.every((one) => one.sha256)
    ? getSha256(JSON.stringify([commitSha, assets.map((one) => [one.url, one.sha256]), policy]))
    : null

/**
 * The commit the latest Numen release was built from, and the build provenance of every installable
 * artifact of that release. When `verified` covers the same commit, builds and policy, it is the
 * answer and no build is downloaded. An internal plugin of the release is listed at the version that
 * commit gives it, and inherits that provenance.
 *
 * @param {object} options
 * @param {{ digest: string, check: object, provenance: object | null } | null} [options.verified] -
 *   the last verification that passed
 * @returns {Promise<{ commit: string | null, check: object, provenance: object | null, verified?: object }>}
 */
export const verifyInternalRelease = async ({
  github,
  trustedSigners = [],
  predicateTypes,
  runnerEnvironments,
  verifiers = DEFAULT_VERIFIERS,
  verified = null,
}) => {
  const latest = await github.getJson(`/repos/${INTERNAL_REPO}/releases/latest`)
  if (latest.status !== 200 || !latest.body) {
    return {
      commit: null,
      check: createCheck('attestation', 'skipped', 'No published Numen release.'),
      provenance: null,
    }
  }
  const release = latest.body
  const commitSha = await resolveTagCommit(INTERNAL_REPO, release.tag_name, github)
  if (!commitSha) throw new Error(`the tag ${release.tag_name} resolves to no commit`)
  const builds = await verifyReleaseBuilds({
    github,
    release,
    commitSha,
    trustedSigners,
    predicateTypes,
    runnerEnvironments,
    verifiers,
    lastVerified: verified,
  })
  return { commit: commitSha, ...builds }
}

const verifyReleaseBuilds = async ({
  github,
  release,
  commitSha,
  trustedSigners,
  predicateTypes,
  runnerEnvironments,
  verifiers,
  lastVerified,
}) => {
  if (!verifiers.canVerifyAttestation()) {
    return {
      check: createCheck('attestation', 'skipped', 'gh is not installed.'),
      provenance: null,
    }
  }
  const { feed, error } = await readReleaseFeed(github)
  if (!feed) {
    return {
      check: createCheck('attestation', 'fail', `The release feed could not be read: ${error}`),
      provenance: null,
    }
  }
  if (`v${feed.version}` !== release.tag_name) {
    return {
      check: createCheck(
        'attestation',
        'skipped',
        `The release feed names ${feed.version}, not ${release.tag_name}.`,
      ),
      provenance: null,
    }
  }
  const assets = (feed.files ?? []).map((one) => ({
    name: one.url.split('/').at(-1),
    url: one.url,
    sha256: one.sha256 ?? null,
  }))
  if (assets.length === 0) {
    return {
      check: createCheck('attestation', 'skipped', 'No release artifact to verify.'),
      provenance: null,
    }
  }
  const digest = getVerificationDigest(commitSha, assets, {
    trustedSigners,
    predicateTypes,
    runnerEnvironments,
  })
  if (digest !== null && lastVerified?.digest === digest) {
    return {
      check: lastVerified.check,
      provenance: lastVerified.provenance,
      verified: lastVerified,
    }
  }
  const work = mkdtempSync(join(tmpdir(), 'numen-release-'))
  try {
    let provenance = null
    for (const asset of assets) {
      const file = join(work, asset.name)
      const bytes = await github.getBytes(asset.url)
      if (asset.sha256 && getSha256(bytes) !== asset.sha256) {
        return {
          check: createCheck(
            'attestation',
            'fail',
            `${asset.name} does not have the SHA-256 the release feed names.`,
          ),
          provenance: null,
        }
      }
      writeFileSync(file, bytes)
      const verified = await verifiers.verifyAttestation({
        repo: INTERNAL_REPO,
        file,
        commitSha,
        trustedSigners,
        ...(predicateTypes ? { predicateTypes } : {}),
        ...(runnerEnvironments ? { runnerEnvironments } : {}),
      })
      const normalized =
        verified && typeof verified === 'object' && 'check' in verified
          ? { check: verified.check, provenance: verified.provenance ?? null }
          : { check: verified, provenance: null }
      if (normalized.check.status !== 'pass') {
        return { check: normalized.check, provenance: null }
      }
      if (
        provenance &&
        normalized.provenance &&
        (normalized.provenance.commit !== provenance.commit ||
          normalized.provenance.signerUri !== provenance.signerUri)
      ) {
        return {
          check: createCheck(
            'attestation',
            'fail',
            'Release artifacts do not share the same verified build provenance.',
          ),
          provenance: null,
        }
      }
      provenance = provenance ?? normalized.provenance
    }
    const check = createCheck(
      'attestation',
      'pass',
      `${assets.length} release artifacts with verified provenance.`,
    )
    return {
      check,
      provenance,
      ...(digest === null ? {} : { verified: { digest, check, provenance } }),
    }
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}

/**
 * The entry of the plugin folder `folder`.
 *
 * @param {string} folder - the folder name under `plugins/`
 * @param {object} context
 * @param {string} context.root - the repository root
 * @param {string | null} context.license - the SPDX id of the repository
 * @param {Map<string, object>} context.previousById - the entries of the previous registry
 * @param {Map<string, number>} context.knownSizes - download sizes by SHA-256
 * @param {(url: string) => Promise<number | null>} context.getSize - the size of a file at a URL
 * @param {(path: string) => Promise<Map<string, { login: string, avatarUrl: string | null }>>} context.getCommitAccounts
 *   - the GitHub accounts of the commits that touched a path, by commit hash
 * @param {(pluginId: string) => Promise<object | null>} context.readQuality - the quality file of a
 *   plugin, as `readQualityFile` of `tools/shared/plugin-quality.mjs` reads it
 * @param {ReturnType<typeof import('./source.mjs').createSourceReaders>} context.readers - the
 *   license and vulnerability readers
 * @returns {Promise<object>} the registry entry
 */
export const collectInternal = async (folder, context) => {
  const dir = join(context.root, 'plugins', folder)
  const { manifest, warnings } = readManifestFile(join(dir, MANIFEST_FILE))
  const accounts = await context.getCommitAccounts(`plugins/${folder}`)
  const releaseCommit = context.internalRelease?.commit ?? null
  const released = releaseCommit
    ? readInternalHistory(context.root, folder, accounts, releaseCommit)
    : null
  const isInRelease = released !== null && released.version !== null
  const { version, changelog, updatedAt, contributors } = isInRelease
    ? released
    : readInternalHistory(context.root, folder, accounts)
  if (version === null) throw new Error(`plugins/${folder} has no commit`)
  manifest.version = version
  const json = toManifestJson(manifest)
  const fields = describeManifest(json)
  const readme = splitReadme(
    resolveReadmeLinks(readOptional(join(dir, 'README.md')), {
      repo: INTERNAL_REPO,
      ref: 'main',
      folder: `plugins/${folder}`,
    }),
  )
  const screenshots = pairScreenshots(
    listScreenshotFiles(join(dir, 'screenshots')),
    (name) => `plugins/${folder}/screenshots/${name}`,
  )
  const previous = context.previousById.get(fields.id)
  const permissionsAdded = listAddedPermissions(fields, previous)
  const downloads = await describeDownloads(json.dependencies, context.knownSizes, context.getSize)
  const tests = countTests(dir)
  const quality = getQuality(await context.readQuality(fields.id), 'numen', tests)
  const source = await inspectSource({
    dir,
    lockRoot: context.root,
    json,
    readers: context.readers,
  })
  const internalProvenance = isInRelease ? (context.internalRelease.provenance ?? null) : null
  const internalAttestation =
    context.internalRelease?.check &&
    (context.internalRelease.check.status !== 'pass' || isInRelease)
      ? context.internalRelease.check
      : null
  return {
    ...fields,
    source: {
      kind: 'internal',
      repo: INTERNAL_REPO,
      path: `plugins/${folder}`,
      url: `https://github.com/${INTERNAL_REPO}/tree/main/plugins/${folder}`,
    },
    author: INTERNAL_AUTHOR,
    contributors,
    license: context.license,
    platforms: APP_PLATFORMS,
    readme: readme && { intro: readme.intro, text: readme.text },
    screenshots,
    changelog,
    updatedAt,
    downloads,
    permissionsAdded,
    artifacts: [],
    provenance: internalProvenance,
    dependencies: source.dependencies,
    vulnerabilities: source.scan.vulnerabilities ?? [],
    checks: [
      checkManifest(warnings),
      checkLicense(context.license),
      checkReadme(readme),
      checkScreenshots(screenshots),
      checkAddedPermissions(permissionsAdded),
      internalAttestation,
      checkHasTests(tests),
      checkMutationScore(quality?.targets),
      checkStories(source.stories),
      checkManualPages(listManualPages(context.root, fields)),
      checkNetwork(source.network),
      checkVulnerabilities(source.scan),
    ].filter(Boolean),
    quality,
  }
}
