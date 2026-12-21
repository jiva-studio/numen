/**
 * The changelog of a plugin of this repository, from the history of its folder and of the modules
 * of the repository it is built from: each commit that changed the plugin is a version
 * (`tools/plugin-versions/version.mjs`).
 */
import { execTool } from '../shared/tools.mjs'
import { listPluginVersions } from '../plugin-versions/version.mjs'

/** How many versions a changelog keeps, newest first. */
export const CHANGELOG_VERSIONS = 30

const runGit = (root, args) =>
  execTool('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 })

/** The commits up to `ref` that touched `path`, newest first: hash, committer date and subject. */
export const readCommits = (root, path, ref = 'HEAD') =>
  runGit(root, ['log', '--format=%H%x09%cI%x09%s', ref, '--', path])
    .split('\n')
    .filter(Boolean)
    .map((line) => {
      const [hash, date, ...subject] = line.split('\t')
      return { hash, date, subject: subject.join('\t') }
    })

/** The type of a commit a person using the plugin notices: a feature or a fix. */
const NOTICED = /^(feat|fix)(\([^)]*\))?!?: /

/** The subject of a commit a person notices without its type, or null for any other commit. */
export const readNoticedChange = (subject) => {
  const match = NOTICED.exec(subject)
  return match ? subject.slice(match[0].length) : null
}

/**
 * The versions a person notices, newest first: a version whose commit is a feature or a fix, with
 * the subject of that commit without its type.
 *
 * @param {{ version: string, date: string, subject: string }[]} versions - oldest first
 * @param {number} limit - how many versions to keep
 * @returns {{ version: string, date: string, changes: string[] }[]} newest first
 */
export const listChangelog = (versions, limit = CHANGELOG_VERSIONS) =>
  versions
    .map(({ version, date, subject }) => ({ version, date, change: readNoticedChange(subject) }))
    .filter((one) => one.change !== null)
    .reverse()
    .slice(0, limit)
    .map(({ version, date, change }) => ({ version, date, changes: [change] }))

/**
 * Whether a commit was written by a GitHub App such as `dependabot[bot]`.
 *
 * @param {{ name: string, email: string }} author
 */
export const isBot = ({ name, email }) =>
  name.endsWith('[bot]') || /\[bot\]@users\.noreply\.github\.com$/i.test(email)

/**
 * The people who wrote `authors`, one entry per commit, newest first, with their commit counts:
 * most commits first, then by name. A person is an email address in any case, named as on their
 * newest commit; bots are left out. `accounts` gives the GitHub account of a commit by its hash, and
 * a person takes the account of their newest commit that has one.
 *
 * @param {{ hash: string, name: string, email: string }[]} authors
 * @param {Map<string, { login: string, avatarUrl: string | null }>} [accounts]
 * @returns {{ name: string, commits: number, login: string | null, avatarUrl: string | null }[]}
 */
export const countContributors = (authors, accounts = new Map()) => {
  const people = new Map()
  for (const author of authors) {
    if (isBot(author)) continue
    const key = author.email.toLowerCase()
    const person = people.get(key) ?? { name: author.name, commits: 0, login: null, avatarUrl: null }
    person.commits += 1
    const account = accounts.get(author.hash)
    if (person.login === null && account) {
      person.login = account.login
      person.avatarUrl = account.avatarUrl
    }
    people.set(key, person)
  }
  return [...people.values()].sort((a, b) => b.commits - a.commits || a.name.localeCompare(b.name))
}

/**
 * The author of each commit up to `ref` that touched `path`, newest first, as `.mailmap` names them.
 *
 * @returns {{ hash: string, name: string, email: string }[]}
 */
export const readAuthors = (root, path, ref = 'HEAD') =>
  runGit(root, ['log', '--format=%H%x09%aN%x09%aE', ref, '--', path])
    .split('\n')
    .filter(Boolean)
    .map((line) => {
      const [hash = '', name = '', email = ''] = line.split('\t')
      return { hash, name, email }
    })

/**
 * The version, changelog, last change date and contributors of the plugin folder `folder` under
 * `plugins/` up to `ref`. The last change is the newer of the last commit to the folder and the last
 * version, which a commit to a module the plugin is built from can give; the contributors are those
 * of the folder.
 *
 * @param {string} root - the repository root
 * @param {string} folder - the plugin folder name
 * @param {Map<string, { login: string, avatarUrl: string | null }>} [accounts] - GitHub accounts by commit hash
 * @param {string} [ref] - the commit the history ends at
 * @returns {{ version: string | null, changelog: { version: string, date: string, changes: string[] }[], updatedAt: string | null, contributors: { name: string, commits: number, login: string | null, avatarUrl: string | null }[] }}
 */
export const readInternalHistory = (root, folder, accounts = new Map(), ref = 'HEAD') => {
  const commits = readCommits(root, `plugins/${folder}`, ref)
  const versions = listPluginVersions(root, folder, ref)
  const dates = [commits[0]?.date, versions.at(-1)?.date].filter(Boolean)
  return {
    version: versions.at(-1)?.version ?? null,
    changelog: listChangelog(versions),
    updatedAt: dates.sort((a, b) => Date.parse(b) - Date.parse(a))[0] ?? null,
    contributors: countContributors(readAuthors(root, `plugins/${folder}`, ref), accounts),
  }
}
