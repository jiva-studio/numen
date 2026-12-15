#!/usr/bin/env node
/**
 * The downloads storage zone (dl.numen.md) as the registry and the quality files use it: read an
 * object, write a file or a folder, merge a quality file, and purge served URLs.
 *
 *   node storage.mjs get <remote path> <local file>       absent object: no file, exit 0
 *   node storage.mjs put <local file or folder> <remote path>
 *   node storage.mjs merge-quality <mutation|coverage> <local file>
 *   node storage.mjs purge <remote path>...
 *
 * Environment: BUNNY_STORAGE_ENDPOINT, BUNNY_STORAGE_ZONE, BUNNY_STORAGE_KEY; `merge-quality` and
 * `purge` also BUNNY_API_KEY and BUNNY_SERVED_FROM, and purge nothing when either is empty.
 */
import { mkdirSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  QUALITY_KINDS,
  formatQualityFile,
  getPluginQualityPath,
  groupEntriesByPlugin,
  mergePluginQualityFile,
} from '../shared/plugin-quality.mjs'
import { PLUGINS_DIR, readPluginIdsByFolder } from '../shared/manifests.mjs'

/** The zone named by the environment; an error names each missing variable. */
export const getStorage = (env = process.env) => {
  const names = ['BUNNY_STORAGE_ENDPOINT', 'BUNNY_STORAGE_ZONE', 'BUNNY_STORAGE_KEY']
  const missing = names.filter((name) => !env[name])
  if (missing.length > 0) throw new Error(`storage is not configured: ${missing.join(', ')}`)
  return {
    base: `https://${env.BUNNY_STORAGE_ENDPOINT}/${env.BUNNY_STORAGE_ZONE}`,
    key: env.BUNNY_STORAGE_KEY,
  }
}

/** The bytes of the object at `path`, or null when the zone has none. */
export const readObject = async (storage, path, fetcher = fetch) => {
  const response = await fetcher(`${storage.base}/${path}`, { headers: { AccessKey: storage.key } })
  if (response.status === 404) return null
  if (!response.ok) throw new Error(`reading ${path} was answered with ${response.status}`)
  return Buffer.from(await response.arrayBuffer())
}

/** Writes `body` to the object at `path`. */
export const writeObject = async (storage, path, body, fetcher = fetch) => {
  const response = await fetcher(`${storage.base}/${path}`, {
    method: 'PUT',
    headers: { AccessKey: storage.key, 'Content-Type': 'application/octet-stream' },
    body,
  })
  if (!response.ok) throw new Error(`writing ${path} was answered with ${response.status}`)
}

/** Every file under `dir`, as paths relative to it with forward slashes. */
export const listFiles = (dir) =>
  readdirSync(dir, { recursive: true })
    .map((one) => join(dir, String(one)))
    .filter((file) => statSync(file).isFile())
    .map((file) => relative(dir, file).split(sep).join('/'))
    .sort()

/**
 * `files` in upload order: those in subfolders first, then those at the top. A file at the top of
 * a published folder, as the registry's latest.json, names files below it, which are then in place
 * before it is replaced.
 *
 * @param {string[]} files - paths relative to the folder, with forward slashes
 */
export const orderUploads = (files) => [
  ...files.filter((file) => file.includes('/')),
  ...files.filter((file) => !file.includes('/')),
]

/**
 * Whether a path of the zone is served under `servedFrom`. Only a 404 is absent: another failed
 * answer, or none, counts as published and warns, so a check that cannot be made reads nothing
 * again.
 *
 * @param {string} servedFrom - the served root of the zone
 * @param {typeof fetch} [fetcher]
 * @returns {(path: string) => Promise<boolean>}
 */
export const createPublishedCheck = (servedFrom, fetcher = fetch) => {
  const base = servedFrom.replace(/\/+$/, '')
  return async (path) => {
    try {
      const response = await fetcher(`${base}/${path}`, { method: 'HEAD' })
      if (response.status === 404) return false
      if (!response.ok) console.warn(`::warning::${path} was answered with ${response.status}`)
      return true
    } catch (error) {
      console.warn(`::warning::${path}: ${error.message}`)
      return true
    }
  }
}

/** Purges the served copies of `paths`; nothing happens without an API key and a served base. */
export const purgePaths = async (paths, env = process.env, fetcher = fetch) => {
  const servedFrom = env.BUNNY_SERVED_FROM?.replace(/\/+$/, '')
  if (!env.BUNNY_API_KEY || !servedFrom) return []
  const urls = paths.map((path) => `${servedFrom}/${path}`)
  for (const url of urls) {
    const response = await fetcher(`https://api.bunny.net/purge?url=${encodeURIComponent(url)}`, {
      method: 'POST',
      headers: { AccessKey: env.BUNNY_API_KEY },
    })
    if (!response.ok) throw new Error(`purging ${url} was answered with ${response.status}`)
  }
  return urls
}

const getObject = async (remote, local) => {
  const body = await readObject(getStorage(), remote)
  if (body === null) {
    console.log(`${remote}: absent`)
    return
  }
  mkdirSync(dirname(local), { recursive: true })
  writeFileSync(local, body)
  console.log(`${remote}: ${body.length} bytes to ${local}`)
}

const putObjects = async (local, remote) => {
  const storage = getStorage()
  if (statSync(local).isFile()) {
    await writeObject(storage, remote, readFileSync(local))
    console.log(`put ${remote}`)
    return
  }
  for (const file of orderUploads(listFiles(local))) {
    await writeObject(storage, `${remote}/${file}`, readFileSync(join(local, file)))
    console.log(`put ${remote}/${file}`)
  }
}

/**
 * Merges `measured` into the quality file of each measured plugin
 * (`plugins/catalog/<plugin-id>/quality.json`), then purges every written path. A failed write
 * purges the paths written before it and rethrows.
 *
 * @param {object} options
 * @param {'mutation' | 'coverage'} options.kind
 * @param {{ measuredAt: string, targets: { target: string }[] }} options.measured
 * @param {{ base: string, key: string }} options.storage
 * @param {string} [options.pluginsDir]
 * @param {NodeJS.ProcessEnv} [options.env]
 * @param {typeof fetch} [options.fetcher]
 */
export const mergeQualityObjects = async ({
  kind,
  measured,
  storage,
  pluginsDir = PLUGINS_DIR,
  env = process.env,
  fetcher = fetch,
}) => {
  if (!QUALITY_KINDS.includes(kind)) throw new Error(`no quality kind called ${kind}`)
  const writtenPaths = []
  try {
    const idsByFolder = readPluginIdsByFolder(pluginsDir)
    for (const [pluginId, entries] of groupEntriesByPlugin(measured.targets, idsByFolder)) {
      const path = getPluginQualityPath(pluginId)
      const existing = await readObject(storage, path, fetcher)
      const document = mergePluginQualityFile(
        pluginId,
        kind,
        existing === null ? null : JSON.parse(existing.toString('utf8')),
        entries,
        measured.measuredAt,
      )
      await writeObject(storage, path, formatQualityFile(document), fetcher)
      writtenPaths.push(path)
    }
  } catch (error) {
    await purgePaths(writtenPaths, env, fetcher).catch((purgeError) =>
      console.error(`purge after a failed write: ${purgeError.message}`),
    )
    throw error
  }
  const purged = await purgePaths(writtenPaths, env, fetcher)
  return { paths: writtenPaths, purged }
}

const mergeQuality = async (kind, local) => {
  const measured = JSON.parse(readFileSync(local, 'utf8'))
  const { paths, purged } = await mergeQualityObjects({ kind, measured, storage: getStorage() })
  console.log(`${kind}: ${measured.targets.length} targets measured, ${paths.length} plugin files`)
  for (const path of paths) console.log(`put ${path}`)
  for (const url of purged) console.log(`purged ${url}`)
}

const COMMANDS = {
  get: ([remote, local]) => getObject(remote, local),
  put: ([local, remote]) => putObjects(local, remote),
  'merge-quality': ([kind, local]) => mergeQuality(kind, local),
  purge: async (paths) => {
    for (const url of await purgePaths(paths)) console.log(`purged ${url}`)
  },
}

const main = async () => {
  const [command, ...args] = process.argv.slice(2)
  const run = COMMANDS[command]
  if (!run) throw new Error(`usage: storage.mjs ${Object.keys(COMMANDS).join('|')} ...`)
  await run(args)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
