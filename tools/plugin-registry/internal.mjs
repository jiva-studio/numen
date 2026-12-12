/**
 * The registry entry of a plugin of this repository: a folder of `plugins/` with a manifest.json.
 */
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { MANIFEST_FILE, readManifestFile } from '../shared/manifests.mjs'
import { runTool } from '../shared/tools.mjs'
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

const SIGNATURE_FILE = /\.(sigstore\.json|intoto\.jsonl|sha256|asc|sig|txt|md)$/i

const readVersionAtCommit = (root, commit, folder) => {
  if (!commit) return null
  const result = runTool(
    'git',
    ['-C', root, 'show', `${commit}:plugins/${folder}/${MANIFEST_FILE}`],
    {
      encoding: 'utf8',
    },
  )
  if (result.status !== 0) return null
  try {
    const parsed = JSON.parse(result.stdout)
    return typeof parsed?.version === 'string' ? parsed.version : null
  } catch {
    return null
  }
}

/**
 * Verifies the build provenance of every installable artifact in the latest Numen release once
 * per registry run. Internal plugins whose version matches that release inherit its provenance.
 */
export const verifyInternalRelease = async ({
  github,
  trustedSigners = [],
  predicateTypes,
  runnerEnvironments,
  verifiers = DEFAULT_VERIFIERS,
}) => {
  if (!verifiers.canVerifyAttestation()) {
    return {
      check: createCheck('attestation', 'skipped', 'gh is not installed.'),
      provenance: null,
    }
  }
  const latest = await github.getJson(`/repos/${INTERNAL_REPO}/releases/latest`)
  if (latest.status !== 200 || !latest.body) {
    return {
      check: createCheck('attestation', 'skipped', 'No published Numen release.'),
      provenance: null,
    }
  }
  const release = latest.body
  const assets = (release.assets ?? []).filter((one) => !SIGNATURE_FILE.test(one.name))
  if (assets.length === 0) {
    return {
      check: createCheck('attestation', 'skipped', 'No release artifact to verify.'),
      provenance: null,
    }
  }
  const commitSha = await resolveTagCommit(INTERNAL_REPO, release.tag_name, github)
  const work = mkdtempSync(join(tmpdir(), 'numen-release-'))
  try {
    let provenance = null
    for (const asset of assets) {
      const file = join(work, asset.name)
      writeFileSync(file, await github.getBytes(asset.browser_download_url))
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
    return {
      check: createCheck(
        'attestation',
        'pass',
        `${assets.length} release artifacts with verified provenance.`,
      ),
      provenance,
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
  const accounts = await context.getCommitAccounts(`plugins/${folder}`)
  const { changelog, updatedAt, contributors } = readInternalHistory(context.root, folder, accounts)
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
  const releaseProvenance = context.internalRelease?.provenance ?? null
  const shippedVersion = releaseProvenance
    ? readVersionAtCommit(context.root, releaseProvenance.commit, folder)
    : null
  const isInVerifiedRelease = shippedVersion !== null && shippedVersion === fields.version
  const internalProvenance = isInVerifiedRelease ? releaseProvenance : null
  const internalAttestation =
    context.internalRelease?.check &&
    (context.internalRelease.check.status !== 'pass' || isInVerifiedRelease)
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
