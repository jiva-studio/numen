/**
 * Scans `go.mod` for `replace` directives and `package-lock.json` for non-npmjs tarball URLs
 * and `preinstall`/`postinstall` lifecycle scripts.
 */

const ALLOWED_NPM_REGISTRY = /^https:\/\/registry\.npmjs\.org\//

/**
 * Scans a `go.mod` file for `replace` directives.
 *
 * @param {string} file - relative path
 * @param {string} text
 * @returns {{ severity: 'warning', layer: 'static', rule: string, file: string, line: number, message: string }[]}
 */
export function scanGoMod(file, text) {
  const findings = []
  const lines = text.split('\n')
  let inReplaceBlock = false

  for (let index = 0; index < lines.length; index += 1) {
    const trimmed = lines[index].replace(/\/\/.*$/, '').trim()
    if (trimmed === '') continue
    if (inReplaceBlock) {
      if (trimmed === ')') {
        inReplaceBlock = false
        continue
      }
      findings.push({
        severity: 'warning',
        layer: 'static',
        rule: 'gomod-replace',
        file,
        line: index + 1,
        message: `go.mod replace directive: ${trimmed}`,
      })
      continue
    }
    if (/^replace\s*\($/.test(trimmed)) {
      inReplaceBlock = true
      continue
    }
    if (/^replace\s+/.test(trimmed)) {
      findings.push({
        severity: 'warning',
        layer: 'static',
        rule: 'gomod-replace',
        file,
        line: index + 1,
        message: `go.mod replace directive: ${trimmed}`,
      })
    }
  }
  return findings
}

/**
 * Scans a `package-lock.json` file for non-npmjs resolved URLs and preinstall/postinstall scripts.
 *
 * @param {string} file - relative path
 * @param {string} text
 * @returns {{ severity: 'critical' | 'warning', layer: 'static', rule: string, file: string, line: number | null, message: string }[]}
 */
export function scanPackageLock(file, text) {
  const findings = []
  let lock
  try {
    lock = JSON.parse(text)
  } catch {
    return findings
  }

  const packages = lock?.packages
  if (!packages || typeof packages !== 'object') return findings

  for (const [pkgPath, meta] of Object.entries(packages)) {
    if (!meta || typeof meta !== 'object') continue
    if (
      typeof meta.resolved === 'string' &&
      meta.resolved !== '' &&
      !ALLOWED_NPM_REGISTRY.test(meta.resolved)
    ) {
      findings.push({
        severity: 'critical',
        layer: 'static',
        rule: 'npm-non-registry-tarball',
        file,
        line: null,
        message: `Package ${pkgPath || '(root)'} resolves outside registry.npmjs.org: ${meta.resolved}`,
      })
    }
    if (meta.hasInstallScript === true) {
      findings.push({
        severity: 'warning',
        layer: 'static',
        rule: 'npm-install-script',
        file,
        line: null,
        message: `Package ${pkgPath || '(root)'} declares an install lifecycle script.`,
      })
    }
    const scripts = meta.scripts
    if (scripts && typeof scripts === 'object') {
      for (const hook of ['preinstall', 'postinstall']) {
        if (typeof scripts[hook] === 'string' && scripts[hook].trim() !== '') {
          findings.push({
            severity: 'warning',
            layer: 'static',
            rule: 'npm-install-script',
            file,
            line: null,
            message: `Package ${pkgPath || '(root)'} defines ${hook} script: ${scripts[hook]}`,
          })
        }
      }
    }
  }

  return findings
}
