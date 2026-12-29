/**
 * Audit scheduling policy: decides `skip`, `rescan`, `carry`, `diff`, or `full` for a plugin
 * revision.
 *
 * A diff audit reviews every file changed since the last full audit, not since the last audit, so
 * a capability brought in over several small releases is reviewed as one change. The signals and
 * permissions are compared with that full audit for the same reason.
 *
 * Rules:
 * - Skip when the latest record already audited `commit` with the current `promptVersion`, model
 *   and scanners and read all the code.
 * - When only the scanners changed since that record, `rescan` when the current scanners find what
 *   the record holds, so the record takes the current `scannerVersion`; run `full` when they find
 *   anything else, for the agent to judge it.
 * - Run `full` when there is no full audit, a commit is unknown, the prompt or model changed, the
 *   latest record is not `pass`, the full audit lacks signals or permissions, or the files changed
 *   since its commit are unknown.
 * - Run `full` when the full audit did not read all the code: a diff audit reviews changes
 *   against what was read.
 * - Run `full` when the files changed since the full audit hold more than `MAX_CHANGED_SHARE` of
 *   the plugin's bytes.
 * - Escalate to `full` when a dependency manifest, lock file, build script or binary file changed, or when
 *   permissions, network signals, process execution or the dependency list differ from the full
 *   audit.
 * - Run `full` when files were only removed: a diff audit has no code to show the agent.
 * - `carry` when no file changed since the full audit and the scanners find what it holds: a plugin
 *   gets a new version when a module it is built from changes, and its verdict stays.
 */

export const MAX_CHANGED_SHARE = 0.3

/** The latest full audit of `records`, newest first: the base of every diff audit after it. */
export const findBaseline = (records) => records.find((record) => record.mode === 'full') ?? null

/** Files that change what is built, installed or run: manifests, lock files, build scripts. */
const ESCALATING_FILES =
  /(?:^|\/)(?:go\.mod|go\.sum|package\.json|package-lock\.json|pnpm-lock\.yaml|yarn\.lock|Makefile|[^/]+\.config\.[cm]?[jt]s|[^/]+\.sh)$/

/**
 * Layer 1 findings by what they say, at the severity Layer 1 gave them before the agent judged
 * them. A `behavioral-shift` finding compares the signals with the
 * full audit before the record, which a later run of the same commit compares with the record
 * itself, so it is left out.
 */
const listStaticKeys = (findings) =>
  findings
    .filter((finding) => finding.layer === 'static' && finding.rule !== 'behavioral-shift')
    .map((finding) =>
      JSON.stringify([
        finding.rule,
        finding.file,
        finding.line,
        finding.message,
        finding.staticSeverity ?? finding.severity,
      ]),
    )

/** Whether the audit `record` read all the code it audited; a record without coverage did not. */
const hasReadAll = (record) =>
  Boolean(record.coverage) && record.coverage.charsRead >= record.coverage.charsTotal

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
 * Decides the audit mode (`skip`, `rescan`, `carry`, `diff`, or `full`) and reason for a plugin revision.
 *
 * @param {object} input
 * @param {string} input.commit - current revision commit SHA
 * @param {string} input.promptVersion - current prompt version
 * @param {string | null} [input.model] - current LLM model, null without a provider
 * @param {string} [input.scannerVersion] - current version of the Layer 1 scanners
 * @param {object[] | null} [input.staticFindings] - the Layer 1 findings of the revision, null
 *   before Layer 1 ran
 * @param {object[]} [input.records] - previous audit records, newest first
 * @param {string[] | null} [input.changedFiles] - files changed since the commit of the last full
 *   audit, null when they cannot be listed
 * @param {number} [input.changedShare] - the share of the plugin's bytes in `changedFiles`
 * @param {string[] | null} [input.files] - the files of the revision, null when they are not read
 * @param {string[]} [input.binaryFiles] - the binary files of the revision
 * @param {string[]} [input.permissions] - current manifest permissions
 * @param {{ isNetworked?: boolean, hosts?: string[] }} [input.network] - current network signals
 * @param {{ hasExec?: boolean, dependencies?: string[] }} [input.signals] - current static signals
 * @returns {{ mode: 'skip' | 'rescan' | 'carry' | 'diff' | 'full', reason: string }}
 */
export function decideAuditMode({
  commit,
  promptVersion,
  model = null,
  scannerVersion,
  staticFindings = null,
  records = [],
  changedFiles = [],
  changedShare = 0,
  files = null,
  binaryFiles = [],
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
    (latest.model ?? null) === model &&
    hasReadAll(latest)
  ) {
    if (latest.scannerVersion === scannerVersion) {
      return {
        mode: 'skip',
        reason: 'commit already audited with current prompt version, model and scanners',
      }
    }
    if (staticFindings === null) {
      return { mode: 'full', reason: 'the scanners changed since the audit of this commit' }
    }
    if (!setsDiffer(listStaticKeys(staticFindings), listStaticKeys(latest.findings ?? []))) {
      return { mode: 'rescan', reason: 'the changed scanners find what the audit recorded' }
    }
    return {
      mode: 'full',
      reason: 'the changed scanners find other things than the audit recorded',
    }
  }
  const baseline = findBaseline(records)
  if (!baseline) {
    return { mode: 'full', reason: 'no full audit record' }
  }
  if (!baseline.commit || !commit) {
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
  if (!hasReadAll(baseline)) {
    return { mode: 'full', reason: 'the full audit did not read all the code' }
  }
  if (!baseline.signals || !baseline.permissions) {
    return { mode: 'full', reason: 'the full audit record has no signals or permissions' }
  }
  if (changedFiles === null) {
    return { mode: 'full', reason: 'files changed since the full audit are unknown' }
  }
  if (changedShare > MAX_CHANGED_SHARE) {
    return { mode: 'full', reason: 'more than 30% of the plugin changed since the full audit' }
  }

  if (setsDiffer(permissions, baseline.permissions)) {
    return { mode: 'full', reason: 'manifest permissions changed' }
  }

  const escalating = changedFiles.find((file) => ESCALATING_FILES.test(file))
  if (escalating) {
    return { mode: 'full', reason: `build or dependency file ${escalating} changed` }
  }
  const binary = changedFiles.find((file) => binaryFiles.includes(file))
  if (binary) {
    return { mode: 'full', reason: `binary file ${binary} changed` }
  }

  const prevSignals = baseline.signals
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

  if (changedFiles.length === 0 && staticFindings !== null) {
    if (setsDiffer(listStaticKeys(staticFindings), listStaticKeys(baseline.findings ?? []))) {
      return { mode: 'full', reason: 'the scanners find other things than the full audit recorded' }
    }
    return { mode: 'carry', reason: 'no file changed since the full audit' }
  }
  if (files && changedFiles.length > 0 && !changedFiles.some((file) => files.includes(file))) {
    return { mode: 'full', reason: 'files were only removed since the full audit' }
  }

  return { mode: 'diff', reason: 'changes since the full audit' }
}
