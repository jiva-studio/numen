/**
 * Detects minified JS/TS lines (> 500 non-whitespace characters) and high-entropy blobs
 * that may conceal obfuscated payloads.
 */

const MINIFIED_LINE_LIMIT = 500
const ENTROPY_TOKEN_MIN_LENGTH = 80
const ENTROPY_THRESHOLD = 5.2
const JS_TS_EXTENSIONS = /\.(?:[cm]?[jt]sx?|vue)$/i
const TOKEN_PATTERN = /[A-Za-z0-9+/=_-]{80,}/g

/**
 * Computes Shannon entropy in bits per character for `value`.
 *
 * @param {string} value
 * @returns {number}
 */
export function computeEntropy(value) {
  if (value.length === 0) return 0
  const counts = new Map()
  for (const ch of value) counts.set(ch, (counts.get(ch) ?? 0) + 1)
  let entropy = 0
  for (const count of counts.values()) {
    const p = count / value.length
    entropy -= p * Math.log2(p)
  }
  return entropy
}

/**
 * Scans `text` of `file` for minified code lines and high-entropy blobs.
 *
 * @param {string} file - relative path
 * @param {string} text
 * @returns {{ severity: 'warning', layer: 'static', rule: string, file: string, line: number, message: string }[]}
 */
export function scanEntropy(file, text) {
  const findings = []
  const lines = text.split('\n')
  const isJsTs = JS_TS_EXTENSIONS.test(file)

  for (let index = 0; index < lines.length; index += 1) {
    const lineText = lines[index]
    const nonWhitespace = lineText.replace(/\s+/g, '').length
    if (isJsTs && nonWhitespace > MINIFIED_LINE_LIMIT) {
      findings.push({
        severity: 'warning',
        layer: 'static',
        rule: 'minified-code',
        file,
        line: index + 1,
        message: `Line has ${nonWhitespace} non-whitespace characters (limit ${MINIFIED_LINE_LIMIT}).`,
      })
      continue
    }

    TOKEN_PATTERN.lastIndex = 0
    let match
    while ((match = TOKEN_PATTERN.exec(lineText)) !== null) {
      const token = match[0]
      if (token.length < ENTROPY_TOKEN_MIN_LENGTH) continue
      const entropy = computeEntropy(token)
      if (entropy >= ENTROPY_THRESHOLD) {
        findings.push({
          severity: 'warning',
          layer: 'static',
          rule: 'high-entropy-blob',
          file,
          line: index + 1,
          message: `High-entropy blob detected (${entropy.toFixed(2)} bits/char, length ${token.length}).`,
        })
        break
      }
    }
  }
  return findings
}
