import { hasKnownRecoveryWords, parseRecoveryWords, type KitProof } from '@/entities/identity'
import { t } from '@/shared/lib/t'

const WORDS_IN_PHRASE = 12
const WORDS_ON_SHEET = 33
const SHEETS_NEEDED = 2

export interface ProofReading {
  readonly proof: KitProof | undefined
  readonly note: string
  readonly isProblem: boolean
  readonly problemPosition?: number
}

const getReading = (note: string, isProblem = false, proof?: KitProof): ProofReading => ({
  proof,
  note,
  isProblem,
})

function readPhrase(
  entered: readonly string[],
  wrongCountKey: 'proof.wrongCount' | 'proof.wrongWordCount' = 'proof.wrongCount',
): ProofReading {
  const count = entered.length
  if (count < WORDS_IN_PHRASE) return getReading(t('proof.wordsSoFar', { count }))
  if (count > WORDS_IN_PHRASE) return getReading(t(wrongCountKey, { count }), true)
  if (!hasKnownRecoveryWords(entered)) return getReading(t('identity.invalidWords'), true)
  return getReading(t('proof.wordsRecognized'), false, { words: entered })
}

function readSheetLine(sheets: readonly (readonly string[])[], at: number): ProofReading | null {
  const sheet = sheets[at] ?? []
  if (sheet.length > WORDS_ON_SHEET) {
    return getReading(t('proof.sheetLong', { sheet: at + 1, count: sheet.length }), true)
  }
  if (sheet.length < WORDS_ON_SHEET) {
    return getReading(t('proof.sheetShort', { sheet: at + 1, count: sheet.length }))
  }
  const first = sheets.findIndex((other) => other.join(' ') === sheet.join(' '))
  return first < at
    ? getReading(t('proof.sheetRepeated', { sheet: at + 1, first: first + 1 }), true)
    : null
}

function readSheets(sheets: readonly (readonly string[])[]): ProofReading {
  for (let at = 0; at < sheets.length; at += 1) {
    const found = readSheetLine(sheets, at)
    if (found) return found.isProblem ? { ...found, problemPosition: at } : found
  }
  if (sheets.length > SHEETS_NEEDED) return getReading(t('proof.tooManySheets'), true)
  if (sheets.length < SHEETS_NEEDED) {
    return getReading(t('proof.oneSheet', { sheet: sheets.length }))
  }
  return getReading(t('proof.twoSheets'), false, { sheets })
}

/**
 * What a text proves: the 12 recovery words, or one sheet of the recovery kit on each line. A text
 * of one line is the words unless it has the 33 words of a sheet; a text of several lines is sheets
 * unless every line is short enough to be a part of the words.
 */
export function readProof(text: string): ProofReading {
  const lines = text
    .split('\n')
    .map(parseRecoveryWords)
    .filter((line) => line.length > 0)
  if (lines.length === 0) return getReading(t('proof.noWords'))
  const isPhrase = lines.every((line) => line.length <= WORDS_IN_PHRASE)
  const only = lines.length === 1 ? (lines[0] ?? []) : []
  if (isPhrase) return readPhrase(lines.flat())
  if (only.length > 0 && only.length !== WORDS_ON_SHEET) {
    return getReading(t('proof.wrongCount', { count: only.length }), true)
  }
  return readSheets(lines)
}

/** What a text proves as the recovery words alone: the 12 words and no sheet. */
export function readWordsOnly(text: string): ProofReading {
  const entered = parseRecoveryWords(text)
  return entered.length === 0
    ? getReading(t('proof.noWords'))
    : readPhrase(entered, 'proof.wrongWordCount')
}

/** What two typed sheets prove: the words of one sheet in each field. */
export function readTypedSheets(first: string, second: string): ProofReading {
  const firstSheet = parseRecoveryWords(first)
  const lines = [firstSheet, parseRecoveryWords(second)].filter((line) => line.length > 0)
  if (lines.length === 0) return getReading('')
  const reading = readSheets(lines)
  if (reading.isProblem && firstSheet.length === 0) {
    return { ...reading, problemPosition: 1 }
  }
  return reading
}
