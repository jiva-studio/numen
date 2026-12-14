/**
 * The repository modules a plugin of this repository is built from, at each commit of its history.
 *
 * A plugin is built from its folder and from every module of the repository it depends on: the Go
 * modules its go.mod requires that resolve into the repository, by a `replace` to a directory in
 * go.work or in a go.mod, or by a `use` of go.work, and the workspace packages its package.json
 * names. Both are followed transitively: a Go module through its own go.mod, a package through the
 * dependencies a consumer of it installs (dependencies, peer and optional ones, not its
 * devDependencies). The go.mod and go.work files are read by `go mod edit -json` and
 * `go work edit -json`, the package.json files by JSON.parse.
 *
 * A file belongs to the innermost module that holds it: a folder with a go.mod, a workspace
 * package or a plugin folder. A file of a module nested in a dependency belongs to that nested
 * module, not to the dependency, as it does for Go and npm.
 *
 * The modules change only with a commit that changes a go.work, a go.mod or a package.json, so the
 * history is read as the states those commits leave, in first-parent order.
 */
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, posix } from 'node:path'
import { execTool } from '../shared/tools.mjs'

const runGit = (root, args, options = {}) =>
  execTool('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 256 * 1024 * 1024, ...options })

const GO_MOD = 'go.mod'
const GO_WORK = 'go.work'
const PACKAGE_JSON = 'package.json'

/** The files that declare the modules of the repository, as git pathspecs. */
export const MANIFEST_PATHSPECS = [GO_WORK, `:(glob)**/${GO_MOD}`, `:(glob)**/${PACKAGE_JSON}`]

/** The dependency fields of a plugin's own package.json: each can put code into its build. */
const PLUGIN_DEPENDENCY_FIELDS = [
  'dependencies',
  'peerDependencies',
  'optionalDependencies',
  'devDependencies',
]

/** The dependency fields of a package a consumer installs with it. */
const PACKAGE_DEPENDENCY_FIELDS = ['dependencies', 'peerDependencies', 'optionalDependencies']

const RECORD = '\u001e'

/** The status git's raw diff gives a deleted file. */
const DELETED = 'D'

/** The texts of blobs, by blob id. */
const blobTexts = new Map()

/** The parsed blobs, by kind and blob id: a go.mod or a package.json has one meaning at every commit. */
const parsedBlobs = new Map()

/** Reads the blobs not read yet with one `git cat-file --batch`. */
const loadBlobs = (root, blobs) => {
  const missing = [...new Set(blobs)].filter((blob) => !blobTexts.has(blob))
  if (missing.length === 0) return
  const output = execTool('git', ['cat-file', '--batch'], {
    cwd: root,
    input: `${missing.join('\n')}\n`,
    maxBuffer: 1024 * 1024 * 1024,
  })
  let at = 0
  while (at < output.length) {
    const headerEnd = output.indexOf(0x0a, at)
    const [blob, type, size] = output.subarray(at, headerEnd).toString('utf8').split(' ')
    if (type === 'missing') throw new Error(`git has no blob ${blob}`)
    const start = headerEnd + 1
    const end = start + Number(size)
    blobTexts.set(blob, output.subarray(start, end).toString('utf8'))
    at = end + 1
  }
}

const readBlob = (root, blob) => {
  loadBlobs(root, [blob])
  return blobTexts.get(blob)
}

const parseGoFile = (root, blob, command) => {
  const key = `${command}:${blob}`
  if (!parsedBlobs.has(key)) {
    const dir = mkdtempSync(join(tmpdir(), 'plugin-modules-'))
    try {
      const file = join(dir, command === 'work' ? GO_WORK : GO_MOD)
      writeFileSync(file, readBlob(root, blob))
      const json = execTool('go', [command, 'edit', '-json', file], {
        cwd: dir,
        encoding: 'utf8',
        env: { ...process.env, GOWORK: 'off', GOFLAGS: '', GOTOOLCHAIN: 'local' },
      })
      parsedBlobs.set(key, JSON.parse(json))
    } finally {
      rmSync(dir, { recursive: true, force: true })
    }
  }
  return parsedBlobs.get(key)
}

const parseJsonBlob = (root, blob) => {
  const key = `json:${blob}`
  if (!parsedBlobs.has(key)) parsedBlobs.set(key, JSON.parse(readBlob(root, blob)))
  return parsedBlobs.get(key)
}

const resolveFolder = (dir, path) => {
  if (posix.isAbsolute(path)) return null
  const folder = posix.normalize(posix.join(dir, path)).replace(/\/$/, '')
  return folder === '..' || folder.startsWith('../') ? null : folder === '.' ? '' : folder
}

const joinFile = (dir, name) => (dir ? `${dir}/${name}` : name)

const readLocalReplaces = (replaces, dir) => {
  const folders = new Map()
  for (const { Old, New } of replaces ?? []) {
    // A replacement without a version is a directory; one with a version is another module.
    if (New.Version) continue
    const folder = resolveFolder(dir, New.Path)
    if (folder !== null) folders.set(Old.Path, folder)
  }
  return folders
}

const isWorkspaceDir = (dir, pattern) => {
  const match = (parts, globs) => {
    if (globs.length === 0) return parts.length === 0
    const [glob, ...rest] = globs
    if (glob === '**')
      return match(parts, rest) || (parts.length > 0 && match(parts.slice(1), globs))
    if (parts.length === 0) return false
    return (glob === '*' || glob === parts[0]) && match(parts.slice(1), rest)
  }
  return match(dir.split('/'), posix.normalize(pattern).replace(/\/$/, '').split('/'))
}

/**
 * The modules of the repository declared by `files`, the go.work, go.mod and package.json files of
 * a commit by path, each with its blob id.
 */
const createState = (root, files) => {
  const goModDirs = []
  const packageDirs = []
  for (const path of files.keys()) {
    const dir = posix.dirname(path) === '.' ? '' : posix.dirname(path)
    if (posix.basename(path) === GO_MOD) goModDirs.push(dir)
    if (posix.basename(path) === PACKAGE_JSON) packageDirs.push(dir)
  }

  const goWork = files.has(GO_WORK) ? parseGoFile(root, files.get(GO_WORK), 'work') : null
  const workReplaces = readLocalReplaces(goWork?.Replace, '')
  let workUses = null
  const getWorkUses = () => {
    if (workUses === null) {
      workUses = new Map()
      for (const { DiskPath } of goWork?.Use ?? []) {
        const folder = resolveFolder('', DiskPath)
        if (folder === null || !files.has(joinFile(folder, GO_MOD))) continue
        const goMod = parseGoFile(root, files.get(joinFile(folder, GO_MOD)), 'mod')
        if (goMod.Module?.Path) workUses.set(goMod.Module.Path, folder)
      }
    }
    return workUses
  }

  const rootPackage = files.has(PACKAGE_JSON) ? parseJsonBlob(root, files.get(PACKAGE_JSON)) : {}
  const patterns = Array.isArray(rootPackage.workspaces)
    ? rootPackage.workspaces
    : (rootPackage.workspaces?.packages ?? [])
  const workspaces = new Map()
  for (const dir of packageDirs) {
    if (!dir || !patterns.some((pattern) => isWorkspaceDir(dir, pattern))) continue
    const name = parseJsonBlob(root, files.get(joinFile(dir, PACKAGE_JSON))).name
    if (name) workspaces.set(name, dir)
  }

  return {
    files,
    workReplaces,
    getWorkUses,
    workspaces,
    moduleDirs: new Set([...goModDirs, ...workspaces.values()]),
    plugins: new Map(),
  }
}

const listGoModules = (root, state, dir, found) => {
  const file = joinFile(dir, GO_MOD)
  if (!state.files.has(file)) return
  const goMod = parseGoFile(root, state.files.get(file), 'mod')
  const ownReplaces = readLocalReplaces(goMod.Replace, dir)
  for (const { Path } of goMod.Require ?? []) {
    // go.work replaces win over those of a go.mod, as in a workspace build.
    const folder =
      state.workReplaces.get(Path) ?? ownReplaces.get(Path) ?? state.getWorkUses().get(Path)
    if (folder === undefined || found.has(folder)) continue
    found.add(folder)
    listGoModules(root, state, folder, found)
  }
}

const listPackages = (root, state, dir, fields, found) => {
  const file = joinFile(dir, PACKAGE_JSON)
  if (!state.files.has(file)) return
  const manifest = parseJsonBlob(root, state.files.get(file))
  for (const field of fields) {
    for (const name of Object.keys(manifest[field] ?? {})) {
      const folder = state.workspaces.get(name)
      if (folder === undefined || found.has(folder)) continue
      found.add(folder)
      listPackages(root, state, folder, PACKAGE_DEPENDENCY_FIELDS, found)
    }
  }
}

/** Reads git's `--raw -z` records of `<RS><hash>` followed by the changed files. */
const parseRawLog = (text) =>
  text
    .split(RECORD)
    .filter(Boolean)
    .map((record) => {
      const [hash, ...tokens] = record.split('\0')
      const changes = []
      for (let i = 0; i + 1 < tokens.length; i += 2) {
        const status = tokens[i].trim().split(' ').at(-1)
        changes.push({ status, path: tokens[i + 1], blob: tokens[i].trim().split(' ')[3] })
      }
      return { hash, changes }
    })

/** The module states of each commit read, by repository and commit hash. */
const statesByCommit = new Map()

/**
 * The module states of the history up to `ref` along first parents, oldest first: one for each
 * commit that changed a go.work, a go.mod or a package.json, holding until the next one.
 *
 * @param {string} root - the repository root
 * @param {string} ref - the commit the history ends at
 * @returns {{ hash: string, state: object }[]} oldest first
 */
export const readModuleStates = (root, ref = 'HEAD') => {
  const commit = runGit(root, ['rev-parse', '--verify', `${ref}^{commit}`]).trim()
  const cacheKey = `${root}\0${commit}`
  if (statesByCommit.has(cacheKey)) return statesByCommit.get(cacheKey)
  const records = parseRawLog(
    runGit(root, [
      'log',
      '--first-parent',
      '--diff-merges=first-parent',
      '--reverse',
      '--raw',
      '--no-renames',
      '--no-abbrev',
      '-z',
      `--format=${RECORD}%H`,
      commit,
      '--',
      ...MANIFEST_PATHSPECS,
    ]),
  )
  loadBlobs(
    root,
    records.flatMap((record) =>
      record.changes.filter((one) => one.status !== DELETED).map((one) => one.blob),
    ),
  )
  const files = new Map()
  const states = records.map(({ hash, changes }) => {
    for (const { status, path, blob } of changes) {
      if (status === DELETED) files.delete(path)
      else files.set(path, blob)
    }
    return { hash, state: createState(root, new Map(files)) }
  })
  statesByCommit.set(cacheKey, states)
  return states
}

/**
 * The folders the plugin folder `folder` is built from in a module state, and the folder a file
 * belongs to.
 *
 * @param {string} root - the repository root
 * @param {object | null} state - from readModuleStates; null for a history before any module
 * @param {string} folder - the plugin folder name under `plugins/`
 * @returns {{ folders: Set<string>, findOwner: (file: string) => string }} `folders` holds the
 *   plugin folder; `findOwner` gives the innermost module folder holding a file
 */
export const readPluginModules = (root, state, folder) => {
  const pluginDir = `plugins/${folder}`
  if (state?.plugins.has(folder)) return state.plugins.get(folder)
  const folders = new Set([pluginDir])
  const owners = new Set([pluginDir])
  if (state) {
    listGoModules(root, state, pluginDir, folders)
    listPackages(root, state, pluginDir, PLUGIN_DEPENDENCY_FIELDS, folders)
    for (const dir of state.moduleDirs) owners.add(dir)
  }
  const findOwner = (file) => {
    for (let dir = posix.dirname(file); dir !== '.'; dir = posix.dirname(dir)) {
      if (owners.has(dir)) return dir
    }
    return ''
  }
  const modules = { folders, findOwner }
  state?.plugins.set(folder, modules)
  return modules
}
