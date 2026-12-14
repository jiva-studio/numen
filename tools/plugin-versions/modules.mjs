/**
 * The repository modules a plugin of this repository is built from, read from the tree of a commit.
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
 */
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, posix } from 'node:path'
import { execTool } from '../shared/tools.mjs'

const runGit = (root, args, options = {}) =>
  execTool('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024, ...options })

const GO_MOD = 'go.mod'
const GO_WORK = 'go.work'
const PACKAGE_JSON = 'package.json'

/** The dependency fields of a plugin's own package.json: each can put code into its build. */
const PLUGIN_DEPENDENCY_FIELDS = [
  'dependencies',
  'peerDependencies',
  'optionalDependencies',
  'devDependencies',
]

/** The dependency fields of a package a consumer installs with it. */
const PACKAGE_DEPENDENCY_FIELDS = ['dependencies', 'peerDependencies', 'optionalDependencies']

/** The files of the tree of `commit`, by path, each with its blob id. */
const readTree = (root, commit) => {
  const files = new Map()
  for (const entry of runGit(root, ['ls-tree', '-r', '-z', '--full-tree', commit]).split('\0')) {
    if (!entry) continue
    const tab = entry.indexOf('\t')
    const [, type, blob] = entry.slice(0, tab).split(' ')
    if (type === 'blob') files.set(entry.slice(tab + 1), blob)
  }
  return files
}

/** The parsed blobs, by blob id: a go.mod or a package.json has one meaning at every commit. */
const parsedBlobs = new Map()

const readBlob = (root, blob) => runGit(root, ['cat-file', 'blob', blob])

/** Reads a go.mod or a go.work blob with `go mod edit -json` or `go work edit -json`. */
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

/** The folder of the repository a path relative to `dir` names, or null for one outside it. */
const resolveFolder = (dir, path) => {
  if (posix.isAbsolute(path)) return null
  const folder = posix.normalize(posix.join(dir, path)).replace(/\/$/, '')
  return folder === '..' || folder.startsWith('../') ? null : folder === '.' ? '' : folder
}

const joinFile = (dir, name) => (dir ? `${dir}/${name}` : name)

/** The module paths a replace list maps to a folder of the repository, the paths relative to `dir`. */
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

/** Whether `dir` matches a workspace pattern, whose `*` stands for one folder and `**` for any. */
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
 * The modules of the repository at `commit`: the Go modules by module path, the workspace packages
 * by name, and every folder a file can belong to.
 */
const readModules = (root, commit) => {
  const tree = readTree(root, commit)
  const goModDirs = []
  const packageDirs = []
  for (const path of tree.keys()) {
    const name = posix.basename(path)
    const dir = posix.dirname(path) === '.' ? '' : posix.dirname(path)
    if (name === GO_MOD) goModDirs.push(dir)
    if (name === PACKAGE_JSON) packageDirs.push(dir)
  }

  const goWork = tree.has(GO_WORK) ? parseGoFile(root, tree.get(GO_WORK), 'work') : null
  const workReplaces = readLocalReplaces(goWork?.Replace, '')
  const workUses = new Map()
  for (const { DiskPath } of goWork?.Use ?? []) {
    const folder = resolveFolder('', DiskPath)
    if (folder === null || !tree.has(joinFile(folder, GO_MOD))) continue
    const goMod = parseGoFile(root, tree.get(joinFile(folder, GO_MOD)), 'mod')
    if (goMod.Module?.Path) workUses.set(goMod.Module.Path, folder)
  }

  const rootPackage = tree.has(PACKAGE_JSON) ? parseJsonBlob(root, tree.get(PACKAGE_JSON)) : {}
  const patterns = Array.isArray(rootPackage.workspaces)
    ? rootPackage.workspaces
    : (rootPackage.workspaces?.packages ?? [])
  const workspaces = new Map()
  for (const dir of packageDirs) {
    if (!dir || !patterns.some((pattern) => isWorkspaceDir(dir, pattern))) continue
    const name = parseJsonBlob(root, tree.get(joinFile(dir, PACKAGE_JSON))).name
    if (name) workspaces.set(name, dir)
  }

  return {
    tree,
    workReplaces,
    workUses,
    workspaces,
    moduleDirs: new Set([...goModDirs, ...workspaces.values()]),
  }
}

/** The folders of the Go modules of the repository the module in `dir` requires, transitively. */
const listGoModules = (root, modules, dir, found) => {
  const file = joinFile(dir, GO_MOD)
  if (!modules.tree.has(file)) return
  const goMod = parseGoFile(root, modules.tree.get(file), 'mod')
  const ownReplaces = readLocalReplaces(goMod.Replace, dir)
  for (const { Path } of goMod.Require ?? []) {
    // go.work replaces win over those of a go.mod, as in a workspace build.
    const folder =
      modules.workReplaces.get(Path) ?? ownReplaces.get(Path) ?? modules.workUses.get(Path)
    if (folder === undefined || found.has(folder)) continue
    found.add(folder)
    listGoModules(root, modules, folder, found)
  }
}

/** The folders of the workspace packages the package in `dir` depends on, transitively. */
const listPackages = (root, modules, dir, fields, found) => {
  const file = joinFile(dir, PACKAGE_JSON)
  if (!modules.tree.has(file)) return
  const manifest = parseJsonBlob(root, modules.tree.get(file))
  for (const field of fields) {
    for (const name of Object.keys(manifest[field] ?? {})) {
      const folder = modules.workspaces.get(name)
      if (folder === undefined || found.has(folder)) continue
      found.add(folder)
      listPackages(root, modules, folder, PACKAGE_DEPENDENCY_FIELDS, found)
    }
  }
}

/** The modules read at each commit, by commit hash. */
const modulesByCommit = new Map()

/**
 * The folders a plugin is built from at `ref`, and the folder a file belongs to.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the plugin folder name under `plugins/`
 * @param {string} ref - the commit whose tree is read
 * @returns {{ folders: string[], findOwner: (file: string) => string }} `folders` starts with the
 *   plugin folder; `findOwner` gives the innermost module folder holding a file
 */
export const readPluginModules = (root, folder, ref = 'HEAD') => {
  const commit = runGit(root, ['rev-parse', '--verify', `${ref}^{commit}`]).trim()
  const cacheKey = `${root}\0${commit}`
  if (!modulesByCommit.has(cacheKey)) modulesByCommit.set(cacheKey, readModules(root, commit))
  const modules = modulesByCommit.get(cacheKey)

  const pluginDir = `plugins/${folder}`
  const found = new Set([pluginDir])
  listGoModules(root, modules, pluginDir, found)
  listPackages(root, modules, pluginDir, PLUGIN_DEPENDENCY_FIELDS, found)

  const owners = new Set([...modules.moduleDirs, pluginDir])
  const findOwner = (file) => {
    for (let dir = posix.dirname(file); dir !== '.'; dir = posix.dirname(dir)) {
      if (owners.has(dir)) return dir
    }
    return ''
  }
  return { folders: [...found], findOwner }
}
