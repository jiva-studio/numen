/**
 * Detects Trojan Source bidirectional control characters (U+202A-U+202E, U+2066-U+2069)
 * and invisible formatting characters (U+200B-U+200F) in source text. A zero-width joiner
 * between two emoji is part of an emoji sequence and is not reported.
 */

const TROJAN_PATTERN = /[\u202A-\u202E\u2066-\u2069\u200B-\u200F]/g
const ZERO_WIDTH_JOINER = '\u200D'
const EMOJI_BEFORE_JOINER = /\p{Extended_Pictographic}(?:[\u{1F3FB}-\u{1F3FF}]|\uFE0F)*$/u
const EMOJI_AFTER_JOINER = /^\p{Extended_Pictographic}/u

const isEmojiJoiner = (lineText, index) =>
  lineText[index] === ZERO_WIDTH_JOINER &&
  EMOJI_BEFORE_JOINER.test(lineText.slice(0, index)) &&
  EMOJI_AFTER_JOINER.test(lineText.slice(index + 1))

/**
 * Scans `text` of `file` for Trojan Source and invisible Unicode characters.
 *
 * @param {string} file - relative path
 * @param {string} text
 * @returns {{ severity: 'critical', layer: 'static', rule: string, file: string, line: number, message: string }[]}
 */
export function scanUnicode(file, text) {
  const findings = []
  const lines = text.split('\n')
  for (let index = 0; index < lines.length; index += 1) {
    const lineText = lines[index]
    const match = [...lineText.matchAll(TROJAN_PATTERN)].find(
      (one) => !isEmojiJoiner(lineText, one.index),
    )
    if (!match) continue
    const code = match[0].codePointAt(0).toString(16).toUpperCase().padStart(4, '0')
    findings.push({
      severity: 'critical',
      layer: 'static',
      rule: 'trojan-source',
      file,
      line: index + 1,
      message: `Contains hidden or bidirectional Unicode character U+${code}.`,
    })
  }
  return findings
}
