/**
 * Budgets and prioritizes source files for LLM review. Risky files are placed first.
 * When files exceed the total character budget, or one file exceeds the chunk size, returns an
 * explicit `exceedsBudget: true` flag rather than silently truncating code.
 */

export const DEFAULT_CHUNK_CHARS = 80_000
export const DEFAULT_MAX_TOTAL_CHARS = 400_000

/**
 * Splits `files` into prioritized chunks within the audit budget.
 *
 * @param {{ path: string, content: string }[]} files
 * @param {object} [options]
 * @param {string[]} [options.riskyFiles]
 * @param {number} [options.chunkChars]
 * @param {number} [options.maxTotalChars]
 * @returns {{ chunks: { path: string, content: string }[][], exceedsBudget: boolean, totalChars: number, omittedFiles: string[] }}
 */
export function buildAuditChunks(
  files,
  {
    riskyFiles = [],
    chunkChars = DEFAULT_CHUNK_CHARS,
    maxTotalChars = DEFAULT_MAX_TOTAL_CHARS,
  } = {},
) {
  const riskySet = new Set(riskyFiles)
  const ordered = [...files].sort((a, b) => {
    const aRisky = riskySet.has(a.path) ? 0 : 1
    const bRisky = riskySet.has(b.path) ? 0 : 1
    if (aRisky !== bRisky) return aRisky - bRisky
    return a.path.localeCompare(b.path)
  })

  const totalChars = ordered.reduce((sum, file) => sum + file.content.length, 0)
  const chunks = []
  let currentChunk = []
  let currentSize = 0
  let includedChars = 0
  const omittedFiles = []

  for (const file of ordered) {
    if (file.content.length > chunkChars || includedChars + file.content.length > maxTotalChars) {
      omittedFiles.push(file.path)
      continue
    }
    if (currentChunk.length > 0 && currentSize + file.content.length > chunkChars) {
      chunks.push(currentChunk)
      currentChunk = []
      currentSize = 0
    }
    currentChunk.push(file)
    currentSize += file.content.length
    includedChars += file.content.length
  }
  if (currentChunk.length > 0) chunks.push(currentChunk)

  return {
    chunks,
    exceedsBudget: omittedFiles.length > 0,
    totalChars,
    omittedFiles,
  }
}
