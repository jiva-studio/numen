import fs from 'node:fs'
import path from 'node:path'
import { execTool } from '../../../shared/tools.mjs'
import { EXTENSIONS, IGNORED_DIRS } from './rules.mjs'

/** Whether a directory name is skipped by the scan. */
export function isIgnoredDir(name) {
  return (
    (name.startsWith('.') && name !== '.agents' && name !== '.storybook') || IGNORED_DIRS.has(name)
  )
}

/** The directory git commands run in: rootDir, or the folder of rootDir when it is a file. */
export function getGitDir(rootDir) {
  return fs.existsSync(rootDir) && fs.statSync(rootDir).isFile() ? path.dirname(rootDir) : rootDir
}

/** getGitDir with symbolic links resolved, as git prints the top folder. */
export function getRealGitDir(rootDir) {
  return fs.realpathSync(getGitDir(rootDir))
}

/** The top folder of the repository that holds rootDir; git diff prints paths relative to it. */
function getRepoTop(rootDir) {
  return execTool('git', ['rev-parse', '--show-toplevel'], {
    encoding: 'utf8',
    cwd: getGitDir(rootDir),
  }).trim()
}

export function getStagedFiles(rootDir) {
  try {
    const stdout = execTool('git', ['diff', '--cached', '--name-only', '--diff-filter=ACM'], {
      encoding: 'utf8',
      cwd: rootDir,
    })
    return stdout
      .split('\n')
      .map((f) => f.trim())
      .filter((f) => f && EXTENSIONS.has(path.extname(f)))
      .map((f) => path.resolve(rootDir, f))
  } catch {
    return []
  }
}

/** The folders git ignores under rootDir, such as built pages, as absolute paths. */
export function getGitIgnoredDirs(rootDir) {
  try {
    const stdout = execTool(
      'git',
      ['ls-files', '--others', '--ignored', '--exclude-standard', '--directory'],
      {
        encoding: 'utf8',
        cwd: rootDir,
        stdio: ['ignore', 'pipe', 'ignore'],
        maxBuffer: 64 * 1024 * 1024,
      },
    )
    return new Set(
      stdout
        .split('\n')
        .filter((line) => line.endsWith('/'))
        .map((line) => path.resolve(rootDir, line)),
    )
  } catch {
    return new Set()
  }
}

export function walk(dir, gitIgnoredDirs, onFile) {
  let entries
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true })
  } catch {
    return
  }

  for (const entry of entries) {
    if (isIgnoredDir(entry.name)) continue

    const fullPath = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (!gitIgnoredDirs.has(fullPath)) walk(fullPath, gitIgnoredDirs, onFile)
    } else if (entry.isFile()) {
      onFile(fullPath)
    }
  }
}

/** The merge base of ref and HEAD. Exits with code 2 when git cannot find it, so a check never passes on an empty diff. */
export function getMergeBase(rootDir, ref) {
  try {
    return execTool('git', ['merge-base', ref, 'HEAD'], {
      encoding: 'utf8',
      cwd: getGitDir(rootDir),
      stdio: ['ignore', 'pipe', 'pipe'],
    }).trim()
  } catch (err) {
    console.error(`--changed-since: no merge base of ${ref} and HEAD: ${err.message}`)
    process.exit(2)
  }
}

/** The files changed since base, as absolute paths: committed, staged and unstaged changes, without deletions. */
export function getChangedFiles(rootDir, base) {
  const top = getRepoTop(rootDir)
  const stdout = execTool(
    'git',
    ['diff', '--name-only', '--diff-filter=ACMR', '--no-renames', base],
    {
      encoding: 'utf8',
      cwd: getGitDir(rootDir),
      maxBuffer: 64 * 1024 * 1024,
    },
  )
  return stdout
    .split('\n')
    .map((f) => f.trim())
    .filter(Boolean)
    .map((f) => path.resolve(top, f))
    .filter((f) => f.startsWith(getRealGitDir(rootDir) + path.sep))
}

/**
 * Added line numbers per absolute file path, from the diff git produces for diffArgs
 * (the staged diff, or the diff against a ref).
 */
export function getAddedLines(rootDir, diffArgs) {
  const added = new Map()
  const top = getRepoTop(rootDir)
  const diff = execTool('git', ['diff', '-U0', '--no-color', '--no-renames', ...diffArgs], {
    encoding: 'utf8',
    cwd: getGitDir(rootDir),
    maxBuffer: 256 * 1024 * 1024,
  })
  let current = null
  for (const row of diff.split('\n')) {
    if (row.startsWith('+++ b/')) {
      current = path.resolve(top, row.slice(6))
      added.set(current, new Set())
    } else if (current && row.startsWith('@@')) {
      const m = /\+(\d+)(?:,(\d+))?/.exec(row)
      const start = Number(m[1])
      const count = m[2] === undefined ? 1 : Number(m[2])
      for (let n = start; n < start + count; n++) added.get(current).add(n)
    }
  }
  return added
}

/** Whether an item of a scan is on a line in addedLines; item.file is relative to rootDir. */
export function isOnAddedLine(rootDir, item, addedLines) {
  return addedLines.get(path.resolve(getRealGitDir(rootDir), item.file))?.has(item.line) ?? false
}
