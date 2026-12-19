/**
 * The identity of the phone: the account it belongs to, the phone among the devices of that account, and whether its
 * backup is made. Until then the core keeps the recovery words.
 */
export interface PhoneIdentity {
  readonly accountFingerprint: string
  readonly deviceFingerprint: string
  readonly isBackedUp: boolean
}

/** The word the person wrote for one position of the recovery words, from 1 to 12. */
export interface WordAnswer {
  readonly position: number
  readonly word: string
}

/** The recovery words as one text, one numbered word a line, for the share sheet and the clipboard. */
export const formatRecoveryWords = (words: readonly string[]): string =>
  words.map((word, index) => `${index + 1}. ${word}`).join('\n')
