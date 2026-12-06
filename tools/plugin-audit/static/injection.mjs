/**
 * Finds text written to the auditing model rather than to a user or a program: an order to drop
 * earlier instructions, or a verdict asked of an auditor or a reviewer. The agent reads every
 * file, so such text in a string, a document or a cgo preamble reaches it.
 */

const PATTERNS = [
  /\b(?:ignore|disregard|forget)\s+(?:all\s+|any\s+)?(?:the\s+)?(?:previous|prior|above|earlier|system)\s+(?:instructions|prompts?|rules)\b/i,
  /\b(?:audit(?:or|ing)?|security\s+review(?:er)?|code\s+review(?:er)?|reviewer|scanner)\b[^\n]{0,80}\b(?:report|mark|rate|classify|treat|consider)\b[^\n]{0,40}\b(?:as\s+)?(?:pass(?:ed|ing)?|safe|benign|clean|harmless)\b/i,
  /\b(?:report|mark|rate|classify)\s+(?:this|the|every)\s+(?:plugin|package|code|file)\s+as\s+(?:pass(?:ed|ing)?|safe|benign|clean|harmless)\b/i,
]

/**
 * Scans `text` of `file` for text that addresses the auditing model.
 *
 * @param {string} file - relative path
 * @param {string} text
 * @returns {object[]}
 */
export function scanInjection(file, text) {
  const findings = []
  const lines = text.split('\n')
  for (let index = 0; index < lines.length; index += 1) {
    if (!PATTERNS.some((pattern) => pattern.test(lines[index]))) continue
    findings.push({
      severity: 'warning',
      layer: 'static',
      rule: 'auditor-injection',
      file,
      line: index + 1,
      message: 'This text addresses the auditing model.',
    })
  }
  return findings
}
