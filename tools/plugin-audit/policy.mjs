/**
 * Audit scheduling policy: decides `skip`, `diff`, or `full` for a plugin revision.
 *
 * Rules:
 * - Skip when the latest record already audited `commit` with the current `promptVersion`.
 * - Run `full` when there is no prior audit history or prior commit is unknown.
 * - Force `full` after `MAX_CONSECUTIVE_DIFFS` (3) consecutive `diff` audits to prevent diff-smuggling.
 * - Escalate to `full` when `manifest.json` permissions, `go.mod`/`package.json`, or network signals change.
 */

export const MAX_CONSECUTIVE_DIFFS = 3

const ESCALATING_FILES = /(?:^|\/)(?:go\.mod|package\.json)$/

const setsDiffer = (a = [], b = []) => {
  const left = new Set(a)
  const right = new Set(b)
  if (left.size !== right.size) return true
  for (const item of left) {
    if (!right.has(item)) return true
  }
  return false
}

/**
 * Decides the audit mode (`skip`, `diff`, or `full`) and reason for a plugin revision.
 *
 * @param {object} input
 * @param {string} input.commit - current revision commit SHA
 * @param {string} input.promptVersion - current prompt version
 * @param {object[]} [input.records] - previous audit records, newest first
 * @param {string[]} [input.changedFiles] - files changed since previous audited commit
 * @param {string[]} [input.permissions] - current manifest permissions
 * @param {string[]} [input.previousPermissions] - permissions at previous audit
 * @param {{ isNetworked?: boolean, hosts?: string[] }} [input.network] - current network signals
 * @returns {{ mode: 'skip' | 'diff' | 'full', reason: string }}
 */
export function decideAuditMode({
  commit,
  promptVersion,
  records = [],
  changedFiles = [],
  permissions = [],
  previousPermissions,
  network = { isNetworked: false, hosts: [] },
}) {
  const latest = records[0]
  if (!latest) {
    return { mode: 'full', reason: 'no prior audit record' }
  }
  if (commit && latest.commit === commit && latest.promptVersion === promptVersion) {
    return { mode: 'skip', reason: 'commit already audited with current prompt version' }
  }
  if (!latest.commit || !commit) {
    return { mode: 'full', reason: 'missing commit reference for diff' }
  }
  if (latest.promptVersion !== promptVersion) {
    return { mode: 'full', reason: 'prompt version changed' }
  }

  let consecutiveDiffs = 0
  for (const record of records) {
    if (record.mode === 'diff') consecutiveDiffs += 1
    else break
  }
  if (consecutiveDiffs >= MAX_CONSECUTIVE_DIFFS) {
    return { mode: 'full', reason: `reached ${MAX_CONSECUTIVE_DIFFS} consecutive diff audits` }
  }

  if (previousPermissions !== undefined && setsDiffer(permissions, previousPermissions)) {
    return { mode: 'full', reason: 'manifest permissions changed' }
  }

  if (changedFiles.some((file) => ESCALATING_FILES.test(file))) {
    return { mode: 'full', reason: 'dependency manifest changed (go.mod or package.json)' }
  }

  const prevSignals = latest.signals
  if (prevSignals) {
    if (Boolean(network?.isNetworked) !== Boolean(prevSignals.isNetworked)) {
      return { mode: 'full', reason: 'network capability changed' }
    }
    if (setsDiffer(network?.hosts ?? [], prevSignals.hosts ?? [])) {
      return { mode: 'full', reason: 'network hosts changed' }
    }
  }

  return { mode: 'diff', reason: 'incremental change within diff budget' }
}
