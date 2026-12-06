/**
 * Compares behavioral signals (`isNetworked`, `hosts`, `hasExec`, `dependencies`) against the
 * previous audited version to detect sleeper-agent behavioral shifts.
 */

/**
 * Compares `current` signals against `previous` signals and returns critical findings on
 * unexpected capability expansion.
 *
 * @param {{ isNetworked: boolean, hosts: string[], hasExec: boolean, dependencies: string[] }} current
 * @param {{ isNetworked?: boolean, hosts?: string[], hasExec?: boolean, dependencies?: string[] } | null} previous
 * @returns {{ severity: 'critical', layer: 'static', rule: string, file: string, line: null, message: string }[]}
 */
export function detectBehavioralShift(current, previous) {
  if (!previous) return []
  const findings = []

  if (current.isNetworked && !previous.isNetworked) {
    findings.push({
      severity: 'critical',
      layer: 'static',
      rule: 'behavioral-shift',
      file: 'manifest.json',
      line: null,
      message: 'Plugin became networked since the previous audited version.',
    })
  }

  const prevHosts = new Set(previous.hosts ?? [])
  const addedHosts = (current.hosts ?? []).filter((host) => !prevHosts.has(host))
  if (addedHosts.length > 0) {
    findings.push({
      severity: 'critical',
      layer: 'static',
      rule: 'behavioral-shift',
      file: 'manifest.json',
      line: null,
      message: `Added new network host(s) since previous audit: ${addedHosts.join(', ')}.`,
    })
  }

  if (current.hasExec && !previous.hasExec) {
    findings.push({
      severity: 'critical',
      layer: 'static',
      rule: 'behavioral-shift',
      file: 'manifest.json',
      line: null,
      message: 'Introduced process execution (exec) since the previous audited version.',
    })
  }

  const prevDeps = new Set(previous.dependencies ?? [])
  const addedDeps = (current.dependencies ?? []).filter((dep) => !prevDeps.has(dep))
  if (addedDeps.length > 0 && (current.isNetworked || current.hasExec)) {
    findings.push({
      severity: 'critical',
      layer: 'static',
      rule: 'behavioral-shift',
      file: 'manifest.json',
      line: null,
      message: `Added dependencies alongside network/exec capability: ${addedDeps.slice(0, 5).join(', ')}.`,
    })
  }

  return findings
}
