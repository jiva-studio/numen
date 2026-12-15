import { createHash } from 'node:crypto'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { pairScreenshots } from './entry.mjs'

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

/** The first 16 hex digits of the SHA-256 of `bytes`. */
const getContentId = (bytes) => createHash('sha256').update(bytes).digest('hex').slice(0, 16)

/**
 * The screenshots of an external plugin at `tag`, each written to
 * `<outDir>/<id>/screenshots/<content id>/<name>` and published at the same path under
 * REGISTRY_PATH. A screenshot that changes under the same name gets a new URL, so a CDN edge
 * cannot serve the old image for it.
 */
export const readScreenshots = async (source, tag, github, outDir) => {
  const listing = await github.getJson(
    `/repos/${source.repo}/contents/screenshots?ref=${encodeURIComponent(tag)}`,
  )
  if (listing.status !== 200 || !Array.isArray(listing.body)) return []
  const files = listing.body.filter((one) => one.type === 'file')
  const kept = new Set(
    pairScreenshots(
      files.map((one) => one.name),
      (name) => name,
    ).flatMap((one) => [one.light, one.dark]),
  )
  const paths = new Map()
  for (const file of files) {
    if (!kept.has(file.name)) continue
    const bytes = await github.getBytes(file.download_url)
    const contentId = getContentId(bytes)
    const folder = join(outDir, source.id, 'screenshots', contentId)
    mkdirSync(folder, { recursive: true })
    writeFileSync(join(folder, file.name), bytes)
    paths.set(file.name, `${REGISTRY_PATH}/${source.id}/screenshots/${contentId}/${file.name}`)
  }
  return pairScreenshots([...paths.keys()], (name) => paths.get(name))
}

/**
 * The screenshots of an unchanged release: those of `previous` while each is published, else
 * read again from the release into the registry folder, so a run that stored the registry and
 * failed before its screenshots leaves none missing. Without `context.isPublished` nothing is
 * checked.
 */
export const restoreScreenshots = async (previous, source, context) => {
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

export const readChangelog = async (repo, github) => {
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
