/**
 * The registry document: its sources, its content hash and the check that internal and external
 * plugins do not collide.
 */
import { createHash } from 'node:crypto'
import { existsSync, readFileSync } from 'node:fs'
import { DEFAULT_PREDICATE_TYPES, DEFAULT_RUNNER_ENVIRONMENTS } from './attestation.mjs'
import { OFFICIAL_PREFIX } from './entry.mjs'

/** The version of the registry document's shape. */
export const REGISTRY_SCHEMA = 1

/** The GitHub owner whose repositories may publish plugins under the official id prefix. */
export const OFFICIAL_OWNER = 'jiva-studio'

/** Keys whose values change without the catalog changing; the content hash leaves them out. */
const VOLATILE_KEYS = new Set(['generatedAt', 'contentHash', 'measuredAt', 'etag'])

const REPO = /^[A-Za-z0-9-]+\/[A-Za-z0-9._-]+$/
const SIGNER_URI =
  /^https:\/\/github\.com\/[A-Za-z0-9-]+\/[A-Za-z0-9._-]+\/\.github\/workflows\/[A-Za-z0-9._-]+@.+$/
const NUMERIC_ID = /^[0-9]+$/

/**
 * The external sources listed in `file`: `{ "external": [{ "id", "repo", "author", "repoId"?, "ownerId"? }] }`.
 * A missing file lists none.
 *
 * @param {string} file
 * @returns {{ id: string, repo: string, author: string, repoId: string | null, ownerId: string | null }[]}
 */
export const readSources = (file) => {
  if (!existsSync(file)) return []
  const document = JSON.parse(readFileSync(file, 'utf8'))
  const rows = document?.external
  if (!Array.isArray(rows)) throw new Error(`${file} has no "external" list`)
  for (const row of rows) {
    if (typeof row?.id !== 'string' || row.id === '') throw new Error(`${file}: a row has no id`)
    if (typeof row.repo !== 'string' || !REPO.test(row.repo)) {
      throw new Error(`${file}: ${row.id} has no repository of the form owner/name`)
    }
    if (typeof row.author !== 'string' || row.author === '') {
      throw new Error(`${file}: ${row.id} has no author`)
    }
    if (row.id.startsWith(OFFICIAL_PREFIX) && row.repo.split('/')[0] !== OFFICIAL_OWNER) {
      throw new Error(`${file}: ${row.id} uses ${OFFICIAL_PREFIX} from outside ${OFFICIAL_OWNER}`)
    }
    if (row.repoId !== undefined && !NUMERIC_ID.test(String(row.repoId))) {
      throw new Error(`${file}: ${row.id} has a non-numeric repoId`)
    }
    if (row.ownerId !== undefined && !NUMERIC_ID.test(String(row.ownerId))) {
      throw new Error(`${file}: ${row.id} has a non-numeric ownerId`)
    }
  }
  return rows.map(({ id, repo, author, repoId, ownerId }) => ({
    id,
    repo,
    author,
    repoId: repoId === undefined ? null : String(repoId),
    ownerId: ownerId === undefined ? null : String(ownerId),
  }))
}

const readNonEmptyStrings = (rows, label) => {
  if (!Array.isArray(rows) || !rows.every((one) => typeof one === 'string' && one.trim() !== '')) {
    throw new Error(`${label} must be a list of non-empty strings`)
  }
  return rows
}

/**
 * The attestation verification policy listed in `file`: `trustedSigners`, `predicateTypes` and
 * `runnerEnvironments`. A missing file returns no trusted signers with default predicate types
 * and runner environments.
 *
 * @param {string} file
 * @returns {{ trustedSigners: string[], predicateTypes: string[], runnerEnvironments: string[] }}
 */
export const readAttestationPolicy = (file) => {
  const defaults = {
    trustedSigners: [],
    predicateTypes: [...DEFAULT_PREDICATE_TYPES],
    runnerEnvironments: [...DEFAULT_RUNNER_ENVIRONMENTS],
  }
  if (!existsSync(file)) return defaults
  const document = JSON.parse(readFileSync(file, 'utf8'))
  const section = document?.attestation ?? {}
  const signers = section.trustedSigners ?? document?.trustedSigners ?? []
  if (
    !Array.isArray(signers) ||
    !signers.every((uri) => typeof uri === 'string' && SIGNER_URI.test(uri))
  ) {
    throw new Error(`${file}: "trustedSigners" must be a list of GitHub workflow signer URIs`)
  }
  return {
    trustedSigners: signers,
    predicateTypes:
      section.predicateTypes === undefined
        ? defaults.predicateTypes
        : readNonEmptyStrings(section.predicateTypes, `${file}: "attestation.predicateTypes"`),
    runnerEnvironments:
      section.runnerEnvironments === undefined
        ? defaults.runnerEnvironments
        : readNonEmptyStrings(
            section.runnerEnvironments,
            `${file}: "attestation.runnerEnvironments"`,
          ),
  }
}

/**
 * The ids the catalog features, in order, listed in `file`: `{ "featured": ["<id>", …] }`. A
 * missing file or list features none.
 *
 * @param {string} file
 * @returns {string[]}
 */
export const readFeaturedIds = (file) => {
  if (!existsSync(file)) return []
  const rows = JSON.parse(readFileSync(file, 'utf8'))?.featured ?? []
  if (!Array.isArray(rows) || !rows.every((id) => typeof id === 'string' && id !== '')) {
    throw new Error(`${file}: "featured" is not a list of plugin ids`)
  }
  return rows
}

/**
 * The revoked plugin entries listed in `file`: `{ "revoked": [{ "id", "version", "reason" }] }`.
 * A missing file or list revokes none.
 *
 * @param {string} file
 * @returns {{ id: string, version: string, reason: string }[]}
 */
export const readRevokedEntries = (file) => {
  if (!existsSync(file)) return []
  const rows = JSON.parse(readFileSync(file, 'utf8'))?.revoked ?? []
  if (!Array.isArray(rows)) throw new Error(`${file}: "revoked" is not a list`)
  for (const row of rows) {
    if (typeof row?.id !== 'string' || row.id === '') {
      throw new Error(`${file}: a revoked entry has no id`)
    }
    if (typeof row.version !== 'string' || row.version === '') {
      throw new Error(`${file}: revoked ${row.id} has no version`)
    }
    if (typeof row.reason !== 'string' || row.reason === '') {
      throw new Error(`${file}: revoked ${row.id} has no reason`)
    }
  }
  return rows.map(({ id, version, reason }) => ({ id, version, reason }))
}

/** Whether `id` at `version` matches an entry in `revoked` (exact version or `"*"`). */
export const isPluginRevoked = (revoked, id, version) =>
  revoked.some((entry) => entry.id === id && (entry.version === '*' || entry.version === version))

/**
 * Throws when a featured id is not the id of a plugin of the registry.
 *
 * @param {string[]} featured
 * @param {{ id: string }[]} plugins
 */
export const assertFeaturedKnown = (featured, plugins) => {
  const ids = new Set(plugins.map((one) => one.id))
  const unknown = featured.filter((id) => !ids.has(id))
  if (unknown.length > 0) throw new Error(`featured ${unknown.join(', ')} is not in the registry`)
}

/**
 * Throws when an external source repeats an id, or takes the id or the folder name of an internal
 * plugin.
 *
 * @param {{ id: string, repo: string }[]} sources
 * @param {{ id: string, folder: string }[]} internals
 */
export const assertNoCollision = (sources, internals) => {
  const ids = new Set(internals.map((one) => one.id))
  const folders = new Set(internals.map((one) => one.folder))
  const seen = new Set()
  for (const source of sources) {
    const name = source.repo.split('/')[1]
    if (ids.has(source.id))
      throw new Error(`external ${source.id} has the id of an internal plugin`)
    if (folders.has(source.id) || folders.has(name)) {
      throw new Error(
        `external ${source.id} (${source.repo}) has the name of an internal plugin folder`,
      )
    }
    if (seen.has(source.id)) throw new Error(`external ${source.id} is listed twice`)
    seen.add(source.id)
  }
}

const stripVolatile = (value) => {
  if (Array.isArray(value)) return value.map(stripVolatile)
  if (value === null || typeof value !== 'object') return value
  return Object.fromEntries(
    Object.keys(value)
      .filter((key) => !VOLATILE_KEYS.has(key))
      .sort()
      .map((key) => [key, stripVolatile(value[key])]),
  )
}

/** The SHA-256 of a registry's content, without the generation time, measurement times and ETags. */
export const getContentHash = (registry) =>
  createHash('sha256')
    .update(JSON.stringify(stripVolatile(registry)))
    .digest('hex')

/**
 * The registry document of `plugins`, ordered by id, the ids the catalog features and the revoked
 * plugin versions, which an application checks against the version it has installed.
 *
 * @param {object[]} plugins - the entries
 * @param {string} generatedAt - ISO time
 * @param {string[]} [featured] - plugin ids, in the order the catalog shows them
 * @param {{ id: string, version: string, reason: string }[]} [revoked] - the revoked versions,
 *   `"*"` for every version of a plugin
 * @param {{ digest: string, check: object, provenance: object | null } | null} [verifiedRelease] - the
 *   last verification of the builds of a Numen release that passed
 */
export const createRegistry = (
  plugins,
  generatedAt,
  featured = [],
  revoked = [],
  verifiedRelease = null,
) => {
  const body = {
    schema: REGISTRY_SCHEMA,
    featured,
    revoked,
    verifiedRelease,
    plugins: [...plugins].sort((a, b) => a.id.localeCompare(b.id)),
  }
  return {
    schema: REGISTRY_SCHEMA,
    generatedAt,
    contentHash: getContentHash(body),
    featured,
    revoked,
    verifiedRelease,
    plugins: body.plugins,
  }
}

/** The text a registry file holds. */
export const formatRegistry = (registry) => `${JSON.stringify(registry, null, 2)}\n`
