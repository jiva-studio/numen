/**
 * One revision of a repository of another author, fetched and written to a folder without running
 * anything it holds. The fetch is shallow, into a bare repository made without a template, with no
 * system or user git config, no credentials, no hooks, no submodules and no LFS; the objects are
 * checked on receipt. The files are written from the object database, not checked out, so no
 * filter, attribute or hook of the revision applies: only regular files are written, symbolic
 * links and submodules are left out, and a path that leaves the folder or enters `.git` is an
 * error.
 */
import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve, sep } from 'node:path'
import { runTool } from '../shared/tools.mjs'

/** The most files, bytes in all and bytes in one file a revision may hold. */
export const SOURCE_LIMITS = {
  maxFiles: 10_000,
  maxBytes: 64 * 1024 * 1024,
  maxFileBytes: 8 * 1024 * 1024,
}

/** A revision that breaks a limit of {@link SOURCE_LIMITS} or names a path outside its folder. */
export class RevisionError extends Error {}

const FETCH_TIMEOUT_MS = 5 * 60 * 1000

const COMMIT_SHA = /^[0-9a-f]{40}$/i

const TAG_REF = /^refs\/tags\/[^\s\0~^:?*[\\]+$/

const REGULAR_MODES = new Set(['100644', '100755'])

const PASSED_VARIABLES = [
  'PATH',
  'HOME',
  'TMPDIR',
  'SSL_CERT_FILE',
  'SSL_CERT_DIR',
  'NIX_SSL_CERT_FILE',
  'GIT_SSL_CAINFO',
  'HTTPS_PROXY',
  'https_proxy',
  'NO_PROXY',
  'no_proxy',
]

const getGitEnv = () => ({
  ...Object.fromEntries(
    PASSED_VARIABLES.filter((name) => process.env[name] !== undefined).map((name) => [
      name,
      process.env[name],
    ]),
  ),
  GIT_CONFIG_NOSYSTEM: '1',
  GIT_CONFIG_GLOBAL: '/dev/null',
  GIT_TERMINAL_PROMPT: '0',
  GIT_ASKPASS: '',
  SSH_ASKPASS: '',
  GIT_LFS_SKIP_SMUDGE: '1',
  GIT_ALLOW_PROTOCOL: 'https:file',
  LC_ALL: 'C',
})

const GIT_CONFIG = [
  ['core.hooksPath', '/dev/null'],
  ['core.askPass', ''],
  ['credential.helper', ''],
  ['transfer.fsckObjects', 'true'],
  ['fetch.recurseSubmodules', 'false'],
  ['submodule.recurse', 'false'],
].flatMap(([key, value]) => ['-c', `${key}=${value}`])

const runGit = (gitDir, args, options = {}) => {
  const result = runTool('git', ['--git-dir', gitDir, ...GIT_CONFIG, ...args], {
    env: getGitEnv(),
    maxBuffer: 64 * 1024 * 1024,
    ...options,
  })
  if (result.error) throw result.error
  if (result.status !== 0) {
    throw new Error(`git ${args[0]} failed: ${String(result.stderr).trim()}`)
  }
  return result.stdout
}

/** The HTTPS remote of a GitHub repository `owner/name`. */
export const getGitHubRemote = (repo) => `https://github.com/${repo}.git`

/** Creates an empty bare repository at `gitDir`, with no hooks. */
export const createBareRepository = (gitDir) => {
  const result = runTool('git', ['init', '--quiet', '--bare', '--template=', gitDir], {
    env: getGitEnv(),
    encoding: 'utf8',
  })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(`git init failed: ${result.stderr.trim()}`)
}

/**
 * Fetches `ref`, a commit SHA or `refs/tags/<tag>`, of `remote` with depth 1 into the bare
 * repository `gitDir` and returns the SHA of its commit.
 */
export const fetchRevision = (gitDir, remote, ref) => {
  if (!COMMIT_SHA.test(ref) && !TAG_REF.test(ref)) throw new Error(`${ref} is not a commit or tag`)
  runGit(
    gitDir,
    ['fetch', '--quiet', '--no-tags', '--no-recurse-submodules', '--depth', '1', remote, ref],
    { encoding: 'utf8', timeout: FETCH_TIMEOUT_MS },
  )
  return runGit(gitDir, ['rev-parse', '--verify', '--end-of-options', 'FETCH_HEAD^{commit}'], {
    encoding: 'utf8',
  }).trim()
}

const ENTRY = /^(\d+) (\S+) ([0-9a-f]+) +(-|\d+)\t(.+)$/s

const isUnsafePath = (path) =>
  path.startsWith('/') ||
  path
    .split('/')
    .some(
      (segment) =>
        segment === '' || segment === '.' || segment === '..' || segment.toLowerCase() === '.git',
    )

/**
 * The regular files of `commit` in the bare repository `gitDir`, by path from the root, with their
 * blob and size. Symbolic links and submodules are left out.
 *
 * @returns {{ path: string, object: string, size: number }[]}
 * @throws {RevisionError} when a path is absolute, has an empty, `.` or `..` part, or enters `.git`
 */
export const listRevisionFiles = (gitDir, commit) => {
  const text = runGit(gitDir, ['ls-tree', '-r', '-l', '-z', '--full-tree', commit], {
    encoding: 'utf8',
  })
  const files = []
  for (const line of text.split('\0')) {
    if (line === '') continue
    const match = ENTRY.exec(line)
    if (!match) throw new Error(`git ls-tree printed an unknown entry: ${line}`)
    const [, mode, type, object, size, path] = match
    if (isUnsafePath(path)) throw new RevisionError(`the revision names the unsafe path ${path}`)
    if (type === 'tree') continue
    if (type !== 'blob' || !REGULAR_MODES.has(mode)) {
      throw new RevisionError(`the revision holds ${path}, which is not a regular file`)
    }
    files.push({ path, object, size: Number(size) })
  }
  return files
}

/**
 * The contents of the blobs `objects` of the bare repository `gitDir`, in order.
 *
 * @param {string} gitDir
 * @param {string[]} objects
 * @param {number} size - the bytes of the blobs in all
 * @returns {Buffer[]}
 */
export const readBlobs = (gitDir, objects, size) => {
  if (objects.length === 0) return []
  const output = runGit(gitDir, ['cat-file', '--batch'], {
    input: `${objects.join('\n')}\n`,
    maxBuffer: size + objects.length * 128 + 1024,
  })
  const blobs = []
  let offset = 0
  for (const object of objects) {
    const end = output.indexOf(0x0a, offset)
    const header = output.subarray(offset, end).toString('utf8').split(' ')
    if (header[0] !== object || header[1] !== 'blob') {
      throw new Error(`git cat-file did not print the blob ${object}`)
    }
    const size = Number(header[2])
    blobs.push(output.subarray(end + 1, end + 1 + size))
    offset = end + 1 + size + 1
  }
  return blobs
}

/**
 * Checks `files` against `limits` and writes them under `dir`, which must not exist yet.
 *
 * @param {string} gitDir
 * @param {ReturnType<typeof listRevisionFiles>} files
 * @param {string} dir
 * @param {typeof SOURCE_LIMITS} [limits]
 * @throws {RevisionError} when the files break a limit
 */
export const writeRevisionFiles = (gitDir, files, dir, limits = SOURCE_LIMITS) => {
  if (files.length > limits.maxFiles) {
    throw new RevisionError(
      `the revision has ${files.length} files, more than the ${limits.maxFiles} the audit reads`,
    )
  }
  const large = files.find((file) => file.size > limits.maxFileBytes)
  if (large) {
    throw new RevisionError(
      `${large.path} has ${large.size} bytes, more than the ${limits.maxFileBytes} the audit reads in one file`,
    )
  }
  const total = files.reduce((sum, file) => sum + file.size, 0)
  if (total > limits.maxBytes) {
    throw new RevisionError(
      `the revision has ${total} bytes, more than the ${limits.maxBytes} the audit reads`,
    )
  }
  const root = resolve(dir)
  mkdirSync(root)
  const blobs = readBlobs(
    gitDir,
    files.map((file) => file.object),
    total,
  )
  files.forEach((file, index) => {
    const target = resolve(root, file.path)
    if (!target.startsWith(`${root}${sep}`)) {
      throw new RevisionError(`the revision names the unsafe path ${file.path}`)
    }
    mkdirSync(dirname(target), { recursive: true })
    writeFileSync(target, blobs[index], { flag: 'wx', mode: 0o644 })
  })
}

/**
 * The paths that differ between the commits `from` and `to` of the bare repository `gitDir`, or
 * null when git cannot compare them.
 */
export const listChangedPaths = (gitDir, from, to) => {
  try {
    return runGit(gitDir, ['diff', '--name-only', '-z', from, to, '--'], { encoding: 'utf8' })
      .split('\0')
      .filter(Boolean)
  } catch {
    return null
  }
}

/**
 * Fetches `ref` of `remote` into `<work>/git` and writes its files to `<work>/source`.
 *
 * @returns {{ gitDir: string, dir: string, commit: string }}
 */
export const fetchSource = (work, remote, ref, limits = SOURCE_LIMITS) => {
  const gitDir = join(work, 'git')
  createBareRepository(gitDir)
  const commit = fetchRevision(gitDir, remote, ref)
  const dir = join(work, 'source')
  writeRevisionFiles(gitDir, listRevisionFiles(gitDir, commit), dir, limits)
  return { gitDir, dir, commit }
}
