/**
 * The version of a plugin of this repository, read from git.
 *
 * A version is `<year>.<month>.<n>` (`2026.12.3`): the year and the month of the last commit that
 * changed the plugin, and the number of commits that changed it in that month up to that one. A
 * commit changes a plugin when its diff against its first parent touches a file other than
 * markdown, a test or a lint configuration in the plugin's folder or in a module of the repository
 * the plugin is built from (`modules.mjs`), as the tree of the commit the version is read at
 * declares them. The history is read along first parents, so a merge counts once. The result is
 * valid semver, which the host requires.
 *
 * The manifest.json of a plugin in the repository holds UNSTAMPED_VERSION; a build writes the
 * version read here into the manifests and the index it ships (`stamp.mjs`).
 */
import { execTool } from '../shared/tools.mjs'
import { readPluginModules } from './modules.mjs'

/** The version a plugin's manifest.json holds in the repository. */
export const UNSTAMPED_VERSION = '0.0.0'

/** The files whose change leaves a plugin as it was. */
const IGNORED_FILE = /(\.md|\.test\.[cm]?[jt]sx?|_test\.go|(^|\/)\.golangci(-structure)?\.yml)$/

/** Whether the change of `file` alters the plugin. */
export const isCodeFile = (file) => !IGNORED_FILE.test(file)

const runGit = (root, args) =>
  execTool('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 })

const RECORD = '\u001e'

/**
 * Reads `git log --name-only` output of records `<RS><hash>\t<committer date>\t<subject>` followed by the
 * changed files.
 */
const parseLog = (text) =>
  text
    .split(RECORD)
    .filter(Boolean)
    .map((record) => {
      const [head, ...files] = record.split('\n')
      const [hash, date, ...subject] = head.split('\t')
      return {
        hash,
        date,
        subject: subject.join('\t'),
        files: files.filter(Boolean),
      }
    })

/**
 * Fails on a shallow clone: its history is cut, and the count would be wrong.
 *
 * @param {string} root - the repository root
 */
export const requireFullHistory = (root) => {
  if (runGit(root, ['rev-parse', '--is-shallow-repository']).trim() === 'true') {
    throw new Error(
      `${root} is a shallow clone; a plugin version counts commits, so check out the full history (fetch-depth: 0)`,
    )
  }
}

/**
 * Numbers changes within their month, oldest first.
 *
 * @param {{ hash: string, date: string, subject: string }[]} changes - oldest first
 * @returns {{ hash: string, date: string, subject: string, version: string }[]} oldest first
 */
export const numberChanges = (changes) => {
  const counts = new Map()
  return changes.map((change) => {
    const date = new Date(change.date)
    const month = `${date.getUTCFullYear()}.${date.getUTCMonth() + 1}`
    const n = (counts.get(month) ?? 0) + 1
    counts.set(month, n)
    return { ...change, version: `${month}.${n}` }
  })
}

/**
 * The commits up to `ref` that changed the plugin folder `folder` under `plugins/` or a module of
 * the repository it is built from, oldest first, each with the version it gave the plugin.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the plugin folder name
 * @param {string} ref - the commit the history ends at
 * @returns {{ hash: string, date: string, subject: string, version: string }[]}
 */
export const listPluginVersions = (root, folder, ref = 'HEAD') => {
  requireFullHistory(root)
  const { folders, findOwner } = readPluginModules(root, folder, ref)
  const modules = new Set(folders)
  const isPluginFile = (file) => isCodeFile(file) && modules.has(findOwner(file))
  const log = runGit(root, [
    'log',
    '--first-parent',
    '--diff-merges=first-parent',
    '--name-only',
    `--format=${RECORD}%H%x09%cI%x09%s`,
    ref,
    '--',
    ...folders,
  ])
  const changes = parseLog(log)
    .filter((change) => change.files.some(isPluginFile))
    .map(({ hash, date, subject }) => ({ hash, date, subject }))
    .reverse()
  return numberChanges(changes)
}

/**
 * The version of the plugin folder `folder` at `ref`.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the plugin folder name
 * @param {string} ref - the commit the version is read at
 * @returns {string} the version
 * @throws {Error} when no commit up to `ref` changed the plugin
 */
export const readPluginVersion = (root, folder, ref = 'HEAD') => {
  const versions = listPluginVersions(root, folder, ref)
  if (versions.length === 0) throw new Error(`plugins/${folder} has no commit up to ${ref}`)
  return versions.at(-1).version
}
