/**
 * Audit scheduling policy: decides `skip`, `diff`, or `full` for a plugin revision.
 *
 * Rules:
 * - Skip when the latest record already audited `commit` with the current `promptVersion` and model.
 * - Run `full` when there is no prior audit history, the prior commit is unknown, the prompt or
 *   model changed, the latest record is not `pass`, it lacks signals or permissions, or the files
 *   changed since its commit are unknown.
 * - Force `full` after `MAX_CONSECUTIVE_DIFFS` (3) consecutive `diff` audits to prevent diff-smuggling.
 * - Escalate to `full` when `manifest.json` permissions, `go.mod`/`package.json`, network signals,
 *   process execution or the dependency list change.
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
 * @param {string | null} [input.model] - current LLM model, null without a provider
 * @param {object[]} [input.records] - previous audit records, newest first
 * @param {string[] | null} [input.changedFiles] - files changed since previous audited commit, null
 *   when they cannot be listed
 * @param {string[]} [input.permissions] - current manifest permissions
 * @param {{ isNetworked?: boolean, hosts?: string[] }} [input.network] - current network signals
 * @param {{ hasExec?: boolean, dependencies?: string[] }} [input.signals] - current static signals
 * @returns {{ mode: 'skip' | 'diff' | 'full', reason: string }}
 */
export function decideAuditMode({
  commit,
  promptVersion,
  model = null,
  records = [],
  changedFiles = [],
  permissions = [],
  network = { isNetworked: false, hosts: [] },
  signals = { hasExec: false, dependencies: [] },
}) {
  const latest = records[0]
  if (!latest) {
    return { mode: 'full', reason: 'no prior audit record' }
  }
  if (
    commit &&
    latest.commit === commit &&
    latest.promptVersion === promptVersion &&
    (latest.model ?? null) === model
  ) {
    return { mode: 'skip', reason: 'commit already audited with current prompt version and model' }
  }
  if (!latest.commit || !commit) {
    return { mode: 'full', reason: 'missing commit reference for diff' }
  }
  if (latest.promptVersion !== promptVersion) {
    return { mode: 'full', reason: 'prompt version changed' }
  }
  if ((latest.model ?? null) !== model) {
    return { mode: 'full', reason: 'model changed' }
  }
  if (latest.status !== 'pass') {
    return { mode: 'full', reason: `previous audit status was ${latest.status}` }
  }
  if (!latest.signals || !latest.permissions) {
    return { mode: 'full', reason: 'previous audit record has no signals or permissions' }
  }
  if (changedFiles === null) {
    return { mode: 'full', reason: 'files changed since the previous audit are unknown' }
  }

  let consecutiveDiffs = 0
  for (const record of records) {
    if (record.mode === 'diff') consecutiveDiffs += 1
    else break
  }
  if (consecutiveDiffs >= MAX_CONSECUTIVE_DIFFS) {
    return { mode: 'full', reason: `reached ${MAX_CONSECUTIVE_DIFFS} consecutive diff audits` }
  }

  if (setsDiffer(permissions, latest.permissions)) {
    return { mode: 'full', reason: 'manifest permissions changed' }
  }

  if (changedFiles.some((file) => ESCALATING_FILES.test(file))) {
    return { mode: 'full', reason: 'dependency manifest changed (go.mod or package.json)' }
  }

  const prevSignals = latest.signals
  if (Boolean(network?.isNetworked) !== Boolean(prevSignals.isNetworked)) {
    return { mode: 'full', reason: 'network capability changed' }
  }
  if (setsDiffer(network?.hosts ?? [], prevSignals.hosts ?? [])) {
    return { mode: 'full', reason: 'network hosts changed' }
  }
  if (Boolean(signals?.hasExec) !== Boolean(prevSignals.hasExec)) {
    return { mode: 'full', reason: 'process execution changed' }
  }
  if (setsDiffer(signals?.dependencies ?? [], prevSignals.dependencies ?? [])) {
    return { mode: 'full', reason: 'dependencies changed' }
  }

  return { mode: 'diff', reason: 'incremental change within diff budget' }
}
